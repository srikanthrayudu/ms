package config

import "testing"

func TestLoad(t *testing.T) {
	cfg := Load()
	if cfg.GRPCAddr != ":50055" || cfg.DBPath != "data/payment-service.db" || cfg.LogLevel != "info" || cfg.MetricsAddr != ":9094" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("GRPC_ADDR", ":60055")
	t.Setenv("LOG_LEVEL", "warn")
	cfg = Load()
	if cfg.GRPCAddr != ":60055" || cfg.LogLevel != "warn" {
		t.Errorf("env override failed: %+v", cfg)
	}
}
