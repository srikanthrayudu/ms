package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/starfederation/datastar-go/datastar"

	"ms/api-gateway/internal/auth"
	paymentv1 "ms/proto/gen/payment/v1"
	ridev1 "ms/proto/gen/ride/v1"
)

// apiListPayments returns the authenticated user's payment history as a Datastar patch.
func (a *App) apiListPayments(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context())
	role := r.URL.Query().Get("role")
	if role == "" {
		role = user.Role
	}
	resp, err := a.clients.Payment.ListPayments(r.Context(), &paymentv1.ListPaymentsRequest{
		UserId: user.ID, Role: role, Limit: 20,
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		_ = sse.PatchElements(fmt.Sprintf(`<div id="payment-list" class="error">%s</div>`, escapeHTML(err.Error())))
		return
	}
	_ = sse.PatchElements(renderPaymentList(resp))
}

// apiGetPayment returns a single ride's payment.
func (a *App) apiGetPayment(w http.ResponseWriter, r *http.Request) {
	resp, err := a.clients.Payment.GetPayment(r.Context(), &paymentv1.GetPaymentRequest{
		RideId: r.PathValue("rideId"),
	})
	sse := datastar.NewSSE(w, r)
	if err != nil {
		_ = sse.PatchElements(`<div id="payment-detail" class="error">Payment not found.</div>`)
		return
	}
	_ = sse.PatchElements(renderPaymentCard(resp))
}

func renderPaymentList(resp *paymentv1.ListPaymentsResponse) string {
	if len(resp.GetPayments()) == 0 {
		return `<div id="payment-list" class="muted" style="padding:24px 0;text-align:center">No payments yet. Complete a trip to see your history.</div>`
	}
	rows := ""
	for _, p := range resp.GetPayments() {
		rid := p.GetRideId()
		if len(rid) > 12 {
			rid = rid[:12]
		}
		pid := p.GetId()
		if len(pid) > 12 {
			pid = pid[:12]
		}
		rows += fmt.Sprintf(`<tr>
			<td>%s</td>
			<td><code>%s</code></td>
			<td><code>%s</code> <span class="muted" style="font-size:11px;">Visa •••• 4242 → Driver</span></td>
			<td class="money">$%.2f</td>
			<td><span class="chip %s">%s</span></td>
			<td><button type="button" class="btn ghost sm" onclick="openReceiptModal('%s','%s','%s','%.2f','%s')">🧾 Receipt</button></td>
		</tr>`,
			formatUnix(p.GetCreatedAt()),
			rid,
			pid,
			p.GetAmount(),
			paymentStatusChip(p.GetStatus()),
			paymentStatusLabel(p.GetStatus()),
			p.GetId(), p.GetRideId(), formatUnix(p.GetCreatedAt()), p.GetAmount(), paymentStatusLabel(p.GetStatus()),
		)
	}
	return fmt.Sprintf(`<div id="payment-list">
		<div class="payments-header">
			<div></div>
			<div class="total-badge">
				<span>Total</span>
				<strong>$%.2f</strong>
			</div>
		</div>
		<table class="payment-table">
			<thead><tr><th>Date</th><th>Ride</th><th>Transfer</th><th>Amount</th><th>Status</th><th></th></tr></thead>
			<tbody>%s</tbody>
		</table>
	</div>`, resp.GetTotal(), rows)
}

func formatUnix(ts int64) string {
	if ts == 0 {
		return "—"
	}
	t := time.Unix(ts, 0)
	return t.Format("Jan 2, 15:04")
}

func paymentStatusLabel(s paymentv1.PaymentStatus) string {
	switch s {
	case paymentv1.PaymentStatus_COMPLETED:
		return "Paid"
	case paymentv1.PaymentStatus_PENDING:
		return "Pending"
	case paymentv1.PaymentStatus_FAILED:
		return "Failed"
	case paymentv1.PaymentStatus_REFUNDED:
		return "Refunded"
	default:
		return s.String()
	}
}

func paymentStatusChip(s paymentv1.PaymentStatus) string {
	switch s {
	case paymentv1.PaymentStatus_COMPLETED:
		return "chip chip-green"
	case paymentv1.PaymentStatus_PENDING:
		return "chip chip-amber"
	case paymentv1.PaymentStatus_FAILED:
		return "chip chip-red"
	case paymentv1.PaymentStatus_REFUNDED:
		return "chip chip-blue"
	default:
		return "chip chip-muted"
	}
}

func renderPaymentCard(p *paymentv1.Payment) string {
	return fmt.Sprintf(`<div id="payment-detail" class="card">
		<h3>Payment <code>%s</code></h3>
		<div>Ride: <code>%s</code></div>
		<div>Amount: <strong>$%.2f</strong></div>
		<div>Status: <span class="badge %s">%s</span></div>
	</div>`, p.GetId(), p.GetRideId(), p.GetAmount(),
		paymentStatusChip(p.GetStatus()), paymentStatusLabel(p.GetStatus()))
}

// pagePayments renders the payment history page.
func (a *App) pagePayments(w http.ResponseWriter, r *http.Request) {
	u := auth.FromContext(r.Context())
	a.render(w, "payments", PageData{User: u, UserName: a.userName(r.Context(), u)})
}

// apiDemoTransfer settles (if needed) and returns a demo money-transfer receipt
// for a completed ride, including optional tip and driver payout split.
func (a *App) apiDemoTransfer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	rideID := r.PathValue("rideId")
	var req struct {
		Tip    float64 `json:"tip"`
		Method string  `json:"method"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Tip < 0 {
		req.Tip = 0
	}
	if req.Method == "" {
		req.Method = "Visa •••• 4242"
	}

	p, err := a.clients.Payment.GetPayment(r.Context(), &paymentv1.GetPaymentRequest{RideId: rideID})
	if err != nil {
		// Give the async NATS rides.*.completed consumer a brief moment to finish writing.
		time.Sleep(150 * time.Millisecond)
		p, err = a.clients.Payment.GetPayment(r.Context(), &paymentv1.GetPaymentRequest{RideId: rideID})
	}
	if err != nil {
		// Fallback: settle directly if async consumer hasn't processed yet.
		ride, rErr := a.clients.Ride.GetRide(r.Context(), &ridev1.GetRideRequest{Id: rideID})
		if rErr != nil {
			http.Error(w, `{"error":"ride not found"}`, http.StatusNotFound)
			return
		}
		p, err = a.clients.Payment.ChargeRide(r.Context(), &paymentv1.ChargeRideRequest{
			RideId:      ride.GetId(),
			PassengerId: ride.GetPassengerId(),
			DriverId:    ride.GetDriverId(),
			Amount:      ride.GetFare(),
		})
		if err != nil {
			// If SQLITE_BUSY occurred because NATS handler just inserted it, read it back.
			time.Sleep(100 * time.Millisecond)
			p, err = a.clients.Payment.GetPayment(r.Context(), &paymentv1.GetPaymentRequest{RideId: rideID})
			if err != nil {
				http.Error(w, `{"error":"failed to settle payment"}`, http.StatusInternalServerError)
				return
			}
		}
	}

	base := p.GetAmount()
	total := base + req.Tip
	driverPayout := base*0.85 + req.Tip
	platformFee := base * 0.15

	_ = json.NewEncoder(w).Encode(map[string]any{
		"payment_id":        p.GetId(),
		"ride_id":           p.GetRideId(),
		"tx_ref":            fmt.Sprintf("tx_%s_%d", p.GetId(), time.Now().Unix()%10000),
		"base_amount":       base,
		"tip_amount":        req.Tip,
		"total_transferred": total,
		"driver_payout":     driverPayout,
		"platform_fee":      platformFee,
		"from_account":      req.Method,
		"to_account":        "Driver Wallet (" + p.GetDriverId() + ")",
		"status":            "SETTLED",
	})
}
