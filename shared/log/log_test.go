package log

import (
	"context"
	"log/slog"
	"testing"
)

func TestNew(t *testing.T) {
	cases := []struct {
		levelStr string
		enabled  slog.Level
		disabled slog.Level
		hasDis   bool
	}{
		{"debug", slog.LevelDebug, slog.LevelDebug, false},
		{"DEBUG", slog.LevelDebug, slog.LevelDebug, false},
		{"info", slog.LevelInfo, slog.LevelDebug, true},
		{"warn", slog.LevelWarn, slog.LevelInfo, true},
		{"error", slog.LevelError, slog.LevelWarn, true},
		{"unknown", slog.LevelInfo, slog.LevelDebug, true},
	}

	ctx := context.Background()
	for _, tc := range cases {
		l := New("test-svc", tc.levelStr)
		if l == nil {
			t.Fatalf("New(%q) returned nil", tc.levelStr)
		}
		if !l.Enabled(ctx, tc.enabled) {
			t.Errorf("New(%q) should enable level %v", tc.levelStr, tc.enabled)
		}
		if tc.hasDis && l.Enabled(ctx, tc.disabled) {
			t.Errorf("New(%q) should not enable level %v", tc.levelStr, tc.disabled)
		}
	}
}
