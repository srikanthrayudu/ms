package config

import "testing"

func TestLoad(t *testing.T) {
	cfg := Load()
	if cfg.GRPCAddr != ":50053" || cfg.DBPath != "data/location-service.db" || cfg.LogLevel != "info" || cfg.MetricsAddr != ":9092" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("GRPC_ADDR", ":60053")
	t.Setenv("NATS_URL", "nats://nats:4222")
	cfg = Load()
	if cfg.GRPCAddr != ":60053" || cfg.NATSURL != "nats://nats:4222" {
		t.Errorf("env override failed: %+v", cfg)
	}
}
