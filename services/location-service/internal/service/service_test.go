package service_test

import (
	"context"
	"database/sql"
	"log/slog"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"ms/location-service/internal/service"
	"ms/location-service/internal/store"
	locationv1 "ms/proto/gen/location/v1"
	"ms/shared/testutil"
)

func newTestServer(t *testing.T) *service.Server {
	t.Helper()
	db := testutil.NewMemDB(t, func(ctx context.Context, db *sql.DB) error {
		return store.New(db, slog.Default()).Migrate(ctx)
	})
	repo := store.New(db, slog.Default())
	return service.New(repo, nil, slog.Default())
}

func TestUpdateLocation_Validation(t *testing.T) {
	srv := newTestServer(t)
	ctx := context.Background()

	cases := []struct {
		name string
		req  *locationv1.UpdateLocationRequest
		code codes.Code
	}{
		{"missing driver_id", &locationv1.UpdateLocationRequest{Latitude: 40, Longitude: -74}, codes.InvalidArgument},
		{"lat too low", &locationv1.UpdateLocationRequest{DriverId: "d1", Latitude: -91, Longitude: 0}, codes.InvalidArgument},
		{"lat too high", &locationv1.UpdateLocationRequest{DriverId: "d1", Latitude: 91, Longitude: 0}, codes.InvalidArgument},
		{"lng too low", &locationv1.UpdateLocationRequest{DriverId: "d1", Latitude: 0, Longitude: -181}, codes.InvalidArgument},
		{"lng too high", &locationv1.UpdateLocationRequest{DriverId: "d1", Latitude: 0, Longitude: 181}, codes.InvalidArgument},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := srv.UpdateLocation(ctx, tc.req)
			if status.Code(err) != tc.code {
				t.Fatalf("got code %v, want %v (err=%v)", status.Code(err), tc.code, err)
			}
		})
	}
}

func TestUpdateAndGetLocation(t *testing.T) {
	srv := newTestServer(t)
	ctx := context.Background()

	resp, err := srv.UpdateLocation(ctx, &locationv1.UpdateLocationRequest{
		DriverId:  "drv-1",
		Latitude:  40.7128,
		Longitude: -74.0060,
		Heading:   90,
		Speed:     15.5,
	})
	if err != nil {
		t.Fatalf("UpdateLocation: %v", err)
	}
	if !resp.GetAcknowledged() || resp.GetUpdatedAt() == 0 {
		t.Errorf("unexpected UpdateLocationResponse: %+v", resp)
	}

	got, err := srv.GetLocation(ctx, &locationv1.GetLocationRequest{DriverId: "drv-1"})
	if err != nil {
		t.Fatalf("GetLocation: %v", err)
	}
	if got.GetDriverId() != "drv-1" || got.GetLatitude() != 40.7128 || got.GetLongitude() != -74.0060 {
		t.Errorf("unexpected DriverLocation: %+v", got)
	}

	if _, err := srv.GetLocation(ctx, &locationv1.GetLocationRequest{DriverId: ""}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("empty driver_id code = %v, want InvalidArgument", status.Code(err))
	}
	if _, err := srv.GetLocation(ctx, &locationv1.GetLocationRequest{DriverId: "unknown"}); status.Code(err) != codes.NotFound {
		t.Errorf("unknown driver_id code = %v, want NotFound", status.Code(err))
	}
}

func TestGetNearbyDrivers(t *testing.T) {
	srv := newTestServer(t)
	ctx := context.Background()

	// Seed 3 drivers at increasing distances from (40.7128, -74.0060)
	drivers := []*locationv1.UpdateLocationRequest{
		{DriverId: "far", Latitude: 40.8000, Longitude: -74.0060},   // ~9.7 km away
		{DriverId: "mid", Latitude: 40.7200, Longitude: -74.0060},   // ~800 m away
		{DriverId: "near", Latitude: 40.7135, Longitude: -74.0060},  // ~78 m away
	}
	for _, d := range drivers {
		if _, err := srv.UpdateLocation(ctx, d); err != nil {
			t.Fatalf("UpdateLocation(%s): %v", d.DriverId, err)
		}
	}

	resp, err := srv.GetNearbyDrivers(ctx, &locationv1.GetNearbyDriversRequest{
		Latitude:     40.7128,
		Longitude:    -74.0060,
		RadiusMeters: 2000,
		Limit:        10,
	})
	if err != nil {
		t.Fatalf("GetNearbyDrivers: %v", err)
	}
	if len(resp.GetDrivers()) != 2 {
		t.Fatalf("got %d nearby drivers, want 2", len(resp.GetDrivers()))
	}
	if resp.GetDrivers()[0].GetDriverId() != "near" || resp.GetDrivers()[1].GetDriverId() != "mid" {
		t.Errorf("unexpected driver ordering: %+v", resp.GetDrivers())
	}

	// Limit=1 should return only the closest driver
	respLim, err := srv.GetNearbyDrivers(ctx, &locationv1.GetNearbyDriversRequest{
		Latitude:  40.7128,
		Longitude: -74.0060,
		Limit:     1,
	})
	if err != nil {
		t.Fatalf("GetNearbyDrivers limit=1: %v", err)
	}
	if len(respLim.GetDrivers()) != 1 || respLim.GetDrivers()[0].GetDriverId() != "near" {
		t.Errorf("unexpected limited result: %+v", respLim.GetDrivers())
	}
}
