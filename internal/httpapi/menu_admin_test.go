// menu_admin_test.go — §15.1 di level HTTP: menu admin menyembunyikan
// Simulator/API Tester/BurstCalc saat flag OFF (default), menampilkannya saat
// settings menyalakan flag (tanpa restart), dan menu admin tidak muncul di
// halaman publik. Menyembunyikan menu bukan pengganti guard route 403 — itu
// sudah tertest di debug_modules_test.go.
package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func ambilBody(t *testing.T, ts *httptest.Server, path, cookie string) string {
	t.Helper()
	req, err := http.NewRequest("GET", ts.URL+path, nil)
	if err != nil {
		t.Fatalf("request %s: %v", path, err)
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d, ingin 200", path, resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("baca body %s: %v", path, err)
	}
	return string(b)
}

func TestAdminMenuFlagGateSesuaiSettings(t *testing.T) {
	ts, db := testServer(t)
	cookie, _, _ := adminSession(t, db)

	// Default: BurstCalc ON (modul inti), Simulator dan API Tester OFF —
	// hanya link flag OFF yang tersembunyi; menu inti tetap tampil.
	body := ambilBody(t, ts, "/admin/customers", cookie)
	if !strings.Contains(body, "/admin/burst") {
		t.Errorf("BurstCalc default ON: link menu harus tampil")
	}
	for _, l := range []string{"/admin/simulator", "/admin/api-tester"} {
		if strings.Contains(body, l) {
			t.Errorf("flag OFF (default env): link menu %s masih tampil", l)
		}
	}
	if !strings.Contains(body, "/admin/dashboard") {
		t.Errorf("menu inti admin tidak tampil di /admin/customers")
	}

	// Toggle via settings (jalur Admin Pengaturan) tanpa restart: matikan
	// BurstCalc, nyalakan Simulator dan API Tester — resolver membaca settings
	// per request.
	ctx := context.Background()
	setting := map[string]string{
		"features.burstcalc":         "false",
		"features.webhook_simulator": "true",
		"features.api_tester":        "true",
	}
	for k, v := range setting {
		if err := db.SetSetting(ctx, k, v, 1); err != nil {
			t.Fatalf("SetSetting %s: %v", k, err)
		}
	}
	body2 := ambilBody(t, ts, "/admin/customers", cookie)
	if strings.Contains(body2, "/admin/burst") {
		t.Errorf("features.burstcalc=false: link menu BurstCalc masih tampil")
	}
	for _, l := range []string{"/admin/simulator", "/admin/api-tester"} {
		if !strings.Contains(body2, l) {
			t.Errorf("flag ON via settings: link menu %s tidak tampil", l)
		}
	}

	// Halaman publik: menu admin tidak boleh muncul (navigasi sesuai peran).
	pub := ambilBody(t, ts, "/", "")
	if strings.Contains(pub, "/admin/customers") {
		t.Errorf("menu admin tampil di halaman publik")
	}
}
