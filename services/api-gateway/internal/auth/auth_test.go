package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	msauth "ms/shared/auth"
)

func TestContextHelpers(t *testing.T) {
	if got := FromContext(nil); got != nil {
		t.Errorf("FromContext(nil) = %+v, want nil", got)
	}
	if got := FromContext(context.Background()); got != nil {
		t.Errorf("FromContext(empty) = %+v, want nil", got)
	}

	u := &User{ID: "u1", Role: "passenger"}
	ctx := WithUser(context.Background(), u)
	got := FromContext(ctx)
	if got == nil || got.ID != "u1" || got.Role != "passenger" {
		t.Errorf("FromContext = %+v, want %+v", got, u)
	}
}

func TestFromRequest(t *testing.T) {
	const secret = "test-jwt-secret"

	// Missing cookie
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := FromRequest(req, secret); got != nil {
		t.Errorf("expected nil without cookie, got %+v", got)
	}

	// Invalid token cookie
	reqBad := httptest.NewRequest(http.MethodGet, "/", nil)
	reqBad.AddCookie(&http.Cookie{Name: "token", Value: "not-a-jwt"})
	if got := FromRequest(reqBad, secret); got != nil {
		t.Errorf("expected nil for invalid token, got %+v", got)
	}

	// Valid token cookie
	tok, _, err := msauth.Issue(secret, "usr_42", "driver", time.Hour)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	reqOK := httptest.NewRequest(http.MethodGet, "/", nil)
	reqOK.AddCookie(&http.Cookie{Name: "token", Value: tok})
	got := FromRequest(reqOK, secret)
	if got == nil || got.ID != "usr_42" || got.Role != "driver" {
		t.Errorf("FromRequest = %+v, want usr_42/driver", got)
	}
}
