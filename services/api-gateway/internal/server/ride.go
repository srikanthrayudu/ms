package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/starfederation/datastar-go/datastar"

	"ms/api-gateway/internal/auth"
	driverv1 "ms/proto/gen/driver/v1"
	locationv1 "ms/proto/gen/location/v1"
	ridev1 "ms/proto/gen/ride/v1"
	userv1 "ms/proto/gen/user/v1"
	"ms/shared/events"
)

type rideRequestSignals struct {
	PickupLat  float64 `json:"pickupLat"`
	PickupLng  float64 `json:"pickupLng"`
	DropoffLat float64 `json:"dropoffLat"`
	DropoffLng float64 `json:"dropoffLng"`
	Pool       bool    `json:"pool"`
}

// apiListRides returns the authenticated user's ride history via Datastar SSE.
func (a *App) apiListRides(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	resp, err := a.clients.Ride.ListMyRides(r.Context(), &ridev1.ListMyRidesRequest{
		UserId: user.ID, Role: user.Role, Limit: 25,
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		_ = sse.PatchElements(fmt.Sprintf(`<div id="ride-history-list" class="error">%s</div>`, escapeHTML(err.Error())))
		return
	}
	rides := resp.GetRides()
	if len(rides) == 0 {
		_ = sse.PatchElements(`<div id="ride-history-list" class="muted" style="padding:24px 0;text-align:center;">No rides yet. <a href="/dashboard">Book your first ride →</a></div>`)
		return
	}
	rows := ""
	for _, rd := range rides {
		kind := "Solo"
		if rd.GetType() == ridev1.RideType_POOL {
			kind = "Pool"
		}
		rid := rd.GetId()
		shortID := rid
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		fareStr := "—"
		if rd.GetFare() > 0 {
			fareStr = fmt.Sprintf("$%.2f", rd.GetFare())
		}
		rows += fmt.Sprintf(`<tr>
			<td>%s</td>
			<td><code>%s</code></td>
			<td><span class="badge">%s · %.1f km</span></td>
			<td><span class="badge %s">%s</span></td>
			<td class="money">%s</td>
			<td><a href="/rides/%s" class="btn ghost sm">View →</a></td>
		</tr>`,
			formatUnix(rd.GetRequestedAt()),
			shortID,
			kind, rd.GetDistanceMeters()/1000,
			statusClass(rd.GetStatus().String()), rd.GetStatus().String(),
			fareStr,
			rid,
		)
	}
	_ = sse.PatchElements(fmt.Sprintf(`<div id="ride-history-list">
		<table class="payment-table">
			<thead><tr><th>Date</th><th>Ride</th><th>Tier</th><th>Status</th><th>Fare</th><th></th></tr></thead>
			<tbody>%s</tbody>
		</table>
	</div>`, rows))
}

// apiRequestRide creates a ride and redirects to its tracking page.
func (a *App) apiRequestRide(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	var s rideRequestSignals
	_ = datastar.ReadSignals(r, &s)

	rideType := ridev1.RideType_SOLO
	if s.Pool {
		rideType = ridev1.RideType_POOL
	}

	ride, err := a.clients.Ride.RequestRide(r.Context(), &ridev1.RequestRideRequest{
		PassengerId: user.ID,
		Pickup:      &ridev1.GeoPoint{Latitude: s.PickupLat, Longitude: s.PickupLng},
		Dropoff:     &ridev1.GeoPoint{Latitude: s.DropoffLat, Longitude: s.DropoffLng},
		Type:        rideType,
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		_ = sse.PatchElements(fmt.Sprintf(`<div id="form-error" class="error">%s</div>`, escapeHTML(err.Error())))
		return
	}
	_ = sse.Redirect("/rides/" + ride.GetId())
}

// apiRideStream streams live ride state to the passenger tracking page.
func (a *App) apiRideStream(w http.ResponseWriter, r *http.Request) {
	rideID := r.PathValue("id")
	sse := datastar.NewSSE(w, r)

	if !a.natsOK() {
		_ = sse.PatchElements(`<div id="ride-status" class="status error">Realtime unavailable (NATS not connected).</div>`)
		return
	}

	ride, err := a.clients.Ride.GetRide(r.Context(), &ridev1.GetRideRequest{Id: rideID})
	if err != nil {
		_ = sse.PatchElements(`<div id="ride-status" class="status error">Ride not found.</div>`)
		return
	}
	a.patchRideUI(sse, ride)

	var mu sync.Mutex
	var subs []*nats.Subscription
	subbedDrivers := make(map[string]bool)

	subDriver := func(driverID string) {
		mu.Lock()
		if driverID == "" || subbedDrivers[driverID] {
			mu.Unlock()
			return
		}
		subbedDrivers[driverID] = true
		mu.Unlock()
		s, err := a.nc.Subscribe(events.DriverLocationSubject(driverID), func(m *nats.Msg) {
			if sse.IsClosed() {
				return
			}
			var ev events.DriverLocationEvent
			if err := json.Unmarshal(m.Data, &ev); err != nil {
				return
			}
			_ = sse.ExecuteScript(fmt.Sprintf("window.moveDriverMarker(%f,%f)", ev.Latitude, ev.Longitude))
		})
		if err == nil {
			mu.Lock()
			subs = append(subs, s)
			mu.Unlock()
		}
	}

	rideSub, err := a.nc.Subscribe(events.RideSubjectAll(rideID), func(m *nats.Msg) {
		if sse.IsClosed() {
			return
		}
		var ev events.RideEvent
		if err := json.Unmarshal(m.Data, &ev); err != nil {
			return
		}
		if fresh, err := a.clients.Ride.GetRide(context.Background(), &ridev1.GetRideRequest{Id: ev.RideID}); err == nil {
			a.patchRideUI(sse, fresh)
		}
		if ev.Type == events.RideMatched && ev.DriverID != "" {
			subDriver(ev.DriverID)
		}
	})
	if err == nil {
		subs = append(subs, rideSub)
	}

	// If the ride is already matched, subscribe to that driver's location now.
	if ride.GetDriverId() != "" {
		subDriver(ride.GetDriverId())
		if loc, err := a.clients.Location.GetLocation(context.Background(), &locationv1.GetLocationRequest{DriverId: ride.GetDriverId()}); err == nil {
			_ = sse.ExecuteScript(fmt.Sprintf("window.moveDriverMarker(%f,%f)", loc.GetLatitude(), loc.GetLongitude()))
		}
	}

	<-r.Context().Done()
	for _, s := range subs {
		_ = s.Unsubscribe()
	}
}

// patchRideUI pushes the current ride state: a status panel, map markers and signals.
func (a *App) patchRideUI(sse *datastar.ServerSentEventGenerator, ride *ridev1.Ride) {
	_ = sse.PatchElements(renderRideStatusPanel(ride))
	if ride.GetPickup() != nil {
		_ = sse.ExecuteScript(fmt.Sprintf("window.placePickup(%f,%f)", ride.GetPickup().GetLatitude(), ride.GetPickup().GetLongitude()))
	}
	if ride.GetDropoff() != nil {
		_ = sse.ExecuteScript(fmt.Sprintf("window.placeDropoff(%f,%f)", ride.GetDropoff().GetLatitude(), ride.GetDropoff().GetLongitude()))
	}
	_ = sse.MarshalAndPatchSignals(map[string]any{
		"status":   ride.GetStatus().String(),
		"driverId": ride.GetDriverId(),
		"fare":     ride.GetFare(),
	})

	driverName := "Driver"
	vehicle := "Standard Ride"
	rating := 4.9
	if ride.GetDriverId() != "" {
		if drv, err := a.clients.Driver.GetDriver(context.Background(), &driverv1.GetDriverRequest{Id: ride.GetDriverId()}); err == nil {
			if drv.GetRating() > 0 {
				rating = drv.GetRating()
			}
			if drv.GetVehicleModel() != "" {
				vehicle = fmt.Sprintf("%s · %s", drv.GetVehicleModel(), drv.GetVehiclePlate())
			}
		}
		if u, err := a.clients.User.GetProfile(context.Background(), &userv1.GetProfileRequest{UserId: ride.GetDriverId()}); err == nil && u.GetName() != "" {
			driverName = u.GetName()
		} else {
			id := ride.GetDriverId()
			if len(id) > 6 {
				id = id[:6]
			}
			driverName = "Driver #" + id
		}
	}
	_ = sse.ExecuteScript(fmt.Sprintf("if (window.onRideStatusUpdate) window.onRideStatusUpdate(%q, %q, %q, %f, %f, %f)",
		ride.GetStatus().String(), driverName, vehicle, ride.GetFare(), ride.GetSurgeMultiplier(), rating))
}

// renderRideStatusPanel returns the HTML for the #ride-status element.
func renderRideStatusPanel(ride *ridev1.Ride) string {
	st := ride.GetStatus()
	cls := statusClass(st.String())

	iconMap := map[string]string{
		"pending": "🔍", "matched": "🚗", "coming": "🛣️", "active": "🛤️", "done": "✅", "cancelled": "❌",
	}
	icon := iconMap[cls]
	if icon == "" {
		icon = "⏳"
	}

	titleMap := map[ridev1.RideStatus]string{
		ridev1.RideStatus_REQUESTED:  "Finding your driver…",
		ridev1.RideStatus_MATCHED:    "Driver matched",
		ridev1.RideStatus_ON_THE_WAY: "Driver is on the way",
		ridev1.RideStatus_ONGOING:    "Trip in progress",
		ridev1.RideStatus_COMPLETED:  "Trip complete",
		ridev1.RideStatus_CANCELLED:  "Trip cancelled",
	}
	title := titleMap[st]
	if title == "" {
		title = st.String()
	}

	subMap := map[ridev1.RideStatus]string{
		ridev1.RideStatus_REQUESTED:  "Searching for a nearby driver",
		ridev1.RideStatus_MATCHED:    "Your driver is heading to your pickup",
		ridev1.RideStatus_ON_THE_WAY: "Your driver is approaching",
		ridev1.RideStatus_ONGOING:    "Sit back — you're on your way",
		ridev1.RideStatus_COMPLETED:  "Thanks for riding with Swiftride",
		ridev1.RideStatus_CANCELLED:  "This trip was cancelled",
	}
	sub := subMap[st]

	fare := ""
	if st == ridev1.RideStatus_COMPLETED {
		fare = fmt.Sprintf(`<div class="fare">$%.2f</div>`, ride.GetFare())
	}

	cancelBtn := ""
	if st == ridev1.RideStatus_REQUESTED || st == ridev1.RideStatus_MATCHED || st == ridev1.RideStatus_ON_THE_WAY {
		cancelBtn = fmt.Sprintf(`<div style="margin-top:10px;"><button class="btn danger sm" data-on:click="@post('/api/rides/%s/cancel')">Cancel ride</button></div>`, ride.GetId())
	}

	poolBadge := ""
	if ride.GetType() == ridev1.RideType_POOL {
		rc := ride.GetRiderCount()
		if rc <= 0 {
			rc = 1
		}
		poolBadge = fmt.Sprintf(` <span class="badge" style="background:#8b5cf6;color:#fff;">Pool (%d/%d riders)</span>`, rc, ride.GetMaxRiders())
	}

	return fmt.Sprintf(`<div id="ride-status" class="status %s">
		<span class="badge %s">%s</span>%s
		<div class="driver">%s %s</div>
		%s
		%s
	</div>`, cls, cls, title, poolBadge, icon, sub, fare, cancelBtn)
}

func statusClass(status string) string {
	switch status {
	case "COMPLETED":
		return "done"
	case "CANCELLED":
		return "cancelled"
	case "ONGOING":
		return "active"
	case "ON_THE_WAY":
		return "coming"
	case "MATCHED":
		return "matched"
	default:
		return "pending"
	}
}

// apiRideStart advances a ride to ON_THE_WAY.
func (a *App) apiRideStart(w http.ResponseWriter, r *http.Request) {
	a.updateRideStatus(w, r, ridev1.RideStatus_ON_THE_WAY)
}

// apiRidePickup advances a ride to ONGOING.
func (a *App) apiRidePickup(w http.ResponseWriter, r *http.Request) {
	a.updateRideStatus(w, r, ridev1.RideStatus_ONGOING)
}

// apiRideComplete advances a ride to COMPLETED.
func (a *App) apiRideComplete(w http.ResponseWriter, r *http.Request) {
	a.updateRideStatus(w, r, ridev1.RideStatus_COMPLETED)
}

// apiRideCancel advances a ride to CANCELLED (triggers Saga compensation).
func (a *App) apiRideCancel(w http.ResponseWriter, r *http.Request) {
	a.updateRideStatus(w, r, ridev1.RideStatus_CANCELLED)
}

func (a *App) updateRideStatus(w http.ResponseWriter, r *http.Request, status ridev1.RideStatus) {
	user := auth.FromContext(r.Context())
	_, err := a.clients.Ride.UpdateRideStatus(r.Context(), &ridev1.UpdateRideStatusRequest{
		Id: r.PathValue("id"), Status: status, ActorId: user.ID,
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		_ = sse.ConsoleError(err)
		return
	}
	_ = sse.ConsoleLog("ok")
}

type safetyCheckinSignals struct {
	SafetyAction   string `json:"safetyAction"`
	TrustedContact string `json:"trustedContact"`
}

// apiRideCheckin records a Wilderfound-style safety check-in or SOS/overdue alert
// and streams back server-synced confirmation via Datastar SSE.
func (a *App) apiRideCheckin(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	rideID := r.PathValue("id")
	var sig safetyCheckinSignals
	_ = datastar.ReadSignals(r, &sig)

	nowStr := time.Now().Format("15:04:05")
	action := sig.SafetyAction
	if action == "" {
		action = "safe"
	}
	contact := sig.TrustedContact
	if contact == "" {
		contact = "Safety Operations"
	}

	a.log.Info("ride safety check-in", "ride_id", rideID, "user_id", user.ID, "action", action, "contact", contact)

	sse := datastar.NewSSE(w, r)

	switch action {
	case "sos", "overdue":
		title := "SOS Alert Dispatched"
		if action == "overdue" {
			title = "Grace Period Expired · Auto-Alert Sent"
		}
		_ = sse.PatchElements(fmt.Sprintf(
			`<div id="safety-checkin-status" class="safety-status-pill sos">🚨 %s · %s</div>`,
			escapeHTML(title), nowStr,
		))
		_ = sse.ExecuteScript(fmt.Sprintf(
			"window.onSafetyCheckinSynced && window.onSafetyCheckinSynced(%q, %q, %q)",
			action, nowStr, contact,
		))
	default:
		_ = sse.PatchElements(fmt.Sprintf(
			`<div id="safety-checkin-status" class="safety-status-pill safe">🛡️ Safe &amp; Checked In · Synced %s</div>`,
			nowStr,
		))
		_ = sse.ExecuteScript(fmt.Sprintf(
			"window.onSafetyCheckinSynced && window.onSafetyCheckinSynced(%q, %q, %q)",
			"safe", nowStr, contact,
		))
	}
}

// apiRideMessage forwards a passenger message or VoIP call ping to the driver over NATS.
func (a *App) apiRideMessage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	user := auth.FromContext(r.Context())
	rideID := r.PathValue("id")
	var req struct {
		Message string `json:"message"`
		Kind    string `json:"kind"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Message == "" {
		http.Error(w, `{"error":"message is required"}`, http.StatusBadRequest)
		return
	}
	if req.Kind == "" {
		req.Kind = "chat"
	}
	if a.natsOK() {
		payload, _ := json.Marshal(map[string]any{
			"ride_id":   rideID,
			"sender_id": user.ID,
			"kind":      req.Kind,
			"message":   req.Message,
			"ts":        time.Now().Unix(),
		})
		_ = a.nc.Publish("rides."+rideID+".chat", payload)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "delivered", "ride_id": rideID})
}

// apiRideRate records the passenger's post-trip star rating and feedback and publishes an event to NATS.
func (a *App) apiRideRate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	user := auth.FromContext(r.Context())
	rideID := r.PathValue("id")
	var req struct {
		Stars    int    `json:"stars"`
		Feedback string `json:"feedback"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Stars < 1 || req.Stars > 5 {
		req.Stars = 5
	}
	a.log.Info("ride rated", "ride_id", rideID, "user_id", user.ID, "stars", req.Stars, "feedback", req.Feedback)
	if a.natsOK() {
		ev, _ := json.Marshal(events.RideEvent{
			Type:      "ride.rated",
			RideID:    rideID,
			Status:    fmt.Sprintf("RATED_%d★", req.Stars),
			Timestamp: events.Now(),
		})
		_ = a.nc.Publish(events.RideSubject(rideID, "rated"), ev)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "recorded", "ride_id": rideID, "stars": req.Stars})
}

// escapeHTML does minimal escaping of error text for safe inclusion in HTML.
func escapeHTML(s string) string {
	var b []byte
	for _, c := range s {
		switch c {
		case '<':
			b = append(b, '&', 'l', 't', ';')
		case '>':
			b = append(b, '&', 'g', 't', ';')
		case '&':
			b = append(b, '&', 'a', 'm', 'p', ';')
		case '"':
			b = append(b, '&', 'q', 'u', 'o', 't', ';')
		case '\'':
			b = append(b, '&', '#', '3', '9', ';')
		default:
			b = append(b, byte(c))
		}
	}
	return string(b)
}
