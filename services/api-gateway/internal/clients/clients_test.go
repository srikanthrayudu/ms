package clients

import "testing"

func TestNewAndClose(t *testing.T) {
	c, err := New(Config{
		UserAddr:         "passthrough:///localhost:50051",
		DriverAddr:       "passthrough:///localhost:50052",
		LocationAddr:     "passthrough:///localhost:50053",
		RideAddr:         "passthrough:///localhost:50054",
		PaymentAddr:      "passthrough:///localhost:50055",
		NotificationAddr: "passthrough:///localhost:50056",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	if c.User == nil || c.Driver == nil || c.Location == nil || c.Ride == nil || c.Payment == nil || c.Notification == nil {
		t.Fatalf("expected all 6 service clients to be initialized: %+v", c)
	}
}
