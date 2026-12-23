// simulator_test.go — Modul 6 tertest dispatch (§4.6, §14.7, fase 13):
// dispatch masuk pipeline webhook yang sama (bukan jalur pintas), mode sign
// menghasilkan signature asli dan ber efek bisnis penuh, mode bypass ditolak
// verifikasi tanpa efek, efek dobel tetap 1 kali, riwayat simulator_runs
// tersimpan dengan signature di-mask, audit simulator.dispatch tercatat.
package domain

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

const (
	simTripaySecret   = "rahasia-tripay-simulator-0123456789"
	simMidtransSecret = "rahasia-midtrans-simulator-0123456789"
	simTargetRef      = "SIM-ORDER-REF"
)

func simulatorFixture(t *testing.T) (*store.DB, *SimulatorService, *store.Order, gateway.Deps, int64) {
	t.Helper()
	ctx := context.Background()
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 5)
	}
	SetEncryptionKey(key)
	db, err := store.Open(filepath.Join(t.TempDir(), "sim.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	// Admin sungguhan: simulator_runs.admin_user_id ber-FK ke users(id).
	adminID, err := store.CreateUser(ctx, db, &store.User{
		Username: "admin-sim", DisplayName: "Admin Simulator", PasswordHash: "uji",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	deps := gateway.Deps{
		TripayPrivateKey:  simTripaySecret,
		MidtransServerKey: simMidtransSecret,
	}
	providers, err := gateway.Build(deps)
	if err != nil {
		t.Fatalf("build providers: %v", err)
	}
	// qris_static terdaftar sebagai provider webhook-less: harus menempuh
	// cabang "tidak punya simulator", bukan "tidak dikenal" (§4.6).
	providers["qris_static"] = &gateway.QRISStatic{}
	wh := NewWebhookService(db, providers,
		NewInvoiceService(db, 0), NewVoucherService(db), NewOrderService(db), 0)
	sim := NewSimulatorService(db, wh, "sign", deps)

	pkg := &store.Package{Code: "HS1D", Name: "Hotspot 1D", ServiceType: "hotspot",
		PriceIDR: 5000, DurationDays: intp(1), ProfileName: "Hotspot-1D"}
	pid, err := store.CreatePackage(ctx, db, pkg)
	if err != nil {
		t.Fatalf("create package: %v", err)
	}
	order := &store.Order{PublicToken: "0123456789abcdef0123456789abcdee",
		Source: "hotspot", PackageID: &pid, BaseAmount: 5000, UniqueCode: 0, PayableAmount: 5000}
	oid, err := store.CreateInTx(db, func(tx *store.TX) (int64, error) {
		return store.InsertOrderTx(ctx, tx, order)
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	order.ID = oid
	// Transaksi pembayaran yang menaut order — target dispatch simulator.
	if err := db.WithTx(ctx, func(tx *store.TX) error {
		_, err := store.InsertPaymentTxnTx(ctx, tx, &store.PaymentTxn{
			Provider: "tripay", MerchantRef: simTargetRef, OrderID: &order.ID, Amount: 5000,
		})
		return err
	}); err != nil {
		t.Fatalf("insert txn: %v", err)
	}
	return db, sim, order, deps, adminID
}

// Dispatch mode sign: signature asli dibangun dari secret provider, lulus
// verifikasi, dan masuk pipeline yang sama — order lunas + voucher dibuat,
// webhook_events tercatat berstatus simulated (penanda Modul 6).
func TestSimulatorSignMasukPipelinePenuh(t *testing.T) {
	ctx := context.Background()
	db, sim, order, _, adminID := simulatorFixture(t)

	res, err := sim.Simulate(ctx, adminID, SimulateRequest{
		Provider: "tripay", Mode: "sign", TargetRef: simTargetRef,
		PaidAmount: 5000, Status: "PAID",
	}, "10.20.30.40")
	if err != nil {
		t.Fatalf("dispatch sign: %v", err)
	}
	if res != "ok" {
		t.Fatalf("hasil pipeline = %s, ingin ok", res)
	}

	// Efek bisnis penuh: order paid, voucher 1.
	o, _ := store.GetOrderByID(ctx, db, order.ID)
	if o.Status != "paid" {
		t.Fatalf("order status = %s, ingin paid", o.Status)
	}
	v, _ := store.GetVoucherByOrder(ctx, db, order.ID)
	if v == nil {
		t.Fatalf("voucher wajib dibuat oleh pipeline yang sama")
	}

	// webhook_events tercatat dengan penanda simulated.
	var status, provider string
	err = db.Read.QueryRowContext(ctx,
		"SELECT status, provider FROM webhook_events").Scan(&status, &provider)
	if err != nil {
		t.Fatalf("webhook_events: %v", err)
	}
	if status != "simulated" || provider != "tripay" {
		t.Fatalf("event status=%s provider=%s, ingin simulated/tripay", status, provider)
	}

	// Riwayat run: signature di-mask, tidak pernah utuh.
	var mode, sigMasked, result string
	err = db.Read.QueryRowContext(ctx,
		"SELECT mode, signature_masked, result FROM simulator_runs").Scan(&mode, &sigMasked, &result)
	if err != nil {
		t.Fatalf("simulator_runs: %v", err)
	}
	if mode != "sign" || result != "ok" {
		t.Fatalf("run mode=%s result=%s, ingin sign/ok", mode, result)
	}
	if !strings.Contains(sigMasked, "****") || len(sigMasked) > 12 {
		t.Fatalf("signature_masked = %q — wajib di-mask pendek", sigMasked)
	}

	// Audit simulator.dispatch tercatat dengan aktor dan IP.
	var n int
	_ = db.Read.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM audit_trail WHERE action='simulator.dispatch' AND actor_id=? AND ip_address='10.20.30.40'", adminID).Scan(&n)
	if n != 1 {
		t.Fatalf("audit simulator.dispatch = %d, ingin 1", n)
	}
}

// Mode bypass: tanpa signature, verifikasi pipeline menolak — tidak ada efek
// bisnis, event tidak tercatat, upaya tetap masuk riwayat run (§4.6).
func TestSimulatorBypassDitolakVerifikasi(t *testing.T) {
	ctx := context.Background()
	db, sim, order, _, adminID := simulatorFixture(t)

	res, err := sim.Simulate(ctx, adminID, SimulateRequest{
		Provider: "tripay", Mode: "bypass", TargetRef: simTargetRef,
		PaidAmount: 5000, Status: "PAID",
	}, "10.20.30.40")
	if err == nil {
		t.Fatalf("bypass tanpa signature wajib ditolak verifikasi")
	}
	if res != "unknown" {
		t.Fatalf("hasil bypass = %s, ingin unknown", res)
	}
	o, _ := store.GetOrderByID(ctx, db, order.ID)
	if o.Status != "pending" {
		t.Fatalf("order harus tetap pending, dapat %s", o.Status)
	}
	var n int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM vouchers").Scan(&n)
	if n != 0 {
		t.Fatalf("bypass tidak boleh membuat voucher")
	}
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM webhook_events").Scan(&n)
	if n != 0 {
		t.Fatalf("event tidak boleh tercatat saat verifikasi gagal")
	}
	var mode, sigMasked string
	err = db.Read.QueryRowContext(ctx,
		"SELECT mode, signature_masked FROM simulator_runs").Scan(&mode, &sigMasked)
	if err != nil {
		t.Fatalf("simulator_runs: %v", err)
	}
	if mode != "bypass" || sigMasked != "bypass" {
		t.Fatalf("run mode=%s sig=%s, ingin bypass/bypass", mode, sigMasked)
	}
}

// Dispatch dobel lewat simulator: event key berbeda per dispatch, tetapi efek
// bisnis tetap 1 kali (idempotency pipeline terjaga, §4.6 + §14.5-3).
func TestSimulatorDobelEfekBisnis1Kali(t *testing.T) {
	ctx := context.Background()
	db, sim, _, _, adminID := simulatorFixture(t)

	for i := 0; i < 2; i++ {
		res, err := sim.Simulate(ctx, adminID, SimulateRequest{
			Provider: "tripay", Mode: "sign", TargetRef: simTargetRef,
			PaidAmount: 5000, Status: "PAID",
		}, "127.0.0.1")
		if err != nil || res != "ok" {
			t.Fatalf("dispatch %d: res=%s err=%v", i+1, res, err)
		}
	}
	var vouchers int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM vouchers").Scan(&vouchers)
	if vouchers != 1 {
		t.Fatalf("voucher = %d, ingin 1 (efek bisnis 1 kali)", vouchers)
	}
	var runs int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM simulator_runs").Scan(&runs)
	if runs != 2 {
		t.Fatalf("runs = %d, ingin 2 (tiap dispatch tercatat)", runs)
	}
}

// Provider dengan webhook penuh berbeda (midtrans) juga lulus: simulator
// membangun signature SHA512 persis kontrak provider (§12.2).
func TestSimulatorMidtransSign(t *testing.T) {
	ctx := context.Background()
	db, sim, order, _, adminID := simulatorFixture(t)

	res, err := sim.Simulate(ctx, adminID, SimulateRequest{
		Provider: "midtrans", Mode: "sign", TargetRef: simTargetRef,
		PaidAmount: 5000, Status: "settlement",
	}, "127.0.0.1")
	if err != nil || res != "ok" {
		t.Fatalf("midtrans sign: res=%s err=%v", res, err)
	}
	o, _ := store.GetOrderByID(ctx, db, order.ID)
	if o.Status != "paid" {
		t.Fatalf("order status = %s, ingin paid", o.Status)
	}
}

// Provider tanpa webhook (qris_static) dan provider asing ditolak dengan
// pesan jelas — tidak ada run dan tidak ada efek (§4.6, §14.7).
func TestSimulatorProviderDitolak(t *testing.T) {
	ctx := context.Background()
	db, sim, _, _, adminID := simulatorFixture(t)

	if _, err := sim.Simulate(ctx, adminID, SimulateRequest{Provider: "qris_static",
		Mode: "sign", TargetRef: simTargetRef, PaidAmount: 5000}, "127.0.0.1"); err == nil ||
		!strings.Contains(err.Error(), "tidak punya simulator") {
		t.Fatalf("qris_static harus ditolak jelas, dapat: %v", err)
	}
	if _, err := sim.Simulate(ctx, adminID, SimulateRequest{Provider: "makelar",
		Mode: "sign", TargetRef: simTargetRef, PaidAmount: 5000}, "127.0.0.1"); err == nil ||
		!strings.Contains(err.Error(), "tidak dikenal") {
		t.Fatalf("provider asing harus ditolak, dapat: %v", err)
	}
	var n int
	_ = db.Read.QueryRowContext(ctx, "SELECT COUNT(*) FROM simulator_runs").Scan(&n)
	if n != 0 {
		t.Fatalf("dispatch ditolak tidak boleh menyimpan run")
	}
}
