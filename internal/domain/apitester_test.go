// apitester_test.go — Modul 7 tertest (§4.7, §14.8, fase 13): SSRF-safe dari
// konstruksi (host dari config + whitelist path, URL absolut ditolak, redirect
// ditolak), qris_static ditolak jelas, secret di-mask sebelum disimpan ke
// api_tester_runs — termasuk pada jalur error.
package domain

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

func apiTesterFixture(t *testing.T) (*store.DB, *APITesterService, gateway.Deps, int64) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "tester.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	// Admin sungguhan: api_tester_runs.admin_user_id ber-FK ke users(id).
	adminID, err := store.CreateUser(ctx, db, &store.User{
		Username: "admin-tester", DisplayName: "Admin Tester", PasswordHash: "uji",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	deps := gateway.Deps{
		TripayAPIKey: "test-api-key", TripayPrivateKey: "test-private-key",
		MidtransServerKey: "test-server-key",
	}
	svc := NewAPITesterService(db, deps, "sandbox", []string{"GET", "POST", "DELETE"}, 5, 65536)
	return db, svc, deps, adminID
}

// Alur normal: URL dibangun dari base config (host bukan dari input), header
// kredensial terpasang, dan respons provider tersimpan ter-mask.
func TestAPITesterHappyPathHostDariConfig(t *testing.T) {
	ctx := context.Background()
	db, svc, _, adminID := apiTesterFixture(t)

	var gotPath, gotAuth string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"server_key":"ABC-RAHASIA","status":"ENABLE"}],"count":1}`))
	}))
	defer fake.Close()
	svc.baseURLs["tripay"] = fake.URL // sandbox lokal untuk uji; base tetap dari config

	status, respMasked, err := svc.Send(ctx, adminID, SendRequest{
		Provider: "tripay", Method: "POST", Path: "/api/merchant/list",
		Body: `{"server_key":"RAHASIA-KU","api_key":"XYZ-RAHASIA"}`,
	}, "10.0.0.9")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if status != "200" {
		t.Fatalf("status = %s, ingin 200", status)
	}
	if gotPath != "/api/merchant/list" {
		t.Fatalf("path yang sampai = %s", gotPath)
	}
	if gotAuth != "Bearer test-api-key" {
		t.Fatalf("Authorization = %s, ingin kredensial dari config", gotAuth)
	}
	if strings.Contains(respMasked, "ABC-RAHASIA") || !strings.Contains(respMasked, "masked") {
		t.Fatalf("respons tidak ter-mask: %s", respMasked)
	}

	// Run tersimpan ter-mask: body dan respons tanpa secret.
	var reqMasked, respStored string
	var code *int
	err = db.Read.QueryRowContext(ctx,
		"SELECT status_code, request_masked, response_masked FROM api_tester_runs").
		Scan(&code, &reqMasked, &respStored)
	if err != nil {
		t.Fatalf("api_tester_runs: %v", err)
	}
	if code == nil || *code != 200 {
		t.Fatalf("status_code run = %v, ingin 200", code)
	}
	if strings.Contains(reqMasked, "RAHASIA-KU") || strings.Contains(reqMasked, "XYZ-RAHASIA") {
		t.Fatalf("request tersimpan belum di-mask: %s", reqMasked)
	}
	if !strings.Contains(reqMasked, "masked") {
		t.Fatalf("request_masked tanpa penanda mask: %s", reqMasked)
	}
	var n int
	_ = db.Read.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM audit_trail WHERE action='api_tester.send' AND actor_id=?", adminID).Scan(&n)
	if n != 1 {
		t.Fatalf("audit api_tester.send = %d, ingin 1", n)
	}
}

// qris_static tidak punya API tester dan wajib ditolak dengan pesan jelas (§4.7).
func TestAPITesterQRISStaticDitolak(t *testing.T) {
	_, svc, _, adminID := apiTesterFixture(t)
	_, _, err := svc.Send(context.Background(), adminID, SendRequest{
		Provider: "qris_static", Method: "GET", Path: "/api/merchant/list",
	}, "127.0.0.1")
	if err == nil || !strings.Contains(err.Error(), "tidak punya API tester") {
		t.Fatalf("qris_static harus ditolak jelas, dapat: %v", err)
	}
}

// URL absolut dari input ditolak sebelum request dibuat (SSRF-safe §4.7).
func TestAPITesterURLAbsolutDitolak(t *testing.T) {
	_, svc, _, adminID := apiTesterFixture(t)
	for _, p := range []string{
		"https://evil.example/x", "http://169.254.169.254/latest/meta-data",
		"//evil.example/x", "/api/merchant/list?next=https://evil.example",
	} {
		_, _, err := svc.Send(context.Background(), adminID, SendRequest{
			Provider: "tripay", Method: "GET", Path: p,
		}, "127.0.0.1")
		if err == nil || !strings.Contains(err.Error(), "URL absolut ditolak") {
			t.Fatalf("path %q harus ditolak sebagai URL absolut, dapat: %v", p, err)
		}
	}
}

// Path di luar whitelist provider ditolak; method di luar GET/POST/DELETE ditolak.
func TestAPITesterWhitelistDanMethod(t *testing.T) {
	_, svc, _, adminID := apiTesterFixture(t)
	_, _, err := svc.Send(context.Background(), adminID, SendRequest{
		Provider: "tripay", Method: "GET", Path: "/admin/panel",
	}, "127.0.0.1")
	if err == nil || !strings.Contains(err.Error(), "whitelist") {
		t.Fatalf("path di luar whitelist harus ditolak, dapat: %v", err)
	}
	_, _, err = svc.Send(context.Background(), adminID, SendRequest{
		Provider: "tripay", Method: "PUT", Path: "/api/merchant/list",
	}, "127.0.0.1")
	if err == nil || !strings.Contains(err.Error(), "whitelist") {
		t.Fatalf("method PUT harus ditolak, dapat: %v", err)
	}
}

// Redirect tidak diikuti: 302 dari server memicu penolakan SSRF-safe, dan run
// tersimpan pada jalur error tetap ter-mask (§4.7).
func TestAPITesterRedirectTidakDiikuti(t *testing.T) {
	ctx := context.Background()
	db, svc, _, adminID := apiTesterFixture(t)

	mux := http.NewServeMux()
	mux.HandleFunc("/v2/target", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/v2/start", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/v2/target", http.StatusFound)
	})
	redirSrv := httptest.NewServer(mux)
	defer redirSrv.Close()
	svc.baseURLs["midtrans"] = redirSrv.URL

	_, _, err := svc.Send(ctx, adminID, SendRequest{
		Provider: "midtrans", Method: "GET", Path: "/v2/start",
		Body: `{"server_key":"RAHASIA-REDIRECT"}`,
	}, "127.0.0.1")
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("redirect harus ditolak, dapat: %v", err)
	}
	var reqMasked, respStored string
	var code *int
	if err := db.Read.QueryRowContext(ctx,
		"SELECT status_code, request_masked, response_masked FROM api_tester_runs").
		Scan(&code, &reqMasked, &respStored); err != nil {
		t.Fatalf("run jalur error wajib tercatat: %v", err)
	}
	if code != nil {
		t.Fatalf("jalur error tidak boleh punya status code")
	}
	if strings.Contains(reqMasked, "RAHASIA-REDIRECT") {
		t.Fatalf("jalur error menyimpan body mentah: %s", reqMasked)
	}
	if !strings.Contains(respStored, "redirect") {
		t.Fatalf("pesan error harus tersimpan di run, dapat: %s", respStored)
	}
}

// Provider tanpa base URL terkonfigurasi ditolak (§4.7: base dari config).
func TestAPITesterProviderTidakTerkonfigurasi(t *testing.T) {
	_, svc, _, adminID := apiTesterFixture(t)
	svc.baseURLs["duitku"] = ""
	_, _, err := svc.Send(context.Background(), adminID, SendRequest{
		Provider: "duitku", Method: "POST", Path: "/api/merchant/list",
	}, "127.0.0.1")
	if err == nil || !strings.Contains(err.Error(), "tidak terkonfigurasi") {
		t.Fatalf("provider tanpa base harus ditolak, dapat: %v", err)
	}
}
