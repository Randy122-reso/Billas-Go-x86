// render_pages_test.go — §15.1/§15.2 di level HTTP: halaman-halaman harus
// ter-render penuh (status 200, body memuat </html>, tidak kosong). Penjaga
// regresi atas bug "layout incomplete" — semua halaman sempat mengembalikan
// body kosong senyap (ditemukan dan diperbaiki 23 Desember 2026).
package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

// customerSession membuat pelanggan sungguhan + sesi customer sah.
func customerSession(t *testing.T, db *store.DB) (cookie string, customerID int64) {
	t.Helper()
	ctx := context.Background()
	cid, err := store.CreateCustomer(ctx, db, &store.Customer{
		CustomerCode: "CUST-UI-01", FullName: "Pelanggan Uji UI", Status: "active",
		AnchorDay: testIntp(5),
	})
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}
	mgr := session.NewManager(db)
	id, _, _, err := mgr.Create(ctx, "customer", cid)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	token, _, err := mgr.Rotate(ctx, id)
	if err != nil {
		t.Fatalf("rotate session: %v", err)
	}
	return session.CookieName + "=" + token, cid
}

// postForm mengirim POST form dengan cookie + CSRF (redirect tidak diikuti).
func postForm(t *testing.T, ts *httptest.Server, path, form, cookie, csrf string) (status int, location string) {
	t.Helper()
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, err := http.NewRequest("POST", ts.URL+path, strings.NewReader(form))
	if err != nil {
		t.Fatalf("request %s: %v", path, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, resp.Header.Get("Location")
}

func TestSemuaHalamanRenderPenuh(t *testing.T) {
	ts, db := testServer(t)
	ctx := context.Background()
	adminCookie, _, adminID := adminSession(t, db)
	// Nyalakan Modul 6-7 lewat settings supaya halamannya bisa diakses.
	for _, k := range []string{"features.webhook_simulator", "features.api_tester"} {
		if err := db.SetSetting(ctx, k, "true", adminID); err != nil {
			t.Fatalf("SetSetting %s: %v", k, err)
		}
	}
	custCookie, cid := customerSession(t, db)

	// Invoice milik pelanggan untuk halaman detail pelanggan.
	pkgID, err := store.CreatePackage(ctx, db, &store.Package{
		Code: "PP30", Name: "PPPoE 30 Hari", ServiceType: "pppoe", PriceIDR: 150000,
		BillingPeriodMonths: testIntp(1),
	})
	if err != nil {
		t.Fatalf("create package: %v", err)
	}
	invID, err := store.CreateInTx(db, func(tx *store.TX) (int64, error) {
		return store.InsertInvoiceTx(ctx, tx, &store.Invoice{
			InvoiceNumber: "INV-UI-001", CustomerID: cid, PackageID: &pkgID,
			PeriodStart: "2026-12-01", PeriodEnd: "2026-12-31",
			BaseAmount: 150000, PayableAmount: 150000, Status: "unpaid",
		})
	})
	if err != nil {
		t.Fatalf("create invoice: %v", err)
	}

	// Order captive untuk halaman pembayaran wifi (?stage=pay — tujuan
	// redirect wifi.js setelah POST /api/wifi/pay/create).
	routerID, err := store.CreateRouter(ctx, db, &store.Router{
		Name: "RTRW-GW", Host: "192.168.88.1", APIPort: 8728,
		APIUsername: "billing-api", IsActive: true,
	})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	wifiOrdID, err := store.CreateInTx(db, func(tx *store.TX) (int64, error) {
		return store.InsertOrderTx(ctx, tx, &store.Order{
			PublicToken: "wifi-pay-0123456789abcdef01234", Source: "captive_portal",
			BaseAmount: 5000, UniqueCode: 15, PayableAmount: 5015,
		})
	})
	if err != nil {
		t.Fatalf("create wifi order: %v", err)
	}
	_ = wifiOrdID

	halaman := []struct{ path, cookie string }{
		{"/", ""},
		{"/wifi?ssid=RTRWNET&router_id=" + itoa(routerID), ""},
		{"/admin/login", ""},
		{"/admin/dashboard", adminCookie},
		{"/admin/customers", adminCookie},
		{"/admin/packages", adminCookie},
		{"/admin/routers", adminCookie},
		{"/admin/invoices", adminCookie},
		{"/admin/vouchers", adminCookie},
		{"/admin/wifi/sessions", adminCookie},
		{"/admin/analytics", adminCookie},
		{"/admin/reconciliation", adminCookie},
		{"/admin/qris-reconciliation", adminCookie},
		{"/admin/settings", adminCookie},
		{"/admin/burst", adminCookie},
		{"/admin/simulator", adminCookie},
		{"/admin/api-tester", adminCookie},
		{"/portal/login", ""},
		{"/portal/check", custCookie},
		{"/portal/account", custCookie},
		{"/portal/qris-unique", custCookie},
		{"/portal/invoice/" + itoa(invID), custCookie},
		{"/portal/payment-status/" + itoa(invID), custCookie},
		{"/wifi?stage=pay&order=wifi-pay-0123456789abcdef01234", ""},
	}
	for _, h := range halaman {
		t.Run(h.path, func(t *testing.T) {
			body := ambilBody(t, ts, h.path, h.cookie)
			if !strings.Contains(body, "</html>") {
				t.Errorf("halaman %s tidak ter-render penuh (tanpa </html>)", h.path)
			}
			if len(body) < 300 {
				t.Errorf("halaman %s mencurigakan kosong: %d byte", h.path, len(body))
			}
		})
	}
}

// Halaman voucher publik: order dibayar lewat dispatch simulator (pipeline
// webhook sama), lalu GET /voucher/{token} menampilkan halaman voucher utuh.
func TestHalamanVoucherPublikRender(t *testing.T) {
	ts, db := testServer(t)
	ctx := context.Background()
	cookie, csrf, adminID := adminSession(t, db)
	if err := db.SetSetting(ctx, "features.webhook_simulator", "true", adminID); err != nil {
		t.Fatalf("set flag: %v", err)
	}
	order := fixtureOrderPembayaran(t, db)

	status, loc := postForm(t, ts, "/admin/simulator/webhook",
		"provider=tripay&mode=sign&target_ref=SIM-HTTP-REF&paid_amount=5000", cookie, csrf)
	if status != http.StatusSeeOther || !strings.Contains(loc, "kind=ok") {
		t.Fatalf("dispatch: status %d loc %s, ingin 303 kind=ok", status, loc)
	}

	body := ambilBody(t, ts, "/voucher/"+order.PublicToken, "")
	if !strings.Contains(body, "</html>") {
		t.Fatalf("halaman voucher tidak ter-render penuh")
	}
	if !strings.Contains(body, "Voucher") {
		t.Fatalf("halaman voucher tanpa konten voucher")
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
