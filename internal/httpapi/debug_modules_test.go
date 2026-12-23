// debug_modules_test.go — fase 13 penuh di level HTTP (§4.6/§4.7/§13/§14.7-8):
// POST dispatch/send saat flag OFF menjawab 403; dengan flag ON + sesi admin +
// CSRF, dispatch simulator masuk pipeline yang sama sampai order lunas, dan
// riwayat run terbaca via JSON.
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

func testIntp(v int64) *int64 { return &v }

// adminSession membuat admin sungguhan + sesi sah + token CSRF mentah untuk POST form.
func adminSession(t *testing.T, db *store.DB) (cookie, csrf string, adminID int64) {
	t.Helper()
	ctx := context.Background()
	adminID, err := store.CreateUser(ctx, db, &store.User{
		Username: "admin-http", DisplayName: "Admin HTTP", PasswordHash: "uji",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	mgr := session.NewManager(db)
	id, _, _, err := mgr.Create(ctx, "admin", adminID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	token, csrfToken, err := mgr.Rotate(ctx, id)
	if err != nil {
		t.Fatalf("rotate session: %v", err)
	}
	return session.CookieName + "=" + token, csrfToken, adminID
}

// Flag OFF (default seed): POST dispatch dan send menjawab 403 sebelum
// pemeriksaan sesi — kontrak route tetap terdaftar (§4.6, §4.7).
func TestSimulatorAPITesterFlagOFF403(t *testing.T) {
	ts, _ := testServer(t)
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	for _, path := range []string{"/admin/simulator/webhook", "/admin/api-tester/send"} {
		req, _ := http.NewRequest("POST", ts.URL+path,
			strings.NewReader("provider=tripay&mode=sign"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s flag OFF: dapat %d, ingin 403", path, resp.StatusCode)
		}
	}
}

// fixtureOrderPembayaran menyiapkan paket + order + transaksi yang menaut order.
func fixtureOrderPembayaran(t *testing.T, db *store.DB) store.Order {
	t.Helper()
	ctx := context.Background()
	pkg := &store.Package{Code: "HS1D", Name: "Hotspot 1D", ServiceType: "hotspot",
		PriceIDR: 5000, DurationDays: testIntp(1), ProfileName: "Hotspot-1D"}
	pid, err := store.CreatePackage(ctx, db, pkg)
	if err != nil {
		t.Fatalf("create package: %v", err)
	}
	order := &store.Order{PublicToken: "0123456789abcdef0123456789abcddf",
		Source: "hotspot", PackageID: &pid, BaseAmount: 5000, UniqueCode: 0, PayableAmount: 5000}
	oid, err := store.CreateInTx(db, func(tx *store.TX) (int64, error) {
		return store.InsertOrderTx(ctx, tx, order)
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	order.ID = oid
	if err := db.WithTx(ctx, func(tx *store.TX) error {
		_, err := store.InsertPaymentTxnTx(ctx, tx, &store.PaymentTxn{
			Provider: "tripay", MerchantRef: "SIM-HTTP-REF", OrderID: &order.ID, Amount: 5000,
		})
		return err
	}); err != nil {
		t.Fatalf("insert txn: %v", err)
	}
	return *order
}

// Dispatch end-to-end: flag ON + sesi admin + CSRF → order lunas via pipeline
// webhook yang sama, riwayat run + audit tercatat, JSON runs terbaca.
func TestSimulatorDispatchEndToEnd(t *testing.T) {
	ts, db := testServer(t)
	ctx := context.Background()
	if err := db.SetSetting(ctx, "features.webhook_simulator", "true", 0); err != nil {
		t.Fatalf("set flag: %v", err)
	}
	order := fixtureOrderPembayaran(t, db)
	cookie, csrf, adminID := adminSession(t, db)
	_ = adminID

	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, _ := http.NewRequest("POST", ts.URL+"/admin/simulator/webhook",
		strings.NewReader("provider=tripay&mode=sign&target_ref=SIM-HTTP-REF&paid_amount=5000"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	loc := resp.Header.Get("Location")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || !strings.Contains(loc, "kind=ok") {
		t.Fatalf("dispatch dapat %d loc=%s, ingin 303 kind=ok", resp.StatusCode, loc)
	}

	o, _ := store.GetOrderByID(ctx, db, order.ID)
	if o.Status != "paid" {
		t.Fatalf("order status = %s, ingin paid (pipeline sama)", o.Status)
	}
	v, _ := store.GetVoucherByOrder(ctx, db, order.ID)
	if v == nil {
		t.Fatalf("voucher wajib dibuat")
	}
	var n int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM simulator_runs").Scan(&n)
	if n != 1 {
		t.Fatalf("simulator_runs = %d, ingin 1", n)
	}
	_ = db.Read.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM audit_trail WHERE action='simulator.dispatch'").Scan(&n)
	if n != 1 {
		t.Fatalf("audit simulator.dispatch = %d, ingin 1", n)
	}

	// Riwayat JSON dengan sesi yang sama.
	req2, _ := http.NewRequest("GET", ts.URL+"/admin/simulator/runs", nil)
	req2.Header.Set("Cookie", cookie)
	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatalf("runs: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("runs dapat %d, ingin 200", resp2.StatusCode)
	}
	var out struct {
		Runs []map[string]any `json:"runs"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&out); err != nil {
		t.Fatalf("decode runs: %v", err)
	}
	if len(out.Runs) != 1 {
		t.Fatalf("runs JSON = %d, ingin 1", len(out.Runs))
	}
}

// Send end-to-end: URL absolut dari form ditolak dengan flash err — kontrak
// SSRF-safe terlihat sampai ke HTTP.
func TestAPITesterSendEndToEndDitolak(t *testing.T) {
	ts, db := testServer(t)
	ctx := context.Background()
	if err := db.SetSetting(ctx, "features.api_tester", "true", 0); err != nil {
		t.Fatalf("set flag: %v", err)
	}
	cookie, csrf, _ := adminSession(t, db)

	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, _ := http.NewRequest("POST", ts.URL+"/admin/api-tester/send",
		strings.NewReader("provider=tripay&method=GET&path=https://evil.example/x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	loc := resp.Header.Get("Location")
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || !strings.Contains(loc, "kind=err") {
		t.Fatalf("send dapat %d loc=%s, ingin 303 kind=err", resp.StatusCode, loc)
	}
	if !strings.Contains(loc, "URL+absolut+ditolak") && !strings.Contains(loc, "URL%20absolut%20ditolak") {
		t.Fatalf("pesan SSRF-safe harus muncul di flash, loc=%s", loc)
	}
	var n int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM api_tester_runs").Scan(&n)
	if n != 0 {
		t.Fatalf("penolakan sebelum request tidak boleh menyimpan run")
	}
}
