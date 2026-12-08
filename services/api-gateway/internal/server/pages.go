package server

import (
	"net/http"

	"ms/api-gateway/internal/auth"
	driverv1 "ms/proto/gen/driver/v1"
	userv1 "ms/proto/gen/user/v1"
)

func (a *App) pageIndex(w http.ResponseWriter, r *http.Request) {
	a.render(w, "index", PageData{User: auth.FromContext(r.Context())})
}

func (a *App) pageLogin(w http.ResponseWriter, r *http.Request) {
	if auth.FromContext(r.Context()) != nil {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	a.render(w, "login", PageData{})
}

func (a *App) pageRegister(w http.ResponseWriter, r *http.Request) {
	if auth.FromContext(r.Context()) != nil {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	a.render(w, "register", PageData{})
}

func (a *App) pageDashboard(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	a.render(w, "dashboard", PageData{User: u, UserName: a.userName(r.Context(), u)})
}

func (a *App) pageRides(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	a.render(w, "rides", PageData{User: u, UserName: a.userName(r.Context(), u)})
}

func (a *App) pageRide(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	a.render(w, "ride", PageData{User: u, UserName: a.userName(r.Context(), u), RideID: r.PathValue("id")})
}

// pageDriver renders the driver dashboard. If the driver is not yet onboarded
// it shows the onboarding form; otherwise it shows the availability + map view.
// The demo driver account (driver@demo.com) is auto-onboarded so demo logins
// land straight on the live map and ride offers view.
func (a *App) pageDriver(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	onboarded := false
	rating := 5.0
	if u != nil {
		if drv, err := a.clients.Driver.GetDriver(r.Context(), &driverv1.GetDriverRequest{Id: u.ID}); err == nil {
			onboarded = true
			if drv.GetRating() > 0 {
				rating = drv.GetRating()
			}
		} else if usr, uErr := a.clients.User.GetProfile(r.Context(), &userv1.GetProfileRequest{UserId: u.ID}); uErr == nil && usr.GetEmail() == "driver@demo.com" {
			if drv, oErr := a.clients.Driver.OnboardDriver(r.Context(), &driverv1.OnboardDriverRequest{
				UserId: u.ID, LicenseNumber: "DL-DEMO-2026", VehiclePlate: "NYC-DEMO", VehicleModel: "Tesla Model 3 2025",
			}); oErr == nil {
				onboarded = true
				if drv.GetRating() > 0 {
					rating = drv.GetRating()
				}
			}
		}
	}
	a.render(w, "driver", PageData{User: u, UserName: a.userName(r.Context(), u), Onboarded: onboarded, DriverRating: rating})
}
