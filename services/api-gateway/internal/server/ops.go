package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/starfederation/datastar-go/datastar"

	"ms/api-gateway/internal/auth"
	ridev1 "ms/proto/gen/ride/v1"
	"ms/shared/events"
	"ms/shared/wasmengine"
)

// pageOps renders the Operations Control Room dispatch overview.
func (a *App) pageOps(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	a.render(w, "ops", PageData{
		Title:    "Operations Control Center — RideShare Fleet",
		User:     u,
		UserName: a.userName(r.Context(), u),
	})
}

// apiGetSurge returns current dynamic surge zones as JSON.
func (a *App) apiGetSurge(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	resp, err := a.clients.Ride.GetSurgeZones(r.Context(), &ridev1.GetSurgeZonesRequest{})
	if err == nil && len(resp.GetZones()) > 0 {
		_ = json.NewEncoder(w).Encode(resp)
		return
	}
	// Baseline NYC demand cells when no active ride spike is recorded yet.
	_ = json.NewEncoder(w).Encode(map[string]any{
		"zones": []map[string]any{
			{"cell_id": "midtown-tsq", "center_lat": 40.7580, "center_lng": -73.9855, "multiplier": 1.6, "demand_count": 14, "supply_count": 6},
			{"cell_id": "penn-station", "center_lat": 40.7505, "center_lng": -73.9935, "multiplier": 1.4, "demand_count": 9, "supply_count": 5},
			{"cell_id": "fidi-wallst", "center_lat": 40.7068, "center_lng": -74.0090, "multiplier": 1.3, "demand_count": 7, "supply_count": 4},
		},
	})
}

// apiEstimateFare runs the in-process wazero WASM fare engine and returns the fare + execution telemetry.
func (a *App) apiEstimateFare(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var req struct {
		DistanceMeters float64 `json:"distance_meters"`
		Riders         int     `json:"riders"`
		Surge          float64 `json:"surge"`
		RideType       string  `json:"ride_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	if req.Surge <= 0 {
		req.Surge = 1.0
	}
	if req.Riders <= 0 {
		req.Riders = 1
	}
	if req.RideType == "" {
		req.RideType = "SOLO"
	}

	start := time.Now()
	if a.wasm != nil {
		resp, err := a.wasm.Calculate(r.Context(), wasmengine.FareRequest{
			DistanceMeters:  req.DistanceMeters,
			Riders:          req.Riders,
			SurgeMultiplier: req.Surge,
			RideType:        req.RideType,
		})
		elapsedMs := float64(time.Since(start).Microseconds()) / 1000.0
		if err == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"base_fare":       resp.BaseFare,
				"surge_fare":      resp.SurgeFare,
				"per_rider":       resp.PerRider,
				"total_fare":      resp.TotalFare,
				"multiplier":      resp.Multiplier,
				"currency":        resp.Currency,
				"engine":          resp.Engine,
				"exec_ms":         elapsedMs,
				"wasm_size_bytes": a.wasmSizeBytes,
			})
			return
		}
	}

	km := req.DistanceMeters / 1000.0
	base := 5.0 + 1.5*km
	if base < 4.0 {
		base = 4.0
	}
	total := base * req.Surge
	if req.RideType == "POOL" {
		total = total * 0.6
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"base_fare":       base,
		"surge_fare":      base * req.Surge,
		"per_rider":       total,
		"total_fare":      total,
		"multiplier":      req.Surge,
		"currency":        "USD",
		"engine":          "go-fallback",
		"exec_ms":         float64(time.Since(start).Microseconds()) / 1000.0,
		"wasm_size_bytes": a.wasmSizeBytes,
	})
}

// apiOpsStream streams live fleet positions and ride events to the Operations dashboard.
func (a *App) apiOpsStream(w http.ResponseWriter, r *http.Request) {
	sse := datastar.NewSSE(w, r)
	if !a.natsOK() {
		_ = sse.PatchElements(`<div id="ops-alert" class="error">NATS event broker disconnected.</div>`)
		return
	}

	// 1. Subscribe to all driver location updates
	locSub, err := a.nc.Subscribe("drivers.*.location", func(m *nats.Msg) {
		if sse.IsClosed() {
			return
		}
		var ev events.DriverLocationEvent
		if err := json.Unmarshal(m.Data, &ev); err != nil {
			return
		}
		_ = sse.ExecuteScript(fmt.Sprintf(
			"window.updateFleetMarker(%q, %f, %f, true)",
			ev.DriverID, ev.Latitude, ev.Longitude,
		))
	})
	if err == nil {
		defer locSub.Unsubscribe()
	}

	// 2. Subscribe to all ride lifecycle events
	rideSub, err := a.nc.Subscribe("rides.>", func(m *nats.Msg) {
		if sse.IsClosed() {
			return
		}
		var ev events.RideEvent
		if err := json.Unmarshal(m.Data, &ev); err != nil {
			return
		}
		// Dispatch event to client via JavaScript hook
		_ = sse.ExecuteScript(fmt.Sprintf(
			"if (window.appendOpsEvent) window.appendOpsEvent(%q, %q, %q, %q)",
			ev.Type, ev.RideID, ev.Status, statusClass(ev.Status),
		))
	})
	if err == nil {
		defer rideSub.Unsubscribe()
	}

	<-r.Context().Done()
}
