package config

import "testing"

func TestLoad(t *testing.T) {
	cfg := Load()
	if cfg.GRPCAddr != ":50056" || cfg.DBPath != "data/notification-service.db" || cfg.LogLevel != "info" || cfg.MetricsAddr != ":9095" {
		t.Errorf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("GRPC_ADDR", ":60056")
	t.Setenv("METRICS_ADDR", ":9195")
	cfg = Load()
	if cfg.GRPCAddr != ":60056" || cfg.MetricsAddr != ":9195" {
		t.Errorf("env override failed: %+v", cfg)
	}
}
