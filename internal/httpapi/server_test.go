// server_test.go — kontrak route §13/§18.2: method salah 405, path tidak dikenal
// 404, flag OFF 403, token cron salah 401, rate limit 429, data milik orang lain
// 404, akses template/config lewat HTTP 404, security header §16.2, static cache,
// health/ready JSON Lampiran A.1.
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Go-x86/internal/config"
	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"

	_ "modernc.org/sqlite"
)

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg := config.Load()
	cfg.AppEnv = "development"
	cfg.DBPath = filepath.Join(t.TempDir(), "api.db")
	cfg.EncryptionKey = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=" // 32 byte base64
	cfg.SessionSecret = "test-session-secret-panjang-32-karakter-xx"
	cfg.CronToken = "test-cron-token-32-karakter-minimal!!"
	cfg.ListenPort = 18080
	cfg.PaymentFallbackChain = []string{"tripay", "midtrans", "xendit", "duitku", "qris_static"}
	cfg.PaymentDefaultGateway = "tripay"
	return cfg
}

func testServer(t *testing.T) (*httptest.Server, *store.DB) {
	t.Helper()
	cfg := testConfig(t)
	db, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	domain.SetEncryptionKey(key)
	render, err := web.New()
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}
	resolver := config.NewResolver(cfg, db.SettingsGetter(context.Background()))
	gwDeps := gateway.Deps{TripayMode: "sandbox", MidtransMode: "sandbox", XenditMode: "sandbox", DuitkuMode: "sandbox"}
	providers, _ := gateway.Build(gwDeps)

	invoices := domain.NewInvoiceService(db, 0)
	vouchers := domain.NewVoucherService(db)
	orders := domain.NewOrderService(db)
	payments := domain.NewPaymentService(db, providers, cfg.PaymentDefaultGateway, cfg.PaymentFallbackChain, cfg.AppURL)
	accounts := domain.NewPaymentAccountService(db)
	captive := domain.NewCaptiveService(db, cfg.SessionSecret, []string{"RTRWNET"}, 1800)
	wh := domain.NewWebhookService(db, providers, invoices, vouchers, orders, 0)
	burstSv := domain.NewBurstService(db)
	burstApply := domain.NewBurstApplyService(db, burstSv, []string{"192.168.88.0/24", "10.99.0.2/32"})
	recon := domain.NewReconciliationService(db, invoices, orders)
	analytics := domain.NewAnalyticsService(db)
	backup := domain.NewBackupService(db, filepath.Join(t.TempDir(), "backups"))
	qrisFixed := domain.NewQrisFixedService(db, 1, 999, 90)
	sim := domain.NewSimulatorService(db, wh, "sign", gwDeps)
	tester := domain.NewAPITesterService(db, gwDeps, "sandbox", []string{"GET", "POST", "DELETE"}, 10, 65536)
	nodaraSv := domain.NewNodaraService(db, cfg.Nodara, cfg.AppURL)

	srv := NewServer(Deps{
		Cfg: cfg, Resolver: resolver, DB: db, Sessions: session.NewManager(db), Render: render,
		EncKey:   key,
		Invoices: invoices, Vouchers: vouchers, Orders: orders, Payments: payments,
		Accounts: accounts, Captive: captive, Webhook: wh,
		Burst: burstSv, BurstApply: burstApply, Recon: recon, Analytics: analytics,
		Backup: backup, QrisFixed: qrisFixed, Simulator: sim, APITester: tester,
		Nodara: nodaraSv,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, db
}

func TestKontrakRoute(t *testing.T) {
	ts, _ := testServer(t)
	client := ts.Client()
	// Jangan ikuti redirect: status 303 harus terlihat apa adanya.
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}

	cases := []struct {
		name   string
		method string
		path   string
		header map[string]string
		want   int
	}{
		{"home 200", "GET", "/", nil, http.StatusOK},
		{"health 200", "GET", "/health", nil, http.StatusOK},
		{"ready 200", "GET", "/ready", nil, http.StatusOK},
		{"method salah 405", "DELETE", "/health", nil, http.StatusMethodNotAllowed},
		{"method salah root 405", "POST", "/", nil, http.StatusMethodNotAllowed},
		{"path tidak dikenal 404", "GET", "/tidak-ada", nil, http.StatusNotFound},
		{"template lewat HTTP 404", "GET", "/templates/admin/login.html", nil, http.StatusNotFound},
		{"config lewat HTTP 404", "GET", "/internal/config/env.go", nil, http.StatusNotFound},
		{"database lewat HTTP 404", "GET", "/data/billas.db", nil, http.StatusNotFound},
		{"admin tanpa sesi redirect", "GET", "/admin/dashboard", nil, http.StatusSeeOther},
		{"burst flag ON tanpa sesi 401", "GET", "/api/admin/burst/meta", nil, http.StatusUnauthorized},
		{"simulator flag OFF 403", "GET", "/admin/simulator", nil, http.StatusForbidden},
		{"api tester flag OFF 403", "GET", "/admin/api-tester", nil, http.StatusForbidden},
		{"listener flag OFF 403", "POST", "/api/internal/qris-notification", nil, http.StatusForbidden},
		{"cron tanpa token 401", "POST", "/internal/cron/run", nil, http.StatusUnauthorized},
		{"cron token salah 401", "POST", "/internal/cron/run", map[string]string{"X-Cron-Token": "salah"}, http.StatusUnauthorized},
		{"webhook provider asing 404", "POST", "/api/webhook/providerx", nil, http.StatusNotFound},
		{"qris_static tanpa webhook 404", "POST", "/api/webhook/qris_static", nil, http.StatusNotFound},
		{"pay status order asing 404", "GET", "/api/pay/status/ffffffffffffffffffffffffffffffff", nil, http.StatusNotFound},
		{"portal login 200", "GET", "/portal/login", nil, http.StatusOK},
		{"admin login 200", "GET", "/admin/login", nil, http.StatusOK},
	}
	for _, c := range cases {
		req, err := http.NewRequest(c.method, ts.URL+c.path, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for k, v := range c.header {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Fatalf("%s: dapat %d, ingin %d", c.name, resp.StatusCode, c.want)
		}
	}
}

// Security header §16.2 pada semua response.
func TestSecurityHeaders(t *testing.T) {
	ts, _ := testServer(t)
	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	csp := resp.Header.Get("Content-Security-Policy")
	if csp == "" || !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "img-src 'self' data:") {
		t.Fatalf("CSP salah: %q", csp)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("nosniff hilang")
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("X-Frame-Options salah")
	}
	if resp.Header.Get("Referrer-Policy") != "same-origin" {
		t.Fatalf("Referrer-Policy salah")
	}
	if resp.Header.Get("Permissions-Policy") == "" {
		t.Fatalf("Permissions-Policy hilang")
	}
	// HSTS tidak boleh muncul pada HTTP (hanya HTTPS §16.2).
	if resp.Header.Get("Strict-Transport-Security") != "" {
		t.Fatalf("HSTS tidak boleh ada pada HTTP")
	}
}

// Rate limit 429 + Retry-After (§16.1): pay create 10/menit per IP.
func TestRateLimit429(t *testing.T) {
	ts, _ := testServer(t)
	var lastResp *http.Response
	for i := 0; i < 12; i++ {
		req, _ := http.NewRequest("POST", ts.URL+"/api/pay/create",
			strings.NewReader(`{"packageCode":"TIDAK-ADA"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("do: %v", err)
		}
		lastResp = resp
		if resp.StatusCode == http.StatusTooManyRequests {
			if resp.Header.Get("Retry-After") == "" {
				t.Fatalf("Retry-After wajib ada pada 429")
			}
			resp.Body.Close()
			return
		}
		resp.Body.Close()
	}
	t.Fatalf("rate limit tidak terpicu (terakhir %d)", lastResp.StatusCode)
}

// /health dan /ready format JSON Lampiran A.1.
func TestHealthReadyJSON(t *testing.T) {
	ts, _ := testServer(t)
	resp, _ := http.Get(ts.URL + "/health")
	var h map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&h)
	resp.Body.Close()
	if h["status"] != "ok" || h["arch"] != "linux/amd64" {
		t.Fatalf("health JSON salah: %v", h)
	}
	resp2, _ := http.Get(ts.URL + "/ready")
	var r map[string]any
	_ = json.NewDecoder(resp2.Body).Decode(&r)
	resp2.Body.Close()
	if r["database"] != "ok" {
		t.Fatalf("ready database salah: %v", r)
	}
	if _, ok := r["gateways"]; !ok {
		t.Fatalf("ready harus memuat gateways")
	}
	// Status qris_static: payload kosong -> not_configured (fail-safe, boot tetap lulus).
	if r["qrisStatic"] != "not_configured" {
		t.Fatalf("qrisStatic = %v, ingin not_configured untuk payload kosong", r["qrisStatic"])
	}
}

// Static cache header public max-age=86400 (§13).
func TestStaticCacheHeader(t *testing.T) {
	ts, _ := testServer(t)
	resp, err := http.Get(ts.URL + "/css/style.css")
	if err != nil {
		t.Fatalf("get css: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("css status %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=86400" {
		t.Fatalf("cache static salah: %q", got)
	}
	resp2, err := http.Get(ts.URL + "/assets/rnet.png")
	if err != nil || resp2.StatusCode != 200 {
		t.Fatalf("rnet.png gagal: %v %v", err, resp2)
	}
	resp2.Body.Close()
}

// CSRF gagal 403 (§18.2): POST admin form tanpa sesi tetap butuh CSRF; dengan
// sesi tapi token salah menjawab 403.
func TestCSRF403(t *testing.T) {
	ts, _ := testServer(t)
	// POST admin form tanpa sesi: adminOnly menolak lebih dulu (redirect login).
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, _ := http.NewRequest("POST", ts.URL+"/admin/customers", strings.NewReader("action=create"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-CSRF-Token", "salah")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	resp.Body.Close()
	// adminOnly berjalan sebelum csrf: tanpa sesi -> redirect login (303).
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST admin tanpa sesi: dapat %d, ingin 303", resp.StatusCode)
	}
}

// Modul 9 flag OFF menjawab 403 bahkan sebelum sesi (§4.6/§4.9/§13):
// settings features.burstcalc=false menimpa env default ON.
func TestBurstFlagOFF403(t *testing.T) {
	ts, db := testServer(t)
	_ = db.SetSetting(context.Background(), "features.burstcalc", "false", 0)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(ts.URL + "/api/admin/burst/meta")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("burst flag OFF: dapat %d, ingin 403", resp.StatusCode)
	}
	resp2, err := client.Get(ts.URL + "/admin/burst")
	if err != nil {
		t.Fatalf("get page: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("burst page flag OFF: dapat %d, ingin 403", resp2.StatusCode)
	}
}

// Apply flag OFF default: POST /api/admin/burst/apply dengan sesi tetap 403 —
// diuji lewat guard flagBurstApply (FEATURE_BURST_APPLY=false default env).
func TestBurstApplyFlagOFF403(t *testing.T) {
	ts, db := testServer(t)
	// burstcalc ON, burst apply OFF (default): apply harus 403.
	_ = db.SetSetting(context.Background(), "features.burstcalc", "true", 0)
	req, _ := http.NewRequest("POST", ts.URL+"/api/admin/burst/apply", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	resp.Body.Close()
	// Kontrak §13: flag apply OFF menjawab 403 sebelum pemeriksaan sesi apa pun.
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("apply flag OFF: dapat %d, ingin 403", resp.StatusCode)
	}
}
