package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"ms/api-gateway/internal/clients"
	"ms/api-gateway/internal/config"
	"ms/api-gateway/internal/server"
)

func TestGatewayWiring(t *testing.T) {
	t.Setenv("LOG_LEVEL", "debug")
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("cfg.Validate: %v", err)
	}

	cl, err := clients.New(clients.Config{
		UserAddr:         "passthrough:///localhost:50051",
		DriverAddr:       "passthrough:///localhost:50052",
		LocationAddr:     "passthrough:///localhost:50053",
		RideAddr:         "passthrough:///localhost:50054",
		PaymentAddr:      "passthrough:///localhost:50055",
		NotificationAddr: "passthrough:///localhost:50056",
	})
	if err != nil {
		t.Fatalf("clients.New: %v", err)
	}
	defer cl.Close()

	app, err := server.New(cfg, cl, nil)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	app.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", rec.Code)
	}
}
