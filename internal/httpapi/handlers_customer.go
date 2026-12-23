// handlers_customer.go — portal pelanggan §13: login, check, invoice, pay,
// payment-status, account, qris-unique, claim-paid + helper portal/poster.
package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/qris"
	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// ==== helper portal & poster ====

func decodeMerchantFrom(p string) (string, error) { return qris.DecodeMerchant(p) }

func maskNMIDStr(n string) string { return qris.MaskNMID(n) }

func qrisFormatRupiah(n int64) string { return qris.FormatRupiah(n) }

// csrfFieldFrom ambil token CSRF mentah dari cookie billas_csrf (database menyimpan hash).
func csrfFieldFrom(r *http.Request) string {
	c, err := r.Cookie(session.CSRFCookieName)
	if err != nil || c.Value == "" {
		return ""
	}
	return c.Value
}

func csrfField(r *http.Request) string { return csrfFieldFrom(r) }

func urlQueryEscape(s string) string { return url.QueryEscape(s) }

var errNoPortalSession = errors.New("tanpa sesi pelanggan")

type qrisPoster struct {
	Brand        string
	LogoPath     string
	Merchant     string
	NMIDMasked   string
	ShowNMID     bool
	BaseAmount   int64
	ShowBase     bool
	UniqueCode   int64
	ShowUnique   bool
	Payable      int64
	QRDataURI    string
	PayableHuman string
}

// posterData siapkan data poster §12.7 — tidak membawa payload penuh ke template.
func (s *Server) posterData(ctx context.Context, payload string, base, unique int64) *qrisPoster {
	if !s.resolver.QrisPosterEnabled() || s.cfg.QrisStaticPayload == "" {
		return nil
	}
	merchant, _ := decodeMerchantFrom(payload)
	nmid, _ := decodeNMID(payload)
	qrURI, _ := s.qrDataURI(payload)
	return &qrisPoster{
		Brand:        s.cfg.QrisPosterBrand,
		LogoPath:     s.cfg.QrisPosterLogo,
		Merchant:     merchant,
		NMIDMasked:   maskNMIDStr(nmid),
		ShowNMID:     s.cfg.QrisPosterShowNMID,
		BaseAmount:   base,
		ShowBase:     s.cfg.QrisPosterShowBase && unique > 0,
		UniqueCode:   unique,
		ShowUnique:   s.cfg.QrisPosterShowUnique && unique > 0,
		QRDataURI:    qrURI,
		PayableHuman: "",
	}
}

// posterForInvoice siapkan poster invoice.
func (s *Server) posterForInvoice(ctx context.Context, inv *store.Invoice) *qrisPoster {
	if s.cfg.QrisStaticPayload == "" || inv.QRString == nil || *inv.QRString == "" {
		return nil
	}
	return s.posterData(ctx, *inv.QRString, inv.BaseAmount, inv.UniqueCode)
}

// posterForOrder siapkan poster QR transaksi terbaru milik order (halaman
// pembayaran wifi §15.2); nil bila transaksi tanpa QR atau poster dimatikan.
func (s *Server) posterForOrder(ctx context.Context, ord *store.Order) *qrisPoster {
	if !s.resolver.QrisPosterEnabled() {
		return nil
	}
	txn, err := store.TxnByOrder(ctx, s.db, ord.ID)
	if err != nil || txn == nil || txn.QRString == "" {
		return nil
	}
	p := s.posterData(ctx, txn.QRString, ord.BaseAmount, ord.UniqueCode)
	if p != nil {
		p.Payable = ord.PayableAmount
		p.PayableHuman = qrisFormatRupiah(ord.PayableAmount)
	}
	return p
}

func (s *Server) qrForPayload(payload string) string {
	if payload == "" {
		return ""
	}
	uri, _ := s.qrDataURI(payload)
	return uri
}

// ==== handlers ====

// GET/POST /portal/login — login pelanggan: customer_code atau pppoe_username.
func (s *Server) handlePortalLoginForm(w http.ResponseWriter, r *http.Request) {
	s.render.Page(w, r, http.StatusOK, "customer/login.html", map[string]any{"Title": "Login Pelanggan", "Error": ""})
}

func (s *Server) handlePortalLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	ident := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")
	client := clientFrom(r)
	bucket := "portal-login:" + client.SourceIP + ":" + ident
	if !s.rateLimit(w, r, bucket, 5, 15*time.Minute) {
		return
	}
	c, err := store.CustomerByCode(r.Context(), s.db, strings.ToUpper(ident))
	if err != nil || c == nil {
		c, err = store.CustomerByPPPoE(r.Context(), s.db, ident)
	}
	if err != nil || c == nil || c.PortalPassHash == nil || !support.CheckPassword(*c.PortalPassHash, password) {
		_ = store.InsertAudit(r.Context(), s.db, store.AuditEntry{
			ActorType: "customer", Action: domain.ActionAuthLoginFailed,
			Entity: "customer", EntityID: ident, IPAddress: client.SourceIP,
		})
		// Pesan umum yang sama untuk username dan password salah (§16).
		s.render.Page(w, r, http.StatusUnauthorized, "customer/login.html",
			map[string]any{"Title": "Login Pelanggan", "Error": "Username atau password salah."})
		return
	}
	id, _, _, err := s.sessions.Create(r.Context(), "customer", c.ID)
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal membuat sesi")
		return
	}
	token, csrfToken, err := s.sessions.Rotate(r.Context(), id)
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal rotate sesi")
		return
	}
	_ = store.ClearRateLimitBucket(r.Context(), s.db, bucket)
	_ = store.InsertAudit(r.Context(), s.db, store.AuditEntry{
		ActorType: "customer", Action: domain.ActionAuthLogin,
		Entity: "customer", EntityID: c.CustomerCode, IPAddress: client.SourceIP,
	})
	session.SetCookie(w, r, token, client.HTTPS)
	session.SetCSRFCookie(w, csrfToken)
	http.Redirect(w, r, "/portal/check", http.StatusSeeOther)
}

// POST /portal/logout.
func (s *Server) handlePortalLogout(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	if sess != nil {
		_ = s.sessions.Logout(r.Context(), sess.ID)
		_ = store.InsertAudit(r.Context(), s.db, store.AuditEntry{
			ActorType: "customer", Action: domain.ActionAuthLogout,
			Entity: "customer", EntityID: strconv.FormatInt(sess.UserID, 10),
			IPAddress: clientFrom(r).SourceIP,
		})
	}
	session.ClearCookies(w)
	http.Redirect(w, r, "/portal/login", http.StatusSeeOther)
}

// GET /portal/check — tagihan + saldo + garansi.
func (s *Server) handlePortalCheck(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess := sessFrom(r)
	c, err := store.GetCustomer(ctx, s.db, sess.UserID)
	if err != nil || c == nil {
		web.RenderError(s.render, w, http.StatusNotFound, "pelanggan tidak ditemukan")
		return
	}
	invoices, _ := store.ListInvoices(ctx, s.db, c.ID, "", 10, 0)
	today := support.Today()
	overdue := 0
	for _, inv := range invoices {
		if inv.Status == "unpaid" && inv.DueAt != nil && *inv.DueAt < today {
			overdue++
		}
	}
	guaranteed := c.ServiceGuaranteedUntil != nil && *c.ServiceGuaranteedUntil >= today
	s.render.Page(w, r, http.StatusOK, "customer/check.html", map[string]any{
		"Title":          "Cek Tagihan",
		"Customer":       c,
		"Invoices":       invoices,
		"Overdue":        overdue,
		"Guaranteed":     guaranteed,
		"GuaranteeHuman": support.TanggalIndo(deref(c.ServiceGuaranteedUntil)),
		"PaidUntilHuman": support.TanggalIndo(deref(c.PaidUntil)),
		"BalanceHuman":   qrisFormatRupiah(c.BalanceIDR),
	})
}

// GET /portal/invoice/{id} — detail invoice milik sendiri; milik orang lain 404 (§13).
func (s *Server) handlePortalInvoice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess := sessFrom(r)
	inv, err := store.GetInvoice(ctx, s.db, atoi64(r.PathValue("id")))
	if err != nil || inv == nil || inv.CustomerID != sess.UserID {
		web.RenderError(s.render, w, http.StatusNotFound, "invoice tidak ditemukan")
		return
	}
	s.render.Page(w, r, http.StatusOK, "customer/invoice.html", map[string]any{
		"Title":        "Invoice " + inv.InvoiceNumber,
		"Invoice":      inv,
		"PeriodHuman":  support.TanggalIndo(inv.PeriodStart) + " sampai " + support.TanggalIndo(inv.PeriodEnd),
		"PayableHuman": qrisFormatRupiah(inv.PayableAmount),
		"CSRF":         csrfField(r),
	})
}

// POST /portal/pay/{id} — pilih metode bayar; invoice milik sendiri.
func (s *Server) handlePortalPay(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess := sessFrom(r)
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	inv, err := store.GetInvoice(ctx, s.db, atoi64(r.PathValue("id")))
	if err != nil || inv == nil || inv.CustomerID != sess.UserID {
		web.RenderError(s.render, w, http.StatusNotFound, "invoice tidak ditemukan")
		return
	}
	if inv.Status != "unpaid" {
		s.flashRedirect(w, r, "/portal/invoice/"+strconv.FormatInt(inv.ID, 10), "err", "invoice sudah tidak unpaid")
		return
	}
	c, _ := store.GetCustomer(ctx, s.db, sess.UserID)
	provider := r.PostFormValue("provider")
	qr := ""
	// QR nominal terkunci payable invoice (payload merchant asli Modul 8).
	if s.cfg.QrisStaticPayload != "" {
		if out, err := qrisWithAmount(s.cfg.QrisStaticPayload, inv.PayableAmount); err == nil {
			qr = out
		}
	}
	_, _, result, err := s.payments.CreateTransactionForInvoice(ctx, inv, inv.PayableAmount, qr,
		c.FullName, provider)
	if err != nil {
		// Pilihan gateway eksplisit tidak fallback diam-diam (§10).
		s.flashRedirect(w, r, "/portal/invoice/"+strconv.FormatInt(inv.ID, 10), "err", err.Error())
		return
	}
	_ = result
	http.Redirect(w, r, "/portal/payment-status/"+strconv.FormatInt(inv.ID, 10), http.StatusSeeOther)
}

// GET /portal/payment-status/{id} — status + poster QR tetap + tombol sudah bayar.
func (s *Server) handlePortalPaymentStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess := sessFrom(r)
	inv, err := store.GetInvoice(ctx, s.db, atoi64(r.PathValue("id")))
	if err != nil || inv == nil || inv.CustomerID != sess.UserID {
		web.RenderError(s.render, w, http.StatusNotFound, "invoice tidak ditemukan")
		return
	}
	poster := s.posterForInvoice(ctx, inv)
	if poster != nil {
		poster.PayableHuman = qrisFormatRupiah(inv.PayableAmount)
		poster.Payable = inv.PayableAmount
	}
	s.render.Page(w, r, http.StatusOK, "customer/payment_status.html", map[string]any{
		"Title":        "Status Pembayaran",
		"Invoice":      inv,
		"Poster":       poster,
		"PayableHuman": qrisFormatRupiah(inv.PayableAmount),
		"ClaimEnabled": s.resolver.ClaimEnabled(),
		"CSRF":         csrfField(r),
	})
}

// GET /portal/account — akun persisten dan saldo (Modul 2).
func (s *Server) handlePortalAccount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess := sessFrom(r)
	accounts, err := store.ListAccountsByCustomer(ctx, s.db, sess.UserID)
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat akun")
		return
	}
	c, _ := store.GetCustomer(ctx, s.db, sess.UserID)
	balance := int64(0)
	if c != nil {
		balance = c.BalanceIDR
	}
	s.render.Page(w, r, http.StatusOK, "customer/account.html", map[string]any{
		"Title":        "Akun Pembayaran",
		"Accounts":     accounts,
		"BalanceHuman": qrisFormatRupiah(balance),
	})
}

// GET /portal/qris-unique — QRIS unik dan QR tetap + poster + tempo (Modul 4).
func (s *Server) handlePortalQrisUnique(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess := sessFrom(r)
	accounts, _ := store.ListAccountsByCustomer(ctx, s.db, sess.UserID)
	c, _ := store.GetCustomer(ctx, s.db, sess.UserID)
	var qrTetap string
	if code, err := store.GetQrisCodeByCustomer(ctx, s.db, sess.UserID); err == nil && code != nil && s.cfg.QrisStaticPayload != "" {
		qrTetap, _ = qrisWithAmount(s.cfg.QrisStaticPayload, code.PayableAmount)
	}
	var poster *qrisPoster
	if qrTetap != "" {
		poster = s.posterData(ctx, qrTetap, 0, 0)
		if poster != nil {
			poster.PayableHuman = ""
		}
	}
	s.render.Page(w, r, http.StatusOK, "customer/qris_unique.html", map[string]any{
		"Title":          "QRIS Unik",
		"Accounts":       accounts,
		"QRTetap":        qrTetap,
		"QRDataURI":      s.qrForPayload(qrTetap),
		"Poster":         poster,
		"PaidUntilHuman": support.TanggalIndo(deref(c.PaidUntil)),
		"GuaranteeHuman": support.TanggalIndo(deref(c.ServiceGuaranteedUntil)),
	})
}

// POST /portal/invoice/{id}/claim-paid — claim menunggu verifikasi; tempo belum
// berubah (§4.8); rate limit 5 per jam per pelanggan (§16.1).
func (s *Server) handlePortalClaimPaid(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess := sessFrom(r)
	if !s.resolver.ClaimEnabled() {
		httpErrorJSON(w, http.StatusForbidden, "claim OFF")
		return
	}
	if !s.rateLimit(w, r, "claim:"+strconv.FormatInt(sess.UserID, 10), 5, time.Hour) {
		return
	}
	inv, err := store.GetInvoice(ctx, s.db, atoi64(r.PathValue("id")))
	if err != nil || inv == nil || inv.CustomerID != sess.UserID {
		// Invoice pelanggan lain 404 (§13).
		httpErrorJSON(w, http.StatusNotFound, "invoice tidak ditemukan")
		return
	}
	amount := inv.PayableAmount
	if v := r.PostFormValue("amount"); v != "" {
		amount = atoi64(v)
	}
	if _, err := s.recon.CreateClaim(ctx, sess.UserID, inv.ID, amount, clientFrom(r).SourceIP); err != nil {
		s.flashRedirect(w, r, "/portal/payment-status/"+strconv.FormatInt(inv.ID, 10), "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/portal/payment-status/"+strconv.FormatInt(inv.ID, 10), "ok",
		"claim dikirim: menunggu konfirmasi admin. Tempo belum berubah.")
}
