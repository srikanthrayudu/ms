package config

import "testing"

func TestLoadAndValidate(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9000")
	t.Setenv("JWT_SECRET", "a-very-strong-secret-key-12345")
	t.Setenv("LOG_LEVEL", "info")

	cfg := Load()
	if cfg.HTTPAddr != ":9000" {
		t.Errorf("HTTPAddr = %q, want :9000", cfg.HTTPAddr)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate valid config: %v", err)
	}

	// Default placeholder secret rejected in non-debug mode
	bad := Config{JWTSecret: "super-secret-change-me", LogLevel: "info"}
	if err := bad.Validate(); err == nil {
		t.Error("expected error for default secret in info mode")
	}

	// Placeholder allowed in debug mode
	dbg := Config{JWTSecret: "super-secret-change-me", LogLevel: "debug"}
	if err := dbg.Validate(); err != nil {
		t.Errorf("expected debug mode to allow default secret: %v", err)
	}

	// Short secret rejected
	short := Config{JWTSecret: "short", LogLevel: "debug"}
	if err := short.Validate(); err == nil {
		t.Error("expected error for short secret")
	}
}
