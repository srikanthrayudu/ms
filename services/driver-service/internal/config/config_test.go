package config

import "testing"

func TestLoad(t *testing.T) {
	cfg := Load()
	if cfg.GRPCAddr != ":50052" || cfg.DBPath != "data/driver-service.db" || cfg.LogLevel != "info" || cfg.MetricsAddr != ":9091" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("GRPC_ADDR", ":60052")
	t.Setenv("LOG_LEVEL", "debug")
	cfg = Load()
	if cfg.GRPCAddr != ":60052" || cfg.LogLevel != "debug" {
		t.Errorf("env override failed: %+v", cfg)
	}
}
