package config

import "testing"

func TestLoad(t *testing.T) {
	cfg := Load()
	if cfg.GRPCAddr != ":50054" || cfg.DBPath != "data/ride-service.db" || cfg.LogLevel != "info" || cfg.MetricsAddr != ":9093" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("GRPC_ADDR", ":60054")
	t.Setenv("LOCATION_SERVICE_ADDR", "loc:50053")
	cfg = Load()
	if cfg.GRPCAddr != ":60054" || cfg.LocationServiceAddr != "loc:50053" {
		t.Errorf("env override failed: %+v", cfg)
	}
}
