package service_test

import (
	"context"
	"database/sql"
	"log/slog"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	driverv1 "ms/proto/gen/driver/v1"
	locationv1 "ms/proto/gen/location/v1"
	ridev1 "ms/proto/gen/ride/v1"
	"ms/shared/testutil"
	"ms/ride-service/internal/service"
	"ms/ride-service/internal/store"
)

// ── fakes ──────────────────────────────────────────────────────────────────

// fakeLocationClient returns a fixed list of nearby drivers.
type fakeLocationClient struct {
	drivers []*locationv1.NearbyDriver
}

func (f *fakeLocationClient) UpdateLocation(_ context.Context, _ *locationv1.UpdateLocationRequest, _ ...grpc.CallOption) (*locationv1.UpdateLocationResponse, error) {
	return nil, nil
}
func (f *fakeLocationClient) GetLocation(_ context.Context, _ *locationv1.GetLocationRequest, _ ...grpc.CallOption) (*locationv1.DriverLocation, error) {
	return nil, nil
}
func (f *fakeLocationClient) GetNearbyDrivers(_ context.Context, _ *locationv1.GetNearbyDriversRequest, _ ...grpc.CallOption) (*locationv1.GetNearbyDriversResponse, error) {
	return &locationv1.GetNearbyDriversResponse{Drivers: f.drivers}, nil
}

// fakeDriverClient marks all drivers as available unless their id is in denied.
type fakeDriverClient struct {
	available map[string]bool // nil = all available
}

func (f *fakeDriverClient) OnboardDriver(_ context.Context, _ *driverv1.OnboardDriverRequest, _ ...grpc.CallOption) (*driverv1.DriverProfile, error) {
	return nil, nil
}
func (f *fakeDriverClient) GetDriver(_ context.Context, _ *driverv1.GetDriverRequest, _ ...grpc.CallOption) (*driverv1.DriverProfile, error) {
	return nil, nil
}
func (f *fakeDriverClient) SetAvailability(_ context.Context, _ *driverv1.SetAvailabilityRequest, _ ...grpc.CallOption) (*driverv1.AvailabilityStatus, error) {
	return nil, nil
}
func (f *fakeDriverClient) GetAvailability(_ context.Context, req *driverv1.GetAvailabilityRequest, _ ...grpc.CallOption) (*driverv1.AvailabilityStatus, error) {
	avail := true
	if f.available != nil {
		avail = f.available[req.GetId()]
	}
	return &driverv1.AvailabilityStatus{Id: req.GetId(), IsAvailable: avail}, nil
}

// ── helpers ────────────────────────────────────────────────────────────────

func migrateRides(_ context.Context, db *sql.DB) error {
	return store.New(db, slog.Default()).Migrate(context.Background())
}

func newSvc(t *testing.T, loc locationv1.LocationServiceClient, drv driverv1.DriverServiceClient) *service.Server {
	t.Helper()
	db := testutil.NewMemDB(t, migrateRides)
	repo := store.New(db, slog.Default())
	return service.New(repo, loc, drv, nil, slog.Default()) // nil NATS = events are no-ops
}

func nearbyDriver(id string) *locationv1.NearbyDriver {
	return &locationv1.NearbyDriver{DriverId: id, Latitude: 40.71, Longitude: -74.00, DistanceMeters: 500}
}

func rideReq(passengerID string) *ridev1.RequestRideRequest {
	return &ridev1.RequestRideRequest{
		PassengerId: passengerID,
		Pickup:  &ridev1.GeoPoint{Latitude: 40.7128, Longitude: -74.0060},
		Dropoff: &ridev1.GeoPoint{Latitude: 40.7200, Longitude: -74.0000},
	}
}

// ── tests ──────────────────────────────────────────────────────────────────

func TestRequestRide_WaitsForAccept(t *testing.T) {
	loc := &fakeLocationClient{drivers: []*locationv1.NearbyDriver{nearbyDriver("drv_1")}}
	drv := &fakeDriverClient{available: map[string]bool{"drv_1": true}}
	svc := newSvc(t, loc, drv)

	resp, err := svc.RequestRide(context.Background(), rideReq("p_1"))
	if err != nil {
		t.Fatalf("RequestRide: %v", err)
	}
	if resp.GetStatus() != ridev1.RideStatus_REQUESTED {
		t.Errorf("expected REQUESTED until a driver accepts, got %v", resp.GetStatus())
	}
	if resp.GetDriverId() != "" {
		t.Errorf("driver should be unset before accept, got %s", resp.GetDriverId())
	}
	if resp.GetDistanceMeters() <= 0 {
		t.Error("distance should be positive")
	}
}

func TestAcceptRide(t *testing.T) {
	drv := &fakeDriverClient{available: map[string]bool{"drv_1": true, "drv_2": true, "drv_off": false}}
	svc := newSvc(t, nil, drv)
	ctx := context.Background()

	ride, _ := svc.RequestRide(ctx, rideReq("p_1"))

	open, err := svc.ListOpenRides(ctx, &ridev1.ListOpenRidesRequest{})
	if err != nil || len(open.GetRides()) != 1 {
		t.Fatalf("ListOpenRides: got %d rides, err %v", len(open.GetRides()), err)
	}

	if _, err := svc.AcceptRide(ctx, &ridev1.AcceptRideRequest{Id: ride.GetId(), DriverId: "drv_off"}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("offline driver: expected FailedPrecondition, got %v", err)
	}
	if _, err := svc.AcceptRide(ctx, &ridev1.AcceptRideRequest{Id: ride.GetId(), DriverId: "p_1"}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("own ride: expected FailedPrecondition, got %v", err)
	}

	got, err := svc.AcceptRide(ctx, &ridev1.AcceptRideRequest{Id: ride.GetId(), DriverId: "drv_1"})
	if err != nil {
		t.Fatalf("AcceptRide: %v", err)
	}
	if got.GetStatus() != ridev1.RideStatus_MATCHED || got.GetDriverId() != "drv_1" {
		t.Errorf("expected MATCHED by drv_1, got %v by %q", got.GetStatus(), got.GetDriverId())
	}

	// Second driver loses the race.
	if _, err := svc.AcceptRide(ctx, &ridev1.AcceptRideRequest{Id: ride.GetId(), DriverId: "drv_2"}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("double accept: expected FailedPrecondition, got %v", err)
	}
	// Busy driver cannot take another ride.
	ride2, _ := svc.RequestRide(ctx, rideReq("p_2"))
	if _, err := svc.AcceptRide(ctx, &ridev1.AcceptRideRequest{Id: ride2.GetId(), DriverId: "drv_1"}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("busy driver: expected FailedPrecondition, got %v", err)
	}
	open, _ = svc.ListOpenRides(ctx, &ridev1.ListOpenRidesRequest{})
	if len(open.GetRides()) != 1 || open.GetRides()[0].GetId() != ride2.GetId() {
		t.Errorf("expected only ride2 open, got %d rides", len(open.GetRides()))
	}
}

func TestRequestRide_NoDrivers(t *testing.T) {
	loc := &fakeLocationClient{drivers: nil} // no nearby drivers
	drv := &fakeDriverClient{}
	svc := newSvc(t, loc, drv)

	resp, err := svc.RequestRide(context.Background(), rideReq("p_1"))
	if err != nil {
		t.Fatalf("RequestRide: %v", err)
	}
	if resp.GetStatus() != ridev1.RideStatus_REQUESTED {
		t.Errorf("expected REQUESTED, got %v", resp.GetStatus())
	}
	if resp.GetDriverId() != "" {
		t.Errorf("driver should be unset, got %s", resp.GetDriverId())
	}
}

func TestRequestRide_AllDriversBusy(t *testing.T) {
	loc := &fakeLocationClient{drivers: []*locationv1.NearbyDriver{nearbyDriver("drv_1"), nearbyDriver("drv_2")}}
	drv := &fakeDriverClient{available: map[string]bool{"drv_1": false, "drv_2": false}}
	svc := newSvc(t, loc, drv)

	resp, _ := svc.RequestRide(context.Background(), rideReq("p_1"))
	if resp.GetStatus() != ridev1.RideStatus_REQUESTED {
		t.Errorf("expected REQUESTED when all busy, got %v", resp.GetStatus())
	}
}

func TestRequestRide_NilClients(t *testing.T) {
	// No location/driver clients — ride should still be created as REQUESTED.
	svc := newSvc(t, nil, nil)
	resp, err := svc.RequestRide(context.Background(), rideReq("p_1"))
	if err != nil {
		t.Fatalf("RequestRide with nil clients: %v", err)
	}
	if resp.GetStatus() != ridev1.RideStatus_REQUESTED {
		t.Errorf("expected REQUESTED, got %v", resp.GetStatus())
	}
}

func TestRequestRide_MissingPickup(t *testing.T) {
	svc := newSvc(t, nil, nil)
	_, err := svc.RequestRide(context.Background(), &ridev1.RequestRideRequest{PassengerId: "p_1"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument, got %v", err)
	}
}

func TestGetRide_NotFound(t *testing.T) {
	svc := newSvc(t, nil, nil)
	_, err := svc.GetRide(context.Background(), &ridev1.GetRideRequest{Id: "ghost"})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound, got %v", err)
	}
}

func TestUpdateRideStatus_Lifecycle(t *testing.T) {
	loc := &fakeLocationClient{drivers: []*locationv1.NearbyDriver{nearbyDriver("drv_1")}}
	drv := &fakeDriverClient{available: map[string]bool{"drv_1": true}}
	svc := newSvc(t, loc, drv)
	ctx := context.Background()

	ride, _ := svc.RequestRide(ctx, rideReq("p_1"))
	id := ride.GetId()

	steps := []ridev1.RideStatus{
		ridev1.RideStatus_ON_THE_WAY,
		ridev1.RideStatus_ONGOING,
		ridev1.RideStatus_COMPLETED,
	}
	for _, st := range steps {
		resp, err := svc.UpdateRideStatus(ctx, &ridev1.UpdateRideStatusRequest{Id: id, Status: st})
		if err != nil {
			t.Fatalf("UpdateRideStatus %v: %v", st, err)
		}
		if resp.GetStatus() != st {
			t.Errorf("expected %v, got %v", st, resp.GetStatus())
		}
	}

	// After completion, fare should be calculated.
	final, _ := svc.GetRide(ctx, &ridev1.GetRideRequest{Id: id})
	if final.GetFare() <= 0 {
		t.Errorf("expected positive fare, got %f", final.GetFare())
	}
	if final.GetCompletedAt() == 0 {
		t.Error("completed_at should be set")
	}
}

func TestUpdateRideStatus_UnspecifiedRejected(t *testing.T) {
	loc := &fakeLocationClient{drivers: []*locationv1.NearbyDriver{nearbyDriver("drv_1")}}
	drv := &fakeDriverClient{available: map[string]bool{"drv_1": true}}
	svc := newSvc(t, loc, drv)
	ctx := context.Background()

	ride, _ := svc.RequestRide(ctx, rideReq("p_1"))
	_, err := svc.UpdateRideStatus(ctx, &ridev1.UpdateRideStatusRequest{Id: ride.GetId()})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument for unspecified status, got %v", err)
	}
}

func TestListMyRides(t *testing.T) {
	svc := newSvc(t, nil, nil)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if _, err := svc.RequestRide(ctx, rideReq("p_1")); err != nil {
			t.Fatalf("RequestRide %d: %v", i, err)
		}
	}
	// Different passenger
	_, _ = svc.RequestRide(ctx, rideReq("p_2"))

	resp, err := svc.ListMyRides(ctx, &ridev1.ListMyRidesRequest{UserId: "p_1", Role: "passenger", Limit: 10})
	if err != nil {
		t.Fatalf("ListMyRides: %v", err)
	}
	if len(resp.GetRides()) != 3 {
		t.Fatalf("expected 3 rides, got %d", len(resp.GetRides()))
	}
}

func TestRequestRide_Pool(t *testing.T) {
	loc := &fakeLocationClient{
		drivers: []*locationv1.NearbyDriver{
			{DriverId: "drv_1", Latitude: 40.712, Longitude: -74.005, DistanceMeters: 300},
		},
	}
	drv := &fakeDriverClient{}
	s := newSvc(t, loc, drv)
	ctx := context.Background()

	// 1st pool request: creates new pool trip, accepted by drv_1
	ride1, err := s.RequestRide(ctx, &ridev1.RequestRideRequest{
		PassengerId: "p_1",
		Pickup:      &ridev1.GeoPoint{Latitude: 40.7128, Longitude: -74.0060},
		Dropoff:     &ridev1.GeoPoint{Latitude: 40.7580, Longitude: -73.9855},
		Type:        ridev1.RideType_POOL,
	})
	if err != nil {
		t.Fatalf("RequestRide pool 1: %v", err)
	}
	if ride1.GetType() != ridev1.RideType_POOL {
		t.Errorf("expected RideType_POOL, got %v", ride1.GetType())
	}
	if _, err := s.AcceptRide(ctx, &ridev1.AcceptRideRequest{Id: ride1.GetId(), DriverId: "drv_1"}); err != nil {
		t.Fatalf("AcceptRide pool: %v", err)
	}

	// 2nd pool request nearby: joins existing pool trip
	ride2, err := s.RequestRide(ctx, &ridev1.RequestRideRequest{
		PassengerId: "p_2",
		Pickup:      &ridev1.GeoPoint{Latitude: 40.7130, Longitude: -74.0062},
		Dropoff:     &ridev1.GeoPoint{Latitude: 40.7582, Longitude: -73.9850},
		Type:        ridev1.RideType_POOL,
	})
	if err != nil {
		t.Fatalf("RequestRide pool 2: %v", err)
	}
	if ride2.GetId() != ride1.GetId() {
		t.Errorf("expected p_2 to join ride1 (%s), got %s", ride1.GetId(), ride2.GetId())
	}
	if ride2.GetRiderCount() != 2 {
		t.Errorf("expected rider count 2, got %d", ride2.GetRiderCount())
	}
}
