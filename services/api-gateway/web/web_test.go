package web

import (
	"io/fs"
	"testing"
)

func TestEmbeddedAssets(t *testing.T) {
	templates := []string{
		"templates/layout.html",
		"templates/index.html",
		"templates/login.html",
		"templates/register.html",
		"templates/dashboard.html",
		"templates/ride.html",
		"templates/driver.html",
		"templates/payments.html",
		"templates/ops.html",
	}
	for _, p := range templates {
		if _, err := fs.Stat(TemplatesFS, p); err != nil {
			t.Errorf("missing embedded template %s: %v", p, err)
		}
	}

	statics := []string{
		"static/style.css",
		"static/map-engine.js",
		"static/components.js",
	}
	for _, p := range statics {
		if _, err := fs.Stat(StaticFS, p); err != nil {
			t.Errorf("missing embedded static asset %s: %v", p, err)
		}
	}
}
