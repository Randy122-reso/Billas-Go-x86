// handlers_wifi.go — captive portal RTRWNET Modul 5 (§14.4).
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// GET /wifi — validasi SSID, catat session, terbitkan token HMAC, tampilkan paket.
// Dengan ?stage=pay&order=<token> menampilkan halaman pembayaran captive
// (wifi/payment.html §15.2) yang menjadi tujuan wifi.js setelah order dibuat.
func (s *Server) handleWifiPortal(w http.ResponseWriter, r *http.Request) {
	if !s.resolver.CaptiveEnabled() || !s.cfg.HotspotEnabled {
		web.RenderError(s.render, w, http.StatusForbidden, "captive portal OFF")
		return
	}
	q := r.URL.Query()
	if q.Get("stage") == "pay" {
		order, err := store.GetOrderByToken(r.Context(), s.db, q.Get("order"))
		if err != nil || order == nil || order.Source != "captive_portal" {
			web.RenderError(s.render, w, http.StatusNotFound, "order tidak ditemukan")
			return
		}
		s.renderWifiPayment(w, r, order)
		return
	}
	ssid := q.Get("ssid")
	client := clientFrom(r)
	mac := support.NormalizeMAC(q.Get("client_mac"))
	token, err := s.captive.IssueToken(r.Context(), atoi64(q.Get("router_id")), ssid, mac, q.Get("client_ip"))
	if err != nil {
		if errors.Is(err, domain.ErrSSIDNotAllowed) {
			web.RenderError(s.render, w, http.StatusForbidden, "SSID tidak diizinkan")
			return
		}
		web.RenderError(s.render, w, http.StatusBadRequest, "session captive gagal: "+err.Error())
		return
	}
	pkgs, _ := store.ListPackages(r.Context(), s.db, true)
	captive := []*store.Package{}
	for _, p := range pkgs {
		if p.AvailableOnCaptive && p.ServiceType == "hotspot" {
			captive = append(captive, p)
		}
	}
	_ = client
	s.render.Page(w, r, http.StatusOK, "wifi/portal.html", map[string]any{
		"Title":    s.cfg.WifiBrandName,
		"Brand":    s.cfg.WifiBrandName,
		"SSID":     ssid,
		"Token":    token,
		"Packages": captive,
		"TermsURL": s.cfg.WifiTermsURL,
	})
}

// renderWifiPayment menampilkan halaman pembayaran captive: nominal, poster QR
// bila tersedia, countdown expire, dan polling status oleh wifi.js.
func (s *Server) renderWifiPayment(w http.ResponseWriter, r *http.Request, order *store.Order) {
	expires := ""
	if order.ExpiresAt != nil {
		expires = *order.ExpiresAt
	}
	s.render.Page(w, r, http.StatusOK, "wifi/payment.html", map[string]any{
		"Title":        "Pembayaran WiFi",
		"Brand":        s.cfg.WifiBrandName,
		"PayableHuman": qrisFormatRupiah(order.PayableAmount),
		"Poster":       s.posterForOrder(r.Context(), order),
		"ExpiresAt":    expires,
		"OrderToken":   order.PublicToken,
	})
}

// POST /api/wifi/pay/create — order captive (session token, rate limit IP+MAC).
func (s *Server) handleWifiPayCreate(w http.ResponseWriter, r *http.Request) {
	if !s.resolver.CaptiveEnabled() {
		httpErrorJSON(w, http.StatusForbidden, "captive portal OFF")
		return
	}
	client := clientFrom(r)
	var req struct {
		Token       string `json:"token"`
		PackageCode string `json:"packageCode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "body JSON invalid")
		return
	}
	if !s.rateLimit(w, r, "wifi-ip:"+client.SourceIP, s.cfg.WifiRateLimitPerIP, time.Minute) ||
		!s.rateLimit(w, r, "wifi-mac:"+req.Token[:min(8, len(req.Token))], s.cfg.WifiRateLimitPerMAC, time.Minute) {
		return
	}
	sess, pl, err := s.captive.Validate(r.Context(), req.Token)
	if err != nil {
		httpErrorJSON(w, http.StatusUnauthorized, err.Error())
		return
	}
	// Batas pending order per MAC (§4.5).
	if n, err := store.CountPendingByMAC(r.Context(), s.db, pl.MAC); err == nil && n >= s.cfg.WifiMaxPendingPerMAC {
		httpErrorJSON(w, http.StatusTooManyRequests, "terlalu banyak order pending dari MAC ini")
		return
	}
	pkgs, _ := store.ListPackages(r.Context(), s.db, true)
	var pkg *store.Package
	for _, p := range pkgs {
		if p.Code == req.PackageCode && p.AvailableOnCaptive && p.ServiceType == "hotspot" {
			pkg = p
		}
	}
	if pkg == nil {
		httpErrorJSON(w, http.StatusNotFound, "paket captive tidak tersedia")
		return
	}
	order, orderID, err := s.orders.CreateHotspotOrder(r.Context(), pkg, "captive_portal", s.cfg.QrisStaticUniqueCode, 15)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _, _, err = s.payments.CreateTransactionForOrder(r.Context(), order, "Pelanggan WiFi", "")
	if err != nil {
		httpErrorJSON(w, http.StatusBadGateway, err.Error())
		return
	}
	// Session ordered + link order.
	_ = store.UpdateCaptiveSessionStatus(r.Context(), s.db, sess.ID, "ordered", order.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"orderId":       order.PublicToken,
		"payableAmount": order.PayableAmount,
		"statusUrl":     "/api/wifi/status/" + order.PublicToken,
		"_orderID":      orderID,
	})
}

// GET /api/wifi/status/{orderId} — polling captive (Lampiran A.1).
func (s *Server) handleWifiPayStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	order, err := store.GetOrderByToken(ctx, s.db, r.PathValue("orderId"))
	if err != nil || order == nil || order.Source != "captive_portal" {
		httpErrorJSON(w, http.StatusNotFound, "order tidak ditemukan")
		return
	}
	voucherURL := ""
	if order.Status == "paid" {
		voucherURL = "/wifi/voucher/" + order.PublicToken
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        order.Status,
		"payableAmount": order.PayableAmount,
		"expiresAt":     deref(order.ExpiresAt),
		"voucherUrl":    voucherURL,
	})
}

// GET /wifi/voucher/{orderId} — password WiFi ditampilkan sekali (§4.5).
func (s *Server) handleWifiVoucher(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := r.PathValue("orderId")
	order, err := store.GetOrderByToken(ctx, s.db, token)
	if err != nil || order == nil || order.Source != "captive_portal" {
		web.RenderError(s.render, w, http.StatusNotFound, "order tidak ditemukan")
		return
	}
	v, err := store.GetVoucherByOrder(ctx, s.db, order.ID)
	if err != nil || v == nil {
		web.RenderError(s.render, w, http.StatusNotFound, "voucher belum tersedia")
		return
	}
	password, shown := "", v.PasswordShownAt != nil
	if !shown {
		if plain, err := domainDecrypt(v.ID, v.PasswordEnc, s.encKey()); err == nil {
			password = plain
			// password_shown_at diisi sekali; refresh tidak menampilkan lagi.
			_ = s.vouchers.MarkShown(ctx, v.ID, clientFrom(r).SourceIP)
		}
	}
	s.render.Page(w, r, http.StatusOK, "wifi/voucher.html", map[string]any{
		"Title":        "Voucher WiFi " + s.cfg.WifiBrandName,
		"Brand":        s.cfg.WifiBrandName,
		"Username":     v.Username,
		"Password":     password,
		"ShownBefore":  shown,
		"ExpiresHuman": support.TanggalWaktuIndo(v.ExpiresAt),
	})
}

func atoi64(s string) int64 {
	var n int64
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return n
		}
		n = n*10 + int64(s[i]-'0')
	}
	return n
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
