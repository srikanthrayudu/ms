package telemetry

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInitAndHandlers(t *testing.T) {
	shutdown := Init("test-service")
	if shutdown == nil {
		t.Fatal("Init returned nil shutdown func")
	}
	shutdown()

	if ServerStatsHandler() == nil {
		t.Error("ServerStatsHandler returned nil")
	}
	if ClientStatsHandler() == nil {
		t.Error("ClientStatsHandler returned nil")
	}

	h := MetricsHandler()
	if h == nil {
		t.Fatal("MetricsHandler returned nil")
	}
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("MetricsHandler status = %d, want 200", rec.Code)
	}

	// Empty addr should be a safe no-op.
	StartMetricsServer("")
}
