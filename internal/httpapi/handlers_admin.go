// handlers_admin.go — login admin, dashboard, CRUD (customers/packages/routers/
// invoices/vouchers), wifi sessions, analytics + CSV, settings, rekonsiliasi,
// test-gateway (§13). Form POST pakai 1 endpoint per resource dengan field action.
package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/config"
	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// GET/POST /admin/login — login admin (rate limit 5/15 menit per IP+username §16.1).
func (s *Server) handleAdminLoginForm(w http.ResponseWriter, r *http.Request) {
	s.render.Page(w, r, http.StatusOK, "admin/login.html", map[string]any{"Title": "Login Admin", "Error": ""})
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")
	client := clientFrom(r)
	bucket := "admin-login:" + client.SourceIP + ":" + username
	if !s.rateLimit(w, r, bucket, 5, 15*time.Minute) {
		return
	}
	u, err := store.UserByUsername(r.Context(), s.db, username)
	if err != nil || u == nil || !u.IsActive || !support.CheckPassword(u.PasswordHash, password) {
		// Pesan umum yang sama untuk username salah dan password salah (§16).
		_ = store.InsertAudit(r.Context(), s.db, store.AuditEntry{
			ActorType: "admin", Action: domain.ActionAuthLoginFailed,
			Entity: "user", EntityID: username, IPAddress: client.SourceIP,
		})
		s.render.Page(w, r, http.StatusUnauthorized, "admin/login.html",
			map[string]any{"Title": "Login Admin", "Error": "Username atau password salah."})
		return
	}
	// Buat sesi + rotate token setelah login (session fixation dicegah §16).
	id, _, _, err := s.sessions.Create(r.Context(), "admin", u.ID)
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
	_ = store.TouchUserLogin(r.Context(), s.db, u.ID)
	_ = store.InsertAudit(r.Context(), s.db, store.AuditEntry{
		ActorType: "admin", ActorID: u.ID, Action: domain.ActionAuthLogin,
		Entity: "user", EntityID: username, IPAddress: client.SourceIP,
	})
	// Cookie Secure hanya pada request HTTPS (§16.4); cookie CSRF terpisah untuk form.
	session.SetCookie(w, r, token, client.HTTPS)
	session.SetCSRFCookie(w, csrfToken)
	http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
}

// POST /admin/logout — logout admin + CSRF.
func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	if sess != nil {
		_ = s.sessions.Logout(r.Context(), sess.ID)
		_ = store.InsertAudit(r.Context(), s.db, store.AuditEntry{
			ActorType: "admin", ActorID: sess.UserID, Action: domain.ActionAuthLogout,
			IPAddress: clientFrom(r).SourceIP,
		})
	}
	session.ClearCookies(w)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// GET /admin/dashboard — ringkasan §12.8.
func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sum, err := s.analytics.Summarize(ctx)
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal agregasi")
		return
	}
	jobs, _ := store.ListJobState(ctx, s.db)
	readyStatus := "ok"
	_ = readyStatus
	s.render.Page(w, r, http.StatusOK, "admin/dashboard.html", map[string]any{
		"Title":           "Dashboard",
		"Summary":         sum,
		"Jobs":            jobs,
		"QrisPayloadOk":   s.qrisPayloadHealthy(),
		"QrisRequireProd": s.cfg.QrisRequirePayloadProd && s.cfg.AppEnv == "production",
		"CronEnabled":     s.cfg.CronEnabled,
	})
}

func (s *Server) qrisPayloadHealthy() bool {
	if s.cfg.QrisStaticPayload == "" {
		return false
	}
	return validateQRISPayload(s.cfg.QrisStaticPayload) == nil
}

// GET/POST /admin/customers.
func (s *Server) handleCustomersList(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListCustomers(r.Context(), s.db, "", 25, pageOffset(r))
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat pelanggan")
		return
	}
	s.render.Page(w, r, http.StatusOK, "admin/customers.html", map[string]any{
		"Title":     "Pelanggan",
		"Customers": list,
		"Flash":     flashFrom(r),
		"Form":      map[string]string{},
	})
}

func (s *Server) handleCustomersAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	action := r.PostFormValue("action")
	switch action {
	case "create", "update":
		c := &store.Customer{
			CustomerCode: strings.ToUpper(strings.TrimSpace(r.PostFormValue("customer_code"))),
			FullName:     strings.TrimSpace(r.PostFormValue("full_name")),
			Phone:        strings.TrimSpace(r.PostFormValue("phone")),
			Email:        strings.TrimSpace(r.PostFormValue("email")),
			Address:      strings.TrimSpace(r.PostFormValue("address")),
			Status:       "active",
		}
		if !validCode(c.CustomerCode) {
			s.flashRedirect(w, r, "/admin/customers", "err", "customer_code hanya huruf besar, angka, dan tanda hubung")
			return
		}
		if v := r.PostFormValue("pppoe_username"); v != "" {
			c.PPPoEUsername = &v
		}
		if v := r.PostFormValue("package_id"); v != "" {
			id := atoi64(v)
			c.PackageID = &id
		}
		if v := r.PostFormValue("router_id"); v != "" {
			id := atoi64(v)
			c.RouterID = &id
		}
		if v := r.PostFormValue("billing_anchor_day"); v != "" {
			a := atoi64(v)
			if a >= 1 && a <= 31 {
				c.AnchorDay = &a
			}
		}
		if action == "create" {
			id, err := store.CreateCustomer(ctx, s.db, c)
			if err != nil {
				s.flashRedirect(w, r, "/admin/customers", "err", "gagal menyimpan: "+err.Error())
				return
			}
			_ = id
			_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
				Action: domain.ActionCustomerCreate, Entity: "customer", EntityID: c.CustomerCode})
			s.flashRedirect(w, r, "/admin/customers", "ok", "pelanggan dibuat")
			return
		}
		c.ID = atoi64(r.PostFormValue("id"))
		if err := store.UpdateCustomer(ctx, s.db, c); err != nil {
			s.flashRedirect(w, r, "/admin/customers", "err", "gagal menyimpan")
			return
		}
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionCustomerUpdate, Entity: "customer", EntityID: c.CustomerCode})
		s.flashRedirect(w, r, "/admin/customers", "ok", "pelanggan diperbarui")
	case "stop":
		id := atoi64(r.PostFormValue("id"))
		if err := store.StopCustomer(ctx, s.db, id); err != nil {
			s.flashRedirect(w, r, "/admin/customers", "err", "gagal stop")
			return
		}
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionCustomerStop, Entity: "customer", EntityID: strconv.FormatInt(id, 10)})
		s.flashRedirect(w, r, "/admin/customers", "ok", "pelanggan berhenti")
	case "set_portal_password":
		id := atoi64(r.PostFormValue("id"))
		pw := r.PostFormValue("portal_password")
		if len(pw) < 8 {
			s.flashRedirect(w, r, "/admin/customers", "err", "password portal minimal 8 karakter")
			return
		}
		hash, err := support.HashPassword(pw)
		if err != nil {
			s.flashRedirect(w, r, "/admin/customers", "err", "gagal hash password")
			return
		}
		if err := store.SetCustomerPortalPassword(ctx, s.db, id, hash); err != nil {
			s.flashRedirect(w, r, "/admin/customers", "err", "gagal simpan password")
			return
		}
		s.flashRedirect(w, r, "/admin/customers", "ok", "password portal diset")
	default:
		// Action tidak dikenal 400 (§13).
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
	}
}

func validCode(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' {
			continue
		}
		return false
	}
	return true
}

// POST /admin/customers/{id}/qris-unique — buat QRIS unik Modul 4.
func (s *Server) handleCustomerQrisUnique(w http.ResponseWriter, r *http.Request) {
	id := atoi64(r.PathValue("id"))
	c, _ := store.GetCustomer(r.Context(), s.db, id)
	if c == nil {
		httpErrorJSON(w, http.StatusNotFound, "pelanggan tidak ditemukan")
		return
	}
	provider := r.PostFormValue("provider")
	if provider == "qris_static" {
		s.flashRedirect(w, r, "/admin/customers", "err", "QRIS unik tidak didukung provider itu: "+domain.ErrNotSupported.Error())
		return
	}
	_, err := s.accounts.CreateQrisUnique(r.Context(), id, provider, domain.CreateQrisRequest{
		CustomerID: id, Amount: 0, CustomerCode: c.CustomerCode,
	}, s.payments.Providers())
	if err != nil {
		s.flashRedirect(w, r, "/admin/customers", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/customers", "ok", "QRIS unik dibuat untuk "+provider)
}

// POST /admin/customers/{id}/qris-unique/deactivate.
func (s *Server) handleCustomerQrisUniqueDeactivate(w http.ResponseWriter, r *http.Request) {
	id := atoi64(r.PathValue("id"))
	provider := r.PostFormValue("provider")
	if err := s.accounts.Deactivate(r.Context(), id, provider, clientFrom(r).SourceIP); err != nil {
		s.flashRedirect(w, r, "/admin/customers", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/customers", "ok", "QRIS unik dinonaktifkan")
}

// POST /admin/customers/{id}/payment-account — akun persisten Modul 2.
func (s *Server) handleCustomerPaymentAccount(w http.ResponseWriter, r *http.Request) {
	id := atoi64(r.PathValue("id"))
	provider := r.PostFormValue("provider")
	p := s.payments.Provider(provider)
	if p == nil {
		s.flashRedirect(w, r, "/admin/customers", "err", "provider tidak dikenal")
		return
	}
	c, _ := store.GetCustomer(r.Context(), s.db, id)
	if c == nil {
		httpErrorJSON(w, http.StatusNotFound, "pelanggan tidak ditemukan")
		return
	}
	res, err := p.CreatePersistentAccount(r.Context(), domain.CreateAccountRequest{
		CustomerID: id, CustomerCode: c.CustomerCode, FullName: c.FullName,
	})
	if errors.Is(err, domain.ErrNotSupported) {
		s.flashRedirect(w, r, "/admin/customers", "err", provider+" tidak mendukung akun persisten")
		return
	}
	if err != nil {
		s.flashRedirect(w, r, "/admin/customers", "err", err.Error())
		return
	}
	_, _, _ = s.accounts.GetOrCreate(r.Context(), id, provider, res.AccountRef)
	_ = store.InsertAudit(r.Context(), s.db, store.AuditEntry{ActorType: "admin",
		Action: domain.ActionPayAccountCreate, Entity: "customer", EntityID: fmt.Sprintf("%d", id),
		IPAddress: clientFrom(r).SourceIP})
	s.flashRedirect(w, r, "/admin/customers", "ok", "akun persisten dibuat di "+provider)
}

// POST /admin/customers/{id}/qris-fixed-code — assign/regenerate kode tetap Modul 8.
func (s *Server) handleCustomerQrisFixedCode(w http.ResponseWriter, r *http.Request) {
	id := atoi64(r.PathValue("id"))
	c, _ := store.GetCustomer(r.Context(), s.db, id)
	if c == nil || c.PackageID == nil {
		s.flashRedirect(w, r, "/admin/customers", "err", "pelanggan/paket tidak lengkap")
		return
	}
	pkg, _ := store.GetPackage(r.Context(), s.db, *c.PackageID)
	if pkg == nil {
		s.flashRedirect(w, r, "/admin/customers", "err", "paket tidak ditemukan")
		return
	}
	var requested int64
	if v := r.PostFormValue("code"); v != "" {
		requested = atoi64(v)
	}
	code, err := s.qrisFixed.Assign(r.Context(), id, pkg.PriceIDR, requested, r.PostFormValue("action") == "regenerate", clientFrom(r).SourceIP)
	if err != nil {
		s.flashRedirect(w, r, "/admin/customers", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/customers", "ok",
		fmt.Sprintf("kode tetap %d — payable Rp%s", code, qrisFormatRupiah(pkg.PriceIDR+code)))
}

// GET/POST /admin/packages.
func (s *Server) handlePackagesList(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListPackages(r.Context(), s.db, false)
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat paket")
		return
	}
	s.render.Page(w, r, http.StatusOK, "admin/packages.html", map[string]any{
		"Title": "Paket", "Packages": list, "Flash": flashFrom(r),
	})
}

func (s *Server) handlePackagesAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	action := r.PostFormValue("action")
	p := &store.Package{
		Code:        strings.ToUpper(strings.TrimSpace(r.PostFormValue("code"))),
		Name:        strings.TrimSpace(r.PostFormValue("name")),
		ServiceType: r.PostFormValue("service_type"),
		PriceIDR:    atoi64(r.PostFormValue("price_idr")),
		ProfileName: strings.TrimSpace(r.PostFormValue("profile_name")),
		RateLimit:   strings.TrimSpace(r.PostFormValue("rate_limit")),
		SortOrder:   int(atoi64(r.PostFormValue("sort_order"))),
		Description: strings.TrimSpace(r.PostFormValue("description")),
	}
	if r.PostFormValue("available_on_captive") == "1" {
		p.AvailableOnCaptive = true
	}
	var err error
	switch p.ServiceType {
	case "hotspot":
		d := atoi64(r.PostFormValue("duration_days"))
		p.DurationDays = &d
	case "pppoe":
		m := atoi64(r.PostFormValue("billing_period_months"))
		p.BillingPeriodMonths = &m
	default:
		s.flashRedirect(w, r, "/admin/packages", "err", "service_type harus hotspot atau pppoe")
		return
	}
	switch action {
	case "create":
		_, err = store.CreatePackage(ctx, s.db, p)
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionPackageCreate, Entity: "package", EntityID: p.Code})
	case "update":
		p.ID = atoi64(r.PostFormValue("id"))
		err = store.UpdatePackage(ctx, s.db, p)
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionPackageUpdate, Entity: "package", EntityID: p.Code})
	case "deactivate":
		err = store.DeactivatePackage(ctx, s.db, atoi64(r.PostFormValue("id")))
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionPackageDeactivate, Entity: "package", EntityID: r.PostFormValue("id")})
	default:
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
		return
	}
	if err != nil {
		s.flashRedirect(w, r, "/admin/packages", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/packages", "ok", "paket tersimpan")
}

// GET/POST /admin/routers.
func (s *Server) handleRoutersList(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListRouters(r.Context(), s.db)
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat router")
		return
	}
	s.render.Page(w, r, http.StatusOK, "admin/routers.html", map[string]any{
		"Title": "Router", "Routers": list, "Flash": flashFrom(r),
	})
}

func (s *Server) handleRoutersAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	action := r.PostFormValue("action")
	switch action {
	case "create", "update":
		rt := &store.Router{
			Name:        strings.TrimSpace(r.PostFormValue("name")),
			Host:        strings.TrimSpace(r.PostFormValue("host")),
			APIPort:     int(atoi64(r.PostFormValue("api_port"))),
			APIUsername: strings.TrimSpace(r.PostFormValue("api_username")),
			Notes:       strings.TrimSpace(r.PostFormValue("notes")),
			UseTLS:      r.PostFormValue("use_tls") == "1",
			TLSInsecure: r.PostFormValue("tls_insecure") == "1",
			IsDefault:   r.PostFormValue("is_default") == "1",
		}
		if rt.APIPort == 0 {
			rt.APIPort = 8728
		}
		if action == "create" {
			id, err := store.CreateRouter(ctx, s.db, rt)
			if err != nil {
				s.flashRedirect(w, r, "/admin/routers", "err", err.Error())
				return
			}
			if pw := r.PostFormValue("api_password"); pw != "" {
				enc, err := support.EncryptAESGCM(s.encKey(), pw)
				if err != nil {
					s.flashRedirect(w, r, "/admin/routers", "err", err.Error())
					return
				}
				_ = store.UpdateRouterPassword(ctx, s.db, id, enc)
			}
			_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
				Action: domain.ActionRouterCreate, Entity: "router", EntityID: rt.Name})
			s.flashRedirect(w, r, "/admin/routers", "ok", "router dibuat")
			return
		}
		rt.ID = atoi64(r.PostFormValue("id"))
		if err := store.UpdateRouter(ctx, s.db, rt); err != nil {
			s.flashRedirect(w, r, "/admin/routers", "err", err.Error())
			return
		}
		// Password tidak pernah ditampilkan kembali; hanya ditulis ulang saat diisi.
		if pw := r.PostFormValue("api_password"); pw != "" {
			enc, err := support.EncryptAESGCM(s.encKey(), pw)
			if err == nil {
				_ = store.UpdateRouterPassword(ctx, s.db, rt.ID, enc)
			}
		}
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionRouterUpdate, Entity: "router", EntityID: rt.Name})
		s.flashRedirect(w, r, "/admin/routers", "ok", "router diperbarui")
	case "deactivate":
		if err := store.DeactivateRouter(ctx, s.db, atoi64(r.PostFormValue("id"))); err != nil {
			s.flashRedirect(w, r, "/admin/routers", "err", err.Error())
			return
		}
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionRouterDeactivate, Entity: "router", EntityID: r.PostFormValue("id")})
		s.flashRedirect(w, r, "/admin/routers", "ok", "router dinonaktifkan")
	case "test":
		if ok, msg := s.testRouter(ctx, atoi64(r.PostFormValue("id"))); !ok {
			_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
				Action: domain.ActionRouterTest, Entity: "router", EntityID: r.PostFormValue("id"),
				DetailJSON: domain.JsonObj(map[string]any{"ok": false, "error": msg})})
			s.flashRedirect(w, r, "/admin/routers", "err", "test router gagal: "+msg)
			return
		}
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionRouterTest, Entity: "router", EntityID: r.PostFormValue("id"),
			DetailJSON: domain.JsonObj(map[string]any{"ok": true})})
		s.flashRedirect(w, r, "/admin/routers", "ok", "test router lulus")
	default:
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
	}
}

// GET/POST /admin/invoices.
func (s *Server) handleInvoicesList(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	list, err := store.ListInvoices(r.Context(), s.db, 0, status, 25, pageOffset(r))
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat invoice")
		return
	}
	s.render.Page(w, r, http.StatusOK, "admin/invoices.html", map[string]any{
		"Title": "Invoice", "Invoices": list, "Status": status, "Flash": flashFrom(r),
	})
}

func (s *Server) handleInvoicesAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	switch r.PostFormValue("action") {
	case "cancel":
		inv, _ := store.GetInvoice(ctx, s.db, atoi64(r.PostFormValue("id")))
		if inv == nil {
			httpErrorJSON(w, http.StatusNotFound, "invoice tidak ditemukan")
			return
		}
		if err := s.cancelInvoice(ctx, inv); err != nil {
			s.flashRedirect(w, r, "/admin/invoices", "err", err.Error())
			return
		}
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionInvoiceCancel, Entity: "invoice", EntityID: inv.InvoiceNumber})
		s.flashRedirect(w, r, "/admin/invoices", "ok", "invoice dibatalkan")
	case "mark_paid":
		inv, _ := store.GetInvoice(ctx, s.db, atoi64(r.PostFormValue("id")))
		if inv == nil {
			httpErrorJSON(w, http.StatusNotFound, "invoice tidak ditemukan")
			return
		}
		if err := s.invoices.MarkInvoicePaid(ctx, inv, "admin", adminID, domain.JsonObj(map[string]any{"manual": true}), clientFrom(r).SourceIP); err != nil {
			s.flashRedirect(w, r, "/admin/invoices", "err", err.Error())
			return
		}
		s.flashRedirect(w, r, "/admin/invoices", "ok", "invoice dilunasi manual (teraudit)")
	default:
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
	}
}

// GET/POST /admin/vouchers — filter source, buat manual, revoke.
func (s *Server) handleVouchersList(w http.ResponseWriter, r *http.Request) {
	source := r.URL.Query().Get("source")
	list, err := store.ListVouchers(r.Context(), s.db, source, 25, pageOffset(r))
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat voucher")
		return
	}
	s.render.Page(w, r, http.StatusOK, "admin/vouchers.html", map[string]any{
		"Title": "Voucher", "Vouchers": list, "Source": source, "Flash": flashFrom(r),
	})
}

func (s *Server) handleVouchersAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	if r.PostFormValue("action") != "create_manual" {
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
		return
	}
	username, password, err := domain.GenerateHotspotCredentials()
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal generate kredensial")
		return
	}
	days := atoi64(r.PostFormValue("duration_days"))
	if days < 1 {
		days = 1
	}
	profile := strings.TrimSpace(r.PostFormValue("profile_name"))
	// Voucher manual: order paid + voucher dalam 1 transaksi; password terenkripsi.
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		token, err := domain.NewPublicToken()
		if err != nil {
			return err
		}
		expires := support.FormatTS(support.Now().Add(time.Duration(days) * 24 * time.Hour))
		order := &store.Order{
			PublicToken: token, Source: "hotspot",
			BaseAmount: 1, UniqueCode: 0, PayableAmount: 1, Status: "paid",
		}
		oid, err := store.InsertOrderTx(ctx, tx, order)
		if err != nil {
			return err
		}
		if err := store.UpdateOrderStatusTx(ctx, tx, oid, "paid"); err != nil {
			return err
		}
		enc, err := support.EncryptAESGCM(s.encKey(), fmt.Sprintf("%d:%s", oid, password))
		if err != nil {
			return err
		}
		if _, err := store.InsertVoucherTx(ctx, tx, &store.Voucher{
			OrderID: oid, Username: username, PasswordEnc: enc,
			ProfileName: profile, Source: "manual",
			ExpiresAt: expires,
		}); err != nil {
			return err
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", ActorID: adminID, Action: domain.ActionVoucherCreate,
			Entity: "voucher", EntityID: username,
			DetailJSON: domain.JsonObj(map[string]any{"manual": true}),
			IPAddress:  clientFrom(r).SourceIP,
		})
	})
	if err != nil {
		s.flashRedirect(w, r, "/admin/vouchers", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/vouchers", "ok", "voucher manual dibuat")
}

// POST /admin/vouchers/{id}/revoke.
func (s *Server) handleVoucherRevoke(w http.ResponseWriter, r *http.Request) {
	adminID := sessFrom(r).UserID
	if err := s.vouchers.Revoke(r.Context(), atoi64(r.PathValue("id")), adminID, clientFrom(r).SourceIP); err != nil {
		s.flashRedirect(w, r, "/admin/vouchers", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/vouchers", "ok", "voucher direvoke")
}

// GET /admin/wifi/sessions.
func (s *Server) handleWifiSessions(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListCaptiveSessions(r.Context(), s.db, 25, pageOffset(r))
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat session captive")
		return
	}
	s.render.Page(w, r, http.StatusOK, "admin/wifi_sessions.html", map[string]any{
		"Title": "Session Captive", "Sessions": list,
	})
}

// GET /admin/analytics.
func (s *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	sum, err := s.analytics.Summarize(r.Context())
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal agregasi")
		return
	}
	s.render.Page(w, r, http.StatusOK, "admin/analytics.html", map[string]any{
		"Title": "Analitik", "Summary": sum,
		"From": support.Now().AddDate(0, 0, -7).Format("2006-01-02"),
		"To":   support.Today(),
	})
}

// GET /admin/analytics/export.csv — kolom persis §12.8.
func (s *Server) handleAnalyticsCSV(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		httpErrorJSON(w, http.StatusBadRequest, "parameter from dan to wajib")
		return
	}
	data, err := s.analytics.ExportCSV(r.Context(), from, to)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=analytics-"+from+"-"+to+".csv")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// GET/POST /admin/settings — hanya key daftar §11.6; toggle Modul 6/7 tunduk
// production guard; toggle apply burst hanya boleh mematikan (§14.10).
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	settings, err := s.db.ListSettings(ctx)
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat settings")
		return
	}
	diff := s.resolver.EnvSettingDiff(nil)
	s.render.Page(w, r, http.StatusOK, "admin/settings.html", map[string]any{
		"Title":    "Pengaturan",
		"Settings": settings,
		"Diffs":    diff,
		"Remote": map[string]any{
			"ZerotierFlag": s.resolver.ZerotierTestEnabled(),
			"LANURL":       s.cfg.AdminLANURL,
			"WireguardURL": s.cfg.AdminWireguardURL,
			"ZerotierURL":  s.cfg.AdminZerotierURL,
			"TrustedCIDRs": strings.Join(s.cfg.BurstApplyTrustedCIDRs, ", "),
		},
		"Flash": flashFrom(r),
	})
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	saved := 0
	for key, vals := range r.PostForm {
		if !strings.HasPrefix(key, "setting_") {
			continue
		}
		rawKey := strings.TrimPrefix(key, "setting_")
		if !config.IsResmiSettingsKey(rawKey) {
			// Key tidak dikenal ditolak (§14.10).
			s.flashRedirect(w, r, "/admin/settings", "err", "settings key tidak dikenal: "+rawKey)
			return
		}
		value := vals[0]
		// Toggle apply burst dari settings hanya boleh mematikan (§10, §14.10).
		if rawKey == config.SettingsKeyBurstApply && value == "true" && !s.cfg.FeatureBurstApply {
			_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
				Action: domain.ActionSettingsUpdate, Entity: "settings", EntityID: rawKey,
				DetailJSON: domain.JsonObj(map[string]any{"rejected": "menyalakan apply wajib lewat env"})})
			s.flashRedirect(w, r, "/admin/settings", "err", "menyalakan apply burst wajib lewat env FEATURE_BURST_APPLY dan restart")
			return
		}
		// Toggle Modul 6/7 di production tanpa izin env ditolak dan dicatat audit (§14.10).
		if (rawKey == "features.webhook_simulator" && value == "true" && s.cfg.AppEnv == "production" && !s.cfg.WebhookSimulatorAllowProd) ||
			(rawKey == "features.api_tester" && value == "true" && s.cfg.AppEnv == "production" && !s.cfg.APITesterAllowProd) {
			_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
				Action: domain.ActionSettingsUpdate, Entity: "settings", EntityID: rawKey,
				DetailJSON: domain.JsonObj(map[string]any{"rejected": "production guard"})})
			s.flashRedirect(w, r, "/admin/settings", "err", "menyalakan fitur itu di production wajib izin env")
			return
		}
		if err := s.db.SetSetting(ctx, rawKey, value, adminID); err != nil {
			s.flashRedirect(w, r, "/admin/settings", "err", err.Error())
			return
		}
		_ = store.InsertAudit(ctx, s.db, store.AuditEntry{ActorType: "admin", ActorID: adminID,
			Action: domain.ActionSettingsUpdate, Entity: "settings", EntityID: rawKey,
			DetailJSON: domain.JsonObj(map[string]any{"value": value})})
		saved++
	}
	s.flashRedirect(w, r, "/admin/settings", "ok", fmt.Sprintf("%d settings tersimpan", saved))
}

// POST /admin/test-gateway — request baca aman per provider; qris_static = parse payload.
func (s *Server) handleTestGateway(w http.ResponseWriter, r *http.Request) {
	provider := r.PostFormValue("provider")
	ok := false
	msg := ""
	switch provider {
	case "qris_static":
		if s.qrisPayloadHealthy() {
			ok, msg = true, "payload QRIS valid: CRC benar, tag 53=360, NMID terisi"
		} else {
			msg = "payload QRIS kosong atau invalid"
		}
	case "tripay", "midtrans", "xendit", "duitku":
		if s.cfg.GatewayConfigured(provider) {
			ok, msg = true, "kredensial terkonfigurasi (uji transaksi sandbox disarankan)"
		} else {
			msg = "kredensial provider belum lengkap"
		}
	default:
		httpErrorJSON(w, http.StatusBadRequest, "provider tidak dikenal")
		return
	}
	// Secret tidak ditampilkan; hanya sukses/gagal + pesan umum (§14.10).
	if isAPIPath(r.URL.Path) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "message": msg})
		return
	}
	status, label := "ok", "Test gateway lulus"
	if !ok {
		status, label = "err", msg
	}
	s.flashRedirect(w, r, "/admin/settings", status, label)
}

// GET /admin/reconciliation — papan rekonsiliasi umum + batch.
func (s *Server) handleReconciliation(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	txns, _ := store.ListTxnProblem(ctx, s.db, 25)
	events, _ := store.ListWebhookProblem(ctx, s.db, 25)
	s.render.Page(w, r, http.StatusOK, "admin/reconciliation.html", map[string]any{
		"Title": "Rekonsiliasi", "Txns": txns, "Events": events, "Flash": flashFrom(r),
	})
}

// POST /admin/reconciliation/confirm.
func (s *Server) handleReconciliationConfirm(w http.ResponseWriter, r *http.Request) {
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "form tidak valid")
		return
	}
	txnID := atoi64(r.PostFormValue("txn_id"))
	if err := s.recon.ConfirmManual(r.Context(), txnID, adminID, clientFrom(r).SourceIP); err != nil {
		s.flashRedirect(w, r, "/admin/reconciliation", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/reconciliation", "ok", "konfirmasi manual diterapkan")
}

// POST /admin/reconciliation/batch — pratinjau lalu terapkan (§14.10).
func (s *Server) handleReconciliationBatch(w http.ResponseWriter, r *http.Request) {
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "form tidak valid")
		return
	}
	text := r.PostFormValue("batch_text")
	if r.PostFormValue("stage") == "preview" {
		rows, err := s.recon.BatchPreview(r.Context(), text)
		if err != nil {
			s.flashRedirect(w, r, "/admin/reconciliation", "err", err.Error())
			return
		}
		s.render.Page(w, r, http.StatusOK, "admin/reconciliation.html", map[string]any{
			"Title": "Rekonsiliasi", "BatchRows": rows, "BatchText": text,
			"Txns": []*store.PaymentTxn{}, "Events": []*store.WebhookEvent{},
		})
		return
	}
	applied, err := s.recon.BatchApply(r.Context(), text, adminID, clientFrom(r).SourceIP)
	if err != nil {
		s.flashRedirect(w, r, "/admin/reconciliation", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/reconciliation", "ok", fmt.Sprintf("%d baris batch diterapkan", applied))
}

// ==== helper kecil ====

func pageOffset(r *http.Request) int {
	p := atoi64(r.URL.Query().Get("page"))
	if p < 1 {
		p = 1
	}
	return int(p-1) * 25
}

func flashFrom(r *http.Request) map[string]string {
	q := r.URL.Query()
	if q.Get("msg") == "" {
		return nil
	}
	return map[string]string{"kind": q.Get("kind"), "msg": q.Get("msg")}
}

func (s *Server) flashRedirect(w http.ResponseWriter, r *http.Request, path, kind, msg string) {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	http.Redirect(w, r, path+sep+"kind="+kind+"&msg="+urlQueryEscape(msg), http.StatusSeeOther)
}

// cancelInvoice membatalkan invoice unpaid (audit invoice.cancel).
func (s *Server) cancelInvoice(ctx context.Context, inv *store.Invoice) error {
	_, err := s.db.Write.ExecContext(ctx,
		"UPDATE invoices SET status='cancelled', updated_at=? WHERE id=? AND status='unpaid'",
		support.FormatTS(support.Now()), inv.ID)
	return err
}
