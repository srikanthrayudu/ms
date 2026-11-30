package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ms/api-gateway/internal/config"
	msauth "ms/shared/auth"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	app, err := New(config.Config{
		JWTSecret: "test-secret",
		LogLevel:  "error",
	}, nil, nil)
	if err != nil {
		t.Fatalf("New app: %v", err)
	}
	return app
}

func TestRoutes_HealthAndPublicPages(t *testing.T) {
	app := newTestApp(t)
	h := app.Routes()

	for _, path := range []string{"/healthz", "/metrics", "/", "/login", "/register", "/ops", "/static/map-engine.js"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, rec.Code)
		}
	}

	// Protected page redirects when unauthenticated
	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Errorf("GET /dashboard unauthenticated = %d, want 303", rec.Code)
	}
}

func TestHelpers(t *testing.T) {
	if got := escapeHTML(`<script>"a"&'b'</script>`); got != `&lt;script&gt;&quot;a&quot;&amp;&#39;b&#39;&lt;/script&gt;` {
		t.Errorf("escapeHTML = %q", got)
	}

	cases := map[string]string{
		"MATCHED":    "matched",
		"ON_THE_WAY": "coming",
		"ONGOING":    "active",
		"COMPLETED":  "done",
		"CANCELLED":  "cancelled",
		"REQUESTED":  "pending",
	}
	for in, want := range cases {
		if got := statusClass(in); got != want {
			t.Errorf("statusClass(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestApiRideCheckin(t *testing.T) {
	app := newTestApp(t)
	h := app.Routes()

	tok, _, err := msauth.Issue("test-secret", "u-1", "passenger", time.Hour)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"safe", `{"safetyAction":"safe","trustedContact":"Alex"}`, "Safe &amp; Checked In"},
		{"sos", `{"safetyAction":"sos","trustedContact":"Alex"}`, "SOS Alert Dispatched"},
		{"overdue", `{"safetyAction":"overdue","trustedContact":"Alex"}`, "Grace Period Expired"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/rides/ride-1/checkin", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(&http.Cookie{Name: "token", Value: tok})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("response body missing %q: %s", tc.want, rec.Body.String())
			}
		})
	}
}

func TestApiEstimateFare(t *testing.T) {
	app := newTestApp(t)
	h := app.Routes()

	req := httptest.NewRequest(http.MethodPost, "/api/fare/estimate", strings.NewReader(`{"distance_meters":5000,"riders":1,"surge":1.5,"ride_type":"SOLO"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"total_fare"`) {
		t.Errorf("unexpected body: %s", rec.Body.String())
	}
}
