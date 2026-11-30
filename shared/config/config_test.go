package config

import "testing"

func TestEnv(t *testing.T) {
	const key = "SWIFTRIDE_TEST_ENV_KEY"

	if got := Env(key, "default-val"); got != "default-val" {
		t.Fatalf("unset Env() = %q, want %q", got, "default-val")
	}

	t.Setenv(key, "")
	if got := Env(key, "fallback"); got != "fallback" {
		t.Fatalf("empty Env() = %q, want %q", got, "fallback")
	}

	t.Setenv(key, "custom-val")
	if got := Env(key, "fallback"); got != "custom-val" {
		t.Fatalf("set Env() = %q, want %q", got, "custom-val")
	}
}
