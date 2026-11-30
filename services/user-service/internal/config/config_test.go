package config

import "testing"

func TestLoadAndValidate(t *testing.T) {
	t.Setenv("GRPC_ADDR", ":60051")
	t.Setenv("JWT_SECRET", "a-very-strong-secret-key-12345")
	t.Setenv("LOG_LEVEL", "info")

	cfg := Load()
	if cfg.GRPCAddr != ":60051" {
		t.Errorf("GRPCAddr = %q, want :60051", cfg.GRPCAddr)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate valid config: %v", err)
	}

	bad := Config{JWTSecret: "super-secret-change-me", LogLevel: "info"}
	if err := bad.Validate(); err == nil {
		t.Error("expected error for default secret in info mode")
	}

	dbg := Config{JWTSecret: "super-secret-change-me", LogLevel: "debug"}
	if err := dbg.Validate(); err != nil {
		t.Errorf("expected debug mode to allow default secret: %v", err)
	}

	short := Config{JWTSecret: "short", LogLevel: "debug"}
	if err := short.Validate(); err == nil {
		t.Error("expected error for short secret")
	}
}
