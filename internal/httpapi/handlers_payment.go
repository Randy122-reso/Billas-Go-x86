// handlers_payment.go — pay create/status, webhook multi-provider, cron endpoint,
// notification listener (§13).
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// POST /api/pay/create — buat order hotspot + transaksi (publik, rate limit §13).
func (s *Server) handlePayCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	client := clientFrom(r)
	if !s.rateLimit(w, r, "pay-create-ip:"+client.SourceIP, 10, time.Minute) {
		return
	}
	var req struct {
		PackageCode string `json:"packageCode"`
		Provider    string `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "body JSON invalid")
		return
	}
	pkgs, err := store.ListPackages(ctx, s.db, true)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, "gagal memuat paket")
		return
	}
	var pkg *store.Package
	for _, p := range pkgs {
		if p.Code == req.PackageCode && p.ServiceType == "hotspot" {
			pkg = p
		}
	}
	if pkg == nil {
		httpErrorJSON(w, http.StatusNotFound, "paket tidak ditemukan")
		return
	}
	order, _, err := s.orders.CreateHotspotOrder(ctx, pkg, "hotspot", s.cfg.QrisStaticUniqueCode, 15)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	provider, _, result, err := s.payments.CreateTransactionForOrder(ctx, order, "Pelanggan", req.Provider)
	if err != nil {
		httpErrorJSON(w, http.StatusBadGateway, err.Error())
		return
	}
	statusURL := "/api/pay/status/" + order.PublicToken
	resp := map[string]any{
		"orderId":       order.PublicToken,
		"payableAmount": order.PayableAmount,
		"statusUrl":     statusURL,
		"paymentUrl":    result.PaymentURL,
		"provider":      provider,
	}
	if result.QRString != "" || s.qrForOrder(order) != "" {
		resp["qrDataUri"], _ = s.qrDataURI(s.qrForOrder(order))
	}
	writeJSON(w, http.StatusOK, resp)
}

// qrForOrder pilih QR: qris_static nominal terkunci atau dari gateway.
func (s *Server) qrForOrder(order *store.Order) string {
	if !s.cfg.QrisStaticEnabled || s.cfg.QrisStaticPayload == "" {
		return ""
	}
	out, err := qrisWithAmount(s.cfg.QrisStaticPayload, order.PayableAmount)
	if err != nil {
		return ""
	}
	return out
}

// GET /api/pay/status/{orderId} — polling status (Lampiran A.1).
func (s *Server) handlePayStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	order, err := store.GetOrderByToken(ctx, s.db, r.PathValue("orderId"))
	if err != nil || order == nil {
		// Data milik orang lain 404 supaya keberadaan tidak bocor (§13).
		httpErrorJSON(w, http.StatusNotFound, "order tidak ditemukan")
		return
	}
	voucherURL := ""
	if order.Status == "paid" {
		voucherURL = "/voucher/" + order.PublicToken
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        order.Status,
		"payableAmount": order.PayableAmount,
		"expiresAt":     deref(order.ExpiresAt),
		"voucherUrl":    voucherURL,
	})
}

// POST /api/webhook/{provider} — webhook multi-provider §14.5.
func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if s.webhook.Provider(provider) == nil || provider == "qris_static" {
		httpErrorJSON(w, http.StatusNotFound, "provider tidak dikenal")
		return
	}
	// 1. Raw body dulu dengan batas 256 KiB; lebih besar 413 (§14.5-1).
	raw, err := support.RawBody(r, 256*1024)
	if errors.Is(err, support.ErrBodyTooLarge) {
		httpErrorJSON(w, http.StatusRequestEntityTooLarge, "body melebihi 256 KiB")
		return
	}
	if err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "body tidak terbaca")
		return
	}
	// 2. Verifikasi signature per provider; gagal 401 tanpa efek bisnis.
	res, err := s.webhook.Handle(r.Context(), provider, r.Header, raw, false)
	if err != nil {
		httpErrorJSON(w, http.StatusUnauthorized, err.Error())
		return
	}
	// 6. Jawab 200 {"status":"ok"} sesudah transaksi commit; provider yang retry
	// kena idempotency, bukan efek dobel (§14.5-6).
	writeJSON(w, http.StatusOK, map[string]string{"status": res.Status})
}

// POST /internal/cron/run — cron, header X-Cron-Token atau HMAC (§13, internal token).
func (s *Server) handleCronRun(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.CronEnabled {
		httpErrorJSON(w, http.StatusForbidden, "CRON_ENABLED=false")
		return
	}
	token := r.Header.Get("X-Cron-Token")
	if s.cfg.CronHMACEnabled {
		sig := r.Header.Get("X-Cron-Signature")
		want := support.HMACSHA256Hex([]byte(s.cfg.SessionSecret), mustReadBody(r))
		if !support.ConstantTimeEqual(sig, want) {
			httpErrorJSON(w, http.StatusUnauthorized, "HMAC cron salah")
			return
		}
	} else if token == "" || s.cfg.CronToken == "" || !support.ConstantTimeEqual(token, s.cfg.CronToken) {
		// Token cron salah 401 (§13).
		httpErrorJSON(w, http.StatusUnauthorized, "token cron salah")
		return
	}
	intervals := s.cronIntervals()
	deps := s.cronDeps()
	tasks := domain.RunAll(r.Context(), deps, intervals)
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "tasks": tasks})
}

// POST /api/internal/qris-notification — listener fase 2, flag OFF default, HMAC (§21.2).
func (s *Server) handleQrisNotification(w http.ResponseWriter, r *http.Request) {
	if !s.resolver.ListenerEnabled() {
		httpErrorJSON(w, http.StatusForbidden, "notification listener OFF")
		return
	}
	raw, err := support.RawBody(r, 256*1024)
	if err != nil {
		httpErrorJSON(w, http.StatusRequestEntityTooLarge, "body terlalu besar")
		return
	}
	sig := r.Header.Get("X-Notification-Signature")
	want := support.HMACSHA256Hex([]byte(s.cfg.QrisNotificationHMACSecret), raw)
	if !support.ConstantTimeEqual(sig, want) {
		httpErrorJSON(w, http.StatusUnauthorized, "HMAC listener salah")
		return
	}
	var payload struct {
		Amount    int64  `json:"amount"`
		PaidAt    string `json:"paid_at"`
		Reference string `json:"reference"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "payload tidak valid")
		return
	}
	// Aturan ambigu (§21.2-3): notifikasi selalu dicatat unmatched — rekonsiliasi
	// manual tetap sumber kebenaran; tidak pernah auto-lunas dari listener.
	_ = s.recon.RecordUnmatched(r.Context(), payload.Amount, payload.PaidAt, payload.Reference, 0, clientFrom(r).SourceIP)
	writeJSON(w, http.StatusOK, map[string]string{"status": "unmatched"})
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

var _ = time.Minute
