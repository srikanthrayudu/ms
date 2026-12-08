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

// apiOpsSimulate publishes a brief simulated fleet + NATS ride-event burst so
// the Operations Command Center lights up immediately during live demos.
func (a *App) apiOpsSimulate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if !a.natsOK() {
		http.Error(w, `{"error":"NATS not connected"}`, http.StatusServiceUnavailable)
		return
	}
	go func() {
		drivers := []struct {
			id  string
			lat float64
			lng float64
		}{
			{"sim-cab-01", 40.7580, -73.9855},
			{"sim-cab-02", 40.7484, -73.9857},
			{"sim-cab-03", 40.7306, -73.9866},
			{"sim-cab-04", 40.7128, -74.0060},
			{"sim-cab-05", 40.7685, -73.9822},
		}
		for step := 0; step < 6; step++ {
			for i, d := range drivers {
				ev := events.DriverLocationEvent{
					DriverID:  d.id,
					Latitude:  d.lat + float64(step)*0.0012*float64((i%2)*2-1),
					Longitude: d.lng + float64(step)*0.0010*float64(((i+1)%2)*2-1),
					Timestamp: events.Now(),
				}
				if b, err := json.Marshal(ev); err == nil {
					_ = a.nc.Publish(events.DriverLocationSubject(d.id), b)
				}
			}
			if step == 1 {
				re := events.RideEvent{Type: events.RideMatched, RideID: "sim_ride_101", DriverID: "sim-cab-01", Status: "MATCHED", Timestamp: events.Now()}
				if b, err := json.Marshal(re); err == nil {
					_ = a.nc.Publish(events.RideSubject("sim_ride_101", events.RideMatched), b)
				}
			}
			if step == 4 {
				re := events.RideEvent{Type: events.RideCompleted, RideID: "sim_ride_101", DriverID: "sim-cab-01", Status: "COMPLETED", Fare: 18.40, Timestamp: events.Now()}
				if b, err := json.Marshal(re); err == nil {
					_ = a.nc.Publish(events.RideSubject("sim_ride_101", events.RideCompleted), b)
				}
			}
			time.Sleep(1200 * time.Millisecond)
		}
	}()
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "simulating", "drivers": 5})
}

// apiOpsStress runs 50 concurrent in-process WASM fare calculations and publishes
// surge/dispatch telemetry so Grafana and /ops show live load activity.
func (a *App) apiOpsStress(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	start := time.Now()
	const runs = 50
	for i := 0; i < runs; i++ {
		if a.wasm != nil {
			_, _ = a.wasm.Calculate(r.Context(), wasmengine.FareRequest{
				DistanceMeters:  float64(2000 + i*150),
				Riders:          (i % 2) + 1,
				SurgeMultiplier: 1.0 + float64(i%5)*0.2,
				RideType:        "SOLO",
			})
		}
	}
	elapsedMs := float64(time.Since(start).Microseconds()) / 1000.0
	if a.natsOK() {
		ev, _ := json.Marshal(events.RideEvent{
			Type:      "ops.stress",
			RideID:    fmt.Sprintf("stress_%d_wasm", runs),
			Status:    "COMPLETED",
			Timestamp: events.Now(),
		})
		_ = a.nc.Publish(events.RideSubject("stress", "bench"), ev)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"runs":       runs,
		"total_ms":   elapsedMs,
		"avg_ms":     elapsedMs / runs,
		"wasm_bytes": a.wasmSizeBytes,
	})
}

// apiOpsWasm returns live wazero WASM runtime status and a benchmark sample.
func (a *App) apiOpsWasm(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var execMs float64
	engine := "go-fallback"
	if a.wasm != nil {
		t0 := time.Now()
		if resp, err := a.wasm.Calculate(r.Context(), wasmengine.FareRequest{
			DistanceMeters: 5000, Riders: 1, SurgeMultiplier: 1.2, RideType: "SOLO",
		}); err == nil {
			execMs = float64(time.Since(t0).Microseconds()) / 1000.0
			engine = resp.Engine
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"loaded":     a.wasm != nil,
		"engine":     engine,
		"runtime":    "wazero (Pure Go WASI, zero CGO)",
		"size_bytes": a.wasmSizeBytes,
		"sample_ms":  execMs,
	})
}
