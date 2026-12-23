// invoice_test.go — tabel kasus periode §12.3/§18.1 + markPaid monoton + isolir
// menghormati garansi. Semua fungsi murni ditest tanpa HTTP dan tanpa database;
// markPaid ditest dengan SQLite file sementara.
package domain

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"

	_ "modernc.org/sqlite" // driver sqlite untuk test database file sementara
)

func d(s string) time.Time {
	t, _ := support.ParseDate(s)
	return t
}

// Contoh normatif: Budi anchor 22, paid_until 22 Des 2026 -> 22 Jan 2027 (§12.3).
func TestNextPaidUntilAnchor22(t *testing.T) {
	got := NextPaidUntil(d("2026-12-22"), 1, 22)
	if support.FormatDate(got) != "2027-01-22" {
		t.Fatalf("anchor 22: dapat %s, ingin 2027-01-22", support.FormatDate(got))
	}
}

// Anchor 31: Jan 31 -> 28 Feb (bukan kabisat) -> 31 Mar (anchor kembali ke 31).
func TestNextPaidUntilAnchor31(t *testing.T) {
	cases := []struct{ prev, want string }{
		{"2026-01-31", "2026-02-28"}, // 2026 bukan kabisat
		{"2026-02-28", "2026-03-31"}, // anchor kembali ke 31 pada bulan yang punya 31
		{"2026-03-31", "2026-04-30"},
		{"2026-04-30", "2026-05-31"},
	}
	for _, c := range cases {
		got := NextPaidUntil(d(c.prev), 1, 31)
		if support.FormatDate(got) != c.want {
			t.Fatalf("anchor 31 dari %s: dapat %s, ingin %s", c.prev, support.FormatDate(got), c.want)
		}
	}
}

// Februari kabisat: 29 Feb 2028 -> 31 Mar 2028.
func TestNextPaidUntilKabisat(t *testing.T) {
	got := NextPaidUntil(d("2028-02-29"), 1, 31)
	if support.FormatDate(got) != "2028-03-31" {
		t.Fatalf("kabisat: dapat %s", support.FormatDate(got))
	}
}

// Anchor 30: Jan 30 -> Feb 28 (clamp) -> Mar 30.
func TestNextPaidUntilAnchor30(t *testing.T) {
	if got := support.FormatDate(NextPaidUntil(d("2026-01-30"), 1, 30)); got != "2026-02-28" {
		t.Fatalf("anchor 30 Feb: %s", got)
	}
	if got := support.FormatDate(NextPaidUntil(d("2026-02-28"), 1, 30)); got != "2026-03-30" {
		t.Fatalf("anchor 30 Mar: %s", got)
	}
}

// Anchor 29 pada Februari kabisat dan bukan.
func TestNextPaidUntilAnchor29(t *testing.T) {
	if got := support.FormatDate(NextPaidUntil(d("2028-01-29"), 1, 29)); got != "2028-02-29" {
		t.Fatalf("anchor 29 kabisat: %s", got)
	}
	if got := support.FormatDate(NextPaidUntil(d("2026-01-29"), 1, 29)); got != "2026-02-28" {
		t.Fatalf("anchor 29 bukan kabisat: %s", got)
	}
}

// NextPeriod: start = paid_until + 1 hari; Budi periode 23 Des 2026 - 22 Jan 2027.
func TestNextPeriodNormatif(t *testing.T) {
	start, end := NextPeriod(d("2026-12-22"), 1, 22)
	if support.FormatDate(start) != "2026-12-23" || support.FormatDate(end) != "2027-01-22" {
		t.Fatalf("periode normatif: %s - %s", support.FormatDate(start), support.FormatDate(end))
	}
}

// FirstPeriod pelanggan baru: mulai tanggal aktivasi.
func TestFirstPeriod(t *testing.T) {
	start, end := FirstPeriod(d("2026-12-22"), 1, 22)
	if support.FormatDate(start) != "2026-12-22" || support.FormatDate(end) != "2027-01-22" {
		t.Fatalf("first period: %s - %s", support.FormatDate(start), support.FormatDate(end))
	}
}

func openTestDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// markPaid monoton: paid_until dan garansi tidak pernah mundur (§12.5-1).
func TestMarkPaidMonoton(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	pkg := &store.Package{Code: "PPP20", Name: "Paket 20M", ServiceType: "pppoe",
		PriceIDR: 150000, BillingPeriodMonths: intp(1), ProfileName: "PPPoE-20M"}
	pid, _ := store.CreatePackage(ctx, db, pkg)
	pkg.ID = pid
	cust := &store.Customer{CustomerCode: "BUDI01", FullName: "Budi", PackageID: &pid,
		Status: "active", AnchorDay: intp(22), PaidUntil: strp("2026-12-22")}
	cid, _ := store.CreateCustomer(ctx, db, cust)

	inv := &store.Invoice{InvoiceNumber: "INV-20261222-0001", CustomerID: cid, PackageID: &pid,
		PeriodStart: "2026-12-23", PeriodEnd: "2027-01-22",
		BaseAmount: 150000, UniqueCode: 15, PayableAmount: 150015}
	invID, err := store.CreateInTx(db, func(tx *store.TX) (int64, error) {
		return store.InsertInvoiceTx(ctx, tx, inv)
	})
	if err != nil {
		t.Fatalf("insert invoice: %v", err)
	}

	err = db.WithTx(ctx, func(tx *store.TX) error {
		pe, _ := support.ParseDate("2027-01-22")
		return markPaidInvoiceTx(ctx, tx, invID, cid, pe, 3)
	})
	if err != nil {
		t.Fatalf("markPaid: %v", err)
	}
	c, _ := store.GetCustomer(ctx, db, cid)
	if c.PaidUntil == nil || *c.PaidUntil != "2027-01-22" {
		t.Fatalf("paid_until = %v, ingin 2027-01-22", c.PaidUntil)
	}
	// Garansi = paid_until + 3 hari.
	if c.ServiceGuaranteedUntil == nil || *c.ServiceGuaranteedUntil != "2027-01-25" {
		t.Fatalf("garansi = %v, ingin 2027-01-25", c.ServiceGuaranteedUntil)
	}
	// markPaid kedua dengan period_end lebih kecil: tidak boleh mundur (monoton).
	inv2 := &store.Invoice{InvoiceNumber: "INV-20261222-0002", CustomerID: cid, PackageID: &pid,
		PeriodStart: "2027-01-23", PeriodEnd: "2027-02-22",
		BaseAmount: 150000, PayableAmount: 150015}
	inv2ID, _ := store.CreateInTx(db, func(tx *store.TX) (int64, error) {
		return store.InsertInvoiceTx(ctx, tx, inv2)
	})
	pe, _ := support.ParseDate("2027-02-22")
	err = db.WithTx(ctx, func(tx *store.TX) error {
		return markPaidInvoiceTx(ctx, tx, inv2ID, cid, pe, 3)
	})
	if err != nil {
		t.Fatalf("markPaid 2: %v", err)
	}
	c2, _ := store.GetCustomer(ctx, db, cid)
	if *c2.PaidUntil != "2027-02-22" {
		t.Fatalf("paid_until = %s, ingin 2027-02-22", *c2.PaidUntil)
	}
	if *c2.ServiceGuaranteedUntil != "2027-02-25" {
		t.Fatalf("garansi = %s, ingin 2027-02-25 (monoton, tidak mundur)", *c2.ServiceGuaranteedUntil)
	}
}

// Konfirmasi kedua pada invoice yang sama tidak memajukan tempo 2 kali (§4.8).
func TestMarkPaidKeduaTidakMaju2Kali(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	pkg := &store.Package{Code: "PPP20", Name: "Paket 20M", ServiceType: "pppoe",
		PriceIDR: 150000, BillingPeriodMonths: intp(1)}
	pid, _ := store.CreatePackage(ctx, db, pkg)
	cid, _ := store.CreateCustomer(ctx, db, &store.Customer{
		CustomerCode: "BUDI01", FullName: "Budi", PackageID: &pid, Status: "active",
		AnchorDay: intp(22), PaidUntil: strp("2026-12-22")})
	inv := &store.Invoice{InvoiceNumber: "INV-1", CustomerID: cid, PeriodStart: "2026-12-23",
		PeriodEnd: "2027-01-22", BaseAmount: 150000, PayableAmount: 150015}
	invID, _ := store.CreateInTx(db, func(tx *store.TX) (int64, error) { return store.InsertInvoiceTx(ctx, tx, inv) })

	pe, _ := support.ParseDate("2027-01-22")
	for i := 0; i < 2; i++ {
		err := db.WithTx(ctx, func(tx *store.TX) error {
			return markPaidInvoiceTx(ctx, tx, invID, cid, pe, 0)
		})
		if i == 0 && err != nil {
			t.Fatalf("markPaid pertama gagal: %v", err)
		}
		if i == 1 && err == nil {
			t.Fatalf("konfirmasi kedua harus gagal (ErrInvoiceNotUnpaid)")
		}
	}
	c, _ := store.GetCustomer(ctx, db, cid)
	if *c.PaidUntil != "2027-01-22" {
		t.Fatalf("tempo maju 2 kali: %s", *c.PaidUntil)
	}
}

func intp(v int64) *int64   { return &v }
func strp(s string) *string { return &s }
