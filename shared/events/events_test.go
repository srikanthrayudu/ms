package events

import (
	"encoding/json"
	"testing"
)

func TestSubjects(t *testing.T) {
	if got := RideSubject("ride-123", RideMatched); got != "rides.ride-123.matched" {
		t.Errorf("RideSubject = %q, want %q", got, "rides.ride-123.matched")
	}
	if got := RideSubjectAll("ride-123"); got != "rides.ride-123.*" {
		t.Errorf("RideSubjectAll = %q, want %q", got, "rides.ride-123.*")
	}
	if got := DriverLocationSubject("drv-456"); got != "drivers.drv-456.location" {
		t.Errorf("DriverLocationSubject = %q, want %q", got, "drivers.drv-456.location")
	}
}

func TestNow(t *testing.T) {
	if ts := Now(); ts <= 0 {
		t.Errorf("Now() = %d, expected positive unix timestamp", ts)
	}
}

func TestEventJSONRoundTrip(t *testing.T) {
	re := RideEvent{
		RideID:      "r1",
		Type:        RideOngoing,
		Status:      "ONGOING",
		DriverID:    "d1",
		PassengerID: "p1",
		IsPool:      true,
		Latitude:    40.7128,
		Longitude:   -74.0060,
		Fare:        18.50,
		Timestamp:   1700000000,
	}
	b, err := json.Marshal(re)
	if err != nil {
		t.Fatalf("Marshal RideEvent: %v", err)
	}
	var gotRE RideEvent
	if err := json.Unmarshal(b, &gotRE); err != nil {
		t.Fatalf("Unmarshal RideEvent: %v", err)
	}
	if gotRE != re {
		t.Errorf("RideEvent roundtrip mismatch: got %+v, want %+v", gotRE, re)
	}

	dle := DriverLocationEvent{
		DriverID:  "d1",
		Latitude:  40.75,
		Longitude: -73.98,
		Heading:   180,
		Speed:     12.5,
		Timestamp: 1700000001,
	}
	b2, err := json.Marshal(dle)
	if err != nil {
		t.Fatalf("Marshal DriverLocationEvent: %v", err)
	}
	var gotDLE DriverLocationEvent
	if err := json.Unmarshal(b2, &gotDLE); err != nil {
		t.Fatalf("Unmarshal DriverLocationEvent: %v", err)
	}
	if gotDLE != dle {
		t.Errorf("DriverLocationEvent roundtrip mismatch: got %+v, want %+v", gotDLE, dle)
	}
}
