package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/nats-io/nats.go"
	"github.com/starfederation/datastar-go/datastar"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"ms/api-gateway/internal/auth"
	driverv1 "ms/proto/gen/driver/v1"
	locationv1 "ms/proto/gen/location/v1"
	paymentv1 "ms/proto/gen/payment/v1"
	ridev1 "ms/proto/gen/ride/v1"
	"ms/shared/events"
)

type onboardSignals struct {
	License string `json:"license"`
	Plate   string `json:"plate"`
	Model   string `json:"model"`
}

// apiDriverOnboard registers driver vehicle details.
func (a *App) apiDriverOnboard(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	var s onboardSignals
	_ = datastar.ReadSignals(r, &s)

	_, err := a.clients.Driver.OnboardDriver(r.Context(), &driverv1.OnboardDriverRequest{
		UserId: user.ID, LicenseNumber: s.License, VehiclePlate: s.Plate, VehicleModel: s.Model,
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		_ = sse.PatchElements(fmt.Sprintf(`<div id="form-error" class="error">%s</div>`, escapeHTML(err.Error())))
		return
	}
	_ = sse.Redirect("/driver")
}

type availSignals struct {
	Online bool `json:"online"`
}

// apiDriverAvailability toggles the driver's online status and (de)activates
// the simulated driving loop on the client.
func (a *App) apiDriverAvailability(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	var s availSignals
	_ = datastar.ReadSignals(r, &s)

	_, err := a.clients.Driver.SetAvailability(r.Context(), &driverv1.SetAvailabilityRequest{
		Id: user.ID, IsAvailable: s.Online,
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		_ = sse.PatchElements(`<div id="driver-status" class="status error">Something went wrong. Please try again.</div>`)
		return
	}
	_ = sse.PatchElements(`<div id="driver-status"></div>`)
	if s.Online {
		_ = sse.ExecuteScript("window.startDrivingLoop()")
	} else {
		_ = sse.ExecuteScript("window.stopDrivingLoop()")
	}
}

type locSignals struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// apiDriverLocation records a driver GPS fix. Called by the driver page's
// simulated driving loop via a plain fetch (returns 204).
func (a *App) apiDriverLocation(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	var s locSignals
	_ = datastar.ReadSignals(r, &s)
	_, err := a.clients.Location.UpdateLocation(r.Context(), &locationv1.UpdateLocationRequest{
		DriverId: user.ID, Latitude: s.Lat, Longitude: s.Lng,
	})
	if err != nil {
		a.log.WarnContext(r.Context(), "update driver location", "err", err, "driver", user.ID)
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiDriverStream pushes the driver's current/assigned ride and updates it live.
func (a *App) apiDriverStream(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	sse := datastar.NewSSE(w, r)

	if !a.natsOK() {
		_ = sse.PatchElements(`<div id="current-ride" class="status error">Realtime unavailable (NATS not connected).</div>`)
		return
	}

	// Hydrate persisted driver earnings and completed trip count on connect.
	if payResp, err := a.clients.Payment.ListPayments(r.Context(), &paymentv1.ListPaymentsRequest{
		UserId: user.ID, Role: "driver", Limit: 50,
	}); err == nil {
		_ = sse.ExecuteScript(fmt.Sprintf("window.initDriverStats && window.initDriverStats(%.2f, %d)",
			payResp.GetTotal(), len(payResp.GetPayments())))
	}

	// Push the driver's current active ride if one exists.
	if list, err := a.clients.Ride.ListMyRides(r.Context(), &ridev1.ListMyRidesRequest{
		UserId: user.ID, Role: "driver", Limit: 5,
	}); err == nil {
		for _, ride := range list.GetRides() {
			if isActiveRide(ride.GetStatus()) {
				sendDriverRide(sse, ride)
				break
			}
		}
	}
	// Show rides waiting for a driver so this driver can accept one.
	a.pushRideOffers(r.Context(), sse, user.ID)

	sub, err := a.nc.Subscribe("rides.>", func(m *nats.Msg) {
		if sse.IsClosed() {
			return
		}
		var ev events.RideEvent
		if err := json.Unmarshal(m.Data, &ev); err != nil {
			return
		}
		ride, err := a.clients.Ride.GetRide(context.Background(), &ridev1.GetRideRequest{Id: ev.RideID})
		if err != nil {
			return
		}
		mine := ride.GetDriverId() == user.ID
		if mine {
			sendDriverRide(sse, ride)
		}
		// New request, or a request taken/cancelled: refresh the offers list.
		switch ride.GetStatus() {
		case ridev1.RideStatus_REQUESTED, ridev1.RideStatus_MATCHED,
			ridev1.RideStatus_CANCELLED, ridev1.RideStatus_COMPLETED:
			a.pushRideOffers(context.Background(), sse, user.ID)
		}
	})
	if err == nil {
		defer sub.Unsubscribe()
	}

	chatSub, chatErr := a.nc.Subscribe("rides.*.chat", func(m *nats.Msg) {
		if sse.IsClosed() {
			return
		}
		var msg struct {
			RideID  string `json:"ride_id"`
			Kind    string `json:"kind"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(m.Data, &msg); err != nil || msg.Message == "" {
			return
		}
		ride, err := a.clients.Ride.GetRide(context.Background(), &ridev1.GetRideRequest{Id: msg.RideID})
		if err != nil || ride.GetDriverId() != user.ID {
			return
		}
		prefix := "💬 Passenger: "
		if msg.Kind == "call" {
			prefix = "📞 "
		}
		_ = sse.ExecuteScript(fmt.Sprintf("window.showToast && window.showToast(%q, 'info')", prefix+msg.Message))
	})
	if chatErr == nil {
		defer chatSub.Unsubscribe()
	}

	<-r.Context().Done()
}

// apiRideAccept lets the logged-in driver claim a waiting ride.
func (a *App) apiRideAccept(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	ride, err := a.clients.Ride.AcceptRide(r.Context(), &ridev1.AcceptRideRequest{
		Id: r.PathValue("id"), DriverId: user.ID,
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		msg := "Could not accept this ride. Please try again."
		if st, ok := status.FromError(err); ok && st.Code() != codes.Internal && st.Code() != codes.Unavailable {
			msg = st.Message()
		}
		_ = sse.PatchElements(fmt.Sprintf(`<div id="driver-status" class="status error">%s</div>`, escapeHTML(msg)))
		a.pushRideOffers(r.Context(), sse, user.ID)
		return
	}
	_ = sse.PatchElements(`<div id="driver-status"></div>`)
	_ = sse.PatchElements(`<div id="ride-offers"></div>`)
	_ = sse.ExecuteScript("window.showOpenOffersOnMap && window.showOpenOffersOnMap([])")
	sendDriverRide(sse, ride)
}

// apiDriverDemoRequest creates a nearby demo passenger ride request so a driver
// can test accepting, picking up, and completing a ride from /driver.
func (a *App) apiDriverDemoRequest(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	ride, err := a.clients.Ride.RequestRide(r.Context(), &ridev1.RequestRideRequest{
		PassengerId: "demo_pax_" + user.ID,
		Pickup:      &ridev1.GeoPoint{Latitude: 40.7205, Longitude: -73.9985},
		Dropoff:     &ridev1.GeoPoint{Latitude: 40.7580, Longitude: -73.9855},
		Type:        ridev1.RideType_SOLO,
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		_ = sse.PatchElements(fmt.Sprintf(`<div id="driver-status" class="status error">%s</div>`, escapeHTML(err.Error())))
		return
	}
	_ = sse.ExecuteScript("window.showToast && window.showToast('📍 Demo passenger request spawned!', 'info')")
	a.pushRideOffers(r.Context(), sse, user.ID)
	_ = ride
}

// pushRideOffers renders the #ride-offers panel: open ride requests the driver
// can accept, or nothing while the driver is busy with a trip.
func (a *App) pushRideOffers(ctx context.Context, sse *datastar.ServerSentEventGenerator, driverID string) {
	if sse.IsClosed() {
		return
	}
	if list, err := a.clients.Ride.ListMyRides(ctx, &ridev1.ListMyRidesRequest{
		UserId: driverID, Role: "driver", Limit: 5,
	}); err == nil {
		for _, ride := range list.GetRides() {
			if isActiveRide(ride.GetStatus()) {
				_ = sse.PatchElements(`<div id="ride-offers"></div>`)
				_ = sse.ExecuteScript("window.showOpenOffersOnMap && window.showOpenOffersOnMap([])")
				return
			}
		}
	}
	open, err := a.clients.Ride.ListOpenRides(ctx, &ridev1.ListOpenRidesRequest{Limit: 10})
	if err != nil {
		a.log.WarnContext(ctx, "list open rides", "err", err)
		return
	}
	_ = sse.PatchElements(renderRideOffers(open.GetRides(), driverID))
	_ = sse.ExecuteScript(renderOffersMapScript(open.GetRides(), driverID))
}

func renderOffersMapScript(rides []*ridev1.Ride, driverID string) string {
	type mapOffer struct {
		ID         string  `json:"id"`
		Kind       string  `json:"kind"`
		DistKm     float64 `json:"distKm"`
		PickupLat  float64 `json:"pickupLat"`
		PickupLng  float64 `json:"pickupLng"`
		DropoffLat float64 `json:"dropoffLat"`
		DropoffLng float64 `json:"dropoffLng"`
	}
	offers := make([]mapOffer, 0, len(rides))
	for _, r := range rides {
		if r.GetPassengerId() == driverID || r.GetPickup() == nil || r.GetDropoff() == nil {
			continue
		}
		kind := "Solo"
		if r.GetType() == ridev1.RideType_POOL {
			kind = "Pool"
		}
		offers = append(offers, mapOffer{
			ID:         r.GetId(),
			Kind:       kind,
			DistKm:     r.GetDistanceMeters() / 1000,
			PickupLat:  r.GetPickup().GetLatitude(),
			PickupLng:  r.GetPickup().GetLongitude(),
			DropoffLat: r.GetDropoff().GetLatitude(),
			DropoffLng: r.GetDropoff().GetLongitude(),
		})
	}
	raw, _ := json.Marshal(offers)
	return "window.showOpenOffersOnMap && window.showOpenOffersOnMap(" + string(raw) + ")"
}

// renderRideOffers returns the #ride-offers element listing acceptable rides.
func renderRideOffers(rides []*ridev1.Ride, driverID string) string {
	var b strings.Builder
	n := 0
	for _, ride := range rides {
		if ride.GetPassengerId() == driverID {
			continue // can't accept your own request
		}
		n++
		kind := "Solo"
		if ride.GetType() == ridev1.RideType_POOL {
			kind = "Pool"
		}
		fmt.Fprintf(&b, `<div class="ride-card" style="margin-bottom:10px;">
			<div class="ride-card-header">
				<h3>New ride request</h3>
				<div><span class="badge">%s · %.1f km</span></div>
			</div>
			<div class="coords"><span class="dot dot-green"></span> %.5f, %.5f</div>
			<div class="coords"><span class="dot dot-indigo"></span> %.5f, %.5f</div>
			<div class="controls"><button class="btn success sm" data-on:click="@post('/api/rides/%s/accept')">Accept ride ✓</button></div>
		</div>`, kind, ride.GetDistanceMeters()/1000,
			ride.GetPickup().GetLatitude(), ride.GetPickup().GetLongitude(),
			ride.GetDropoff().GetLatitude(), ride.GetDropoff().GetLongitude(),
			ride.GetId())
	}
	if n == 0 {
		return `<div id="ride-offers"><p class="muted" style="margin:8px 0 16px;">No ride requests right now. Go online and new requests will appear here.</p></div>`
	}
	return `<div id="ride-offers">` + b.String() + `</div>`
}

// sendDriverRide pushes the current-ride panel and imperative map calls.
func sendDriverRide(sse *datastar.ServerSentEventGenerator, ride *ridev1.Ride) {
	_ = sse.PatchElements(renderDriverRidePanel(ride))
	if ride.GetPickup() != nil && ride.GetDropoff() != nil {
		_ = sse.ExecuteScript(fmt.Sprintf(
			"window.onRideMatched(%q,%f,%f,%f,%f)",
			ride.GetId(),
			ride.GetPickup().GetLatitude(), ride.GetPickup().GetLongitude(),
			ride.GetDropoff().GetLatitude(), ride.GetDropoff().GetLongitude(),
		))
	}
	_ = sse.ExecuteScript(fmt.Sprintf("window.onRideStatus(%q, %.2f)", ride.GetStatus().String(), ride.GetFare()))
}

// renderDriverRidePanel returns the #current-ride element with clean copy and controls.
func renderDriverRidePanel(ride *ridev1.Ride) string {
	id := ride.GetId()
	st := ride.GetStatus()
	cls := statusClass(st.String())

	labelMap := map[ridev1.RideStatus]string{
		ridev1.RideStatus_MATCHED:    "Head to pickup",
		ridev1.RideStatus_ON_THE_WAY: "Approaching passenger",
		ridev1.RideStatus_ONGOING:    "Trip in progress",
		ridev1.RideStatus_COMPLETED:  "Trip complete",
		ridev1.RideStatus_CANCELLED:  "Cancelled",
	}
	label := labelMap[st]
	if label == "" {
		label = st.String()
	}

	var controls string
	switch st {
	case ridev1.RideStatus_MATCHED:
		controls = fmt.Sprintf(`<button class="btn success sm" data-on:click="@post('/api/rides/%s/start')">I'm on the way →</button> <button class="btn danger sm" data-on:click="@post('/api/rides/%s/cancel')">Cancel</button>`, id, id)
	case ridev1.RideStatus_ON_THE_WAY:
		controls = fmt.Sprintf(`<button class="btn success sm" data-on:click="@post('/api/rides/%s/pickup')">Passenger picked up →</button> <button class="btn danger sm" data-on:click="@post('/api/rides/%s/cancel')">Cancel</button>`, id, id)
	case ridev1.RideStatus_ONGOING:
		controls = fmt.Sprintf(`<button class="btn success sm" data-on:click="@post('/api/rides/%s/complete')">Complete trip →</button>`, id)
	case ridev1.RideStatus_COMPLETED:
		payout := ride.GetFare() * 0.85
		controls = fmt.Sprintf(`<div style="width:100%%;padding:12px;background:rgba(16,185,129,.08);border:1px solid rgba(16,185,129,.3);border-radius:10px;">
			<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;">
				<span style="font-weight:700;color:#6ee7b7;">💸 Payment Settled · $%.2f</span>
				<span class="chip chip-green" style="font-size:10px;">Your Payout (85%%): $%.2f</span>
			</div>
			<div style="display:flex;gap:8px;flex-wrap:wrap;">
				<a href="/payments" class="btn success sm">💳 View Payout &amp; Transfer to Bank →</a>
				<button type="button" class="btn ghost sm" onclick="document.getElementById('current-ride').innerHTML=''">Ready for Next Ride</button>
			</div>
		</div>`, ride.GetFare(), payout)
	case ridev1.RideStatus_CANCELLED:
		controls = `<span class="muted">Trip was cancelled.</span>`
	}

	typeBadge := ""
	if ride.GetType() == ridev1.RideType_POOL {
		rc := ride.GetRiderCount()
		if rc <= 0 {
			rc = 1
		}
		typeBadge = fmt.Sprintf(` <span class="badge" style="background:#8b5cf6;color:#fff;">Pool (%d/%d)</span>`, rc, ride.GetMaxRiders())
	}

	return fmt.Sprintf(`<div id="current-ride" class="ride-card">
		<div class="ride-card-header">
			<h3>Active trip</h3>
			<div><span class="badge %s">%s</span>%s</div>
		</div>
		<div class="coords"><span class="dot dot-green"></span> %.5f, %.5f</div>
		<div class="coords"><span class="dot dot-indigo"></span> %.5f, %.5f</div>
		<div class="controls">%s</div>
	</div>`, cls, label, typeBadge,
		ride.GetPickup().GetLatitude(), ride.GetPickup().GetLongitude(),
		ride.GetDropoff().GetLatitude(), ride.GetDropoff().GetLongitude(),
		controls)
}

func isActiveRide(s ridev1.RideStatus) bool {
	switch s {
	case ridev1.RideStatus_REQUESTED, ridev1.RideStatus_MATCHED,
		ridev1.RideStatus_ON_THE_WAY, ridev1.RideStatus_ONGOING:
		return true
	}
	return false
}
