// webhook_test.go — pipeline §14.5: signature, idempotency dobel, mismatch tidak
// auto-lunas, voucher idempotent per order, reaktivasi isolir.
package domain

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"encoding/json"

	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

// fakeProvider provider uji dengan signature sederhana.
type fakeProvider struct{}

func (f *fakeProvider) Name() string { return "tripay" }

func (f *fakeProvider) CreateTransaction(ctx context.Context, req gateway.CreateTxRequest) (gateway.CreateTxResult, error) {
	return gateway.CreateTxResult{ProviderRef: "REF-" + req.MerchantRef}, nil
}

func (f *fakeProvider) VerifyWebhook(headers http.Header, rawBody []byte) (gateway.WebhookEvent, error) {
	if headers.Get("X-Sig") != "sig-kuat" {
		return gateway.WebhookEvent{}, gateway.ErrNotSupported
	}
	var p struct {
		Ref    string `json:"merchant_ref"`
		Amount int64  `json:"amount"`
	}
	if err := json.Unmarshal(rawBody, &p); err != nil {
		return gateway.WebhookEvent{}, err
	}
	return gateway.WebhookEvent{
		MerchantRef: p.Ref, ProviderRef: "REF", PaidAmount: p.Amount,
		Status: "paid", EventKey: "tripay:REF:" + p.Ref,
	}, nil
}

func (f *fakeProvider) CreatePersistentAccount(ctx context.Context, req gateway.CreateAccountRequest) (gateway.AccountResult, error) {
	return gateway.AccountResult{AccountRef: "ACC-" + req.CustomerCode}, nil
}

func (f *fakeProvider) CreateQrisUnique(ctx context.Context, req gateway.CreateQrisRequest) (gateway.QrisResult, error) {
	return gateway.QrisResult{QrisRef: "QR-" + req.CustomerCode}, nil
}

func webhookFixture(t *testing.T) (*store.DB, *WebhookService, *store.Package, *store.Order) {
	t.Helper()
	ctx := context.Background()
	// Kunci uji 32 byte untuk enkripsi password voucher.
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	SetEncryptionKey(key)
	db, err := store.Open(filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	pkg := &store.Package{Code: "HS1D", Name: "Hotspot 1D", ServiceType: "hotspot",
		PriceIDR: 5000, DurationDays: intp(1), ProfileName: "Hotspot-1D"}
	pid, _ := store.CreatePackage(ctx, db, pkg)
	pkg.ID = pid
	order := &store.Order{PublicToken: "0123456789abcdef0123456789abcdef",
		Source: "hotspot", PackageID: &pid, BaseAmount: 5000, UniqueCode: 0, PayableAmount: 5000}
	oid, _ := store.CreateInTx(db, func(tx *store.TX) (int64, error) { return store.InsertOrderTx(ctx, tx, order) })
	order.ID = oid

	invoices := NewInvoiceService(db, 0)
	vouchers := NewVoucherService(db)
	orders := NewOrderService(db)
	providers := map[string]Provider{"tripay": &fakeProvider{}}
	wh := NewWebhookService(db, providers, invoices, vouchers, orders, 0)
	return db, wh, pkg, order
}

func headers(sign bool) http.Header {
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	if sign {
		h.Set("X-Sig", "sig-kuat")
	}
	return h
}

// Signature salah 401 semantik: error dikembalikan, tidak ada efek bisnis (§14.5-2).
func TestWebhookSignatureSalah(t *testing.T) {
	ctx := context.Background()
	db, wh, _, order := webhookFixture(t)
	_, err := wh.Handle(ctx, "tripay", headers(false),
		[]byte(`{"merchant_ref":"UNKNOWN","amount":5000}`), false)
	if err == nil {
		t.Fatalf("signature salah harus error")
	}
	// Tidak ada webhook_events.
	var n int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM webhook_events").Scan(&n)
	if n != 0 {
		t.Fatalf("event tidak boleh tercatat saat signature gagal")
	}
	_ = order
}

// Event dobel: efek bisnis 1 kali (§12.5-5, §14.5-3).
func TestWebhookDobelEfek1Kali(t *testing.T) {
	ctx := context.Background()
	db, wh, pkg, order := webhookFixture(t)
	body := []byte(`{"merchant_ref":"ORDER-REF","amount":5000}`)
	// Hubungkan transaksi ke order.
	err := db.WithTx(ctx, func(tx *store.TX) error {
		_, err := store.InsertPaymentTxnTx(ctx, tx, &store.PaymentTxn{
			Provider: "tripay", MerchantRef: "ORDER-REF", OrderID: &order.ID, Amount: 5000,
		})
		return err
	})
	if err != nil {
		t.Fatalf("insert txn: %v", err)
	}

	res1, err := wh.Handle(ctx, "tripay", headers(true), body, false)
	if err != nil || res1.Status != "ok" {
		t.Fatalf("pertama: %+v err=%v", res1, err)
	}
	res2, err := wh.Handle(ctx, "tripay", headers(true), body, false)
	if err != nil {
		t.Fatalf("kedua error: %v", err)
	}
	if res2.Status != "duplicate" {
		t.Fatalf("kedua harus duplicate, dapat %s", res2.Status)
	}
	// 1 voucher saja, dan status order paid.
	v, _ := store.GetVoucherByOrder(ctx, db, order.ID)
	if v == nil {
		t.Fatalf("voucher harus dibuat")
	}
	o, _ := store.GetOrderByID(ctx, db, order.ID)
	if o.Status != "paid" {
		t.Fatalf("order status = %s", o.Status)
	}
	_ = pkg
	// Retry queue: push hotspot_create hanya untuk router aktif yang terdaftar
	// (DB uji belum punya router, jadi 0 job — dan dobel tidak menambah).
	var jobs int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM retry_queue WHERE job_type='hotspot_create'").Scan(&jobs)
	if jobs > 1 {
		t.Fatalf("hotspot_create = %d, maksimal 1 (dobel tidak menambah)", jobs)
	}
	var vouchers int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM vouchers").Scan(&vouchers)
	if vouchers != 1 {
		t.Fatalf("voucher = %d, ingin 1 (idempotent per order)", vouchers)
	}
}

// Nominal tidak cocok: mismatch, tidak auto-lunas (§12.5-6).
func TestWebhookMismatchTidakLunas(t *testing.T) {
	ctx := context.Background()
	db, wh, _, order := webhookFixture(t)
	_ = db.WithTx(ctx, func(tx *store.TX) error {
		_, err := store.InsertPaymentTxnTx(ctx, tx, &store.PaymentTxn{
			Provider: "tripay", MerchantRef: "ORDER-REF", OrderID: &order.ID, Amount: 5000,
		})
		return err
	})
	res, err := wh.Handle(ctx, "tripay", headers(true),
		[]byte(`{"merchant_ref":"ORDER-REF","amount":4999}`), false)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if res.Status != "mismatch" {
		t.Fatalf("harus mismatch, dapat %s", res.Status)
	}
	o, _ := store.GetOrderByID(ctx, db, order.ID)
	if o.Status != "pending" {
		t.Fatalf("order harus tetap pending, dapat %s", o.Status)
	}
	var n int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM vouchers").Scan(&n)
	if n != 0 {
		t.Fatalf("tidak boleh ada voucher dari nominal salah")
	}
}

// Referensi tidak dikenal: unmatched (§14.5-4).
func TestWebhookUnknownRef(t *testing.T) {
	_, wh, _, _ := webhookFixture(t)
	res, err := wh.Handle(context.Background(), "tripay", headers(true),
		[]byte(`{"merchant_ref":"GAJELAS","amount":5000}`), false)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if res.Status != "unmatched" {
		t.Fatalf("harus unmatched, dapat %s", res.Status)
	}
}
