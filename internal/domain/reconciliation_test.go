// reconciliation_test.go — kode tetap anti-tabrakan Modul 8 (§12.6), isolir cron
// (§14.2-4), dan alur claim → konfirmasi/tolak pelanggan (§4.8, §12.5-7, §14.6):
// konfirmasi nominal persis melunasi 1 kali, memajukan tempo, reaktivasi isolir;
// konfirmasi kedua tidak ber-efek; tolak nominal tidak cocok tidak melunasi.
package domain

import (
	"context"
	"errors"
	"testing"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// claimFixture pelanggan PPPoE BUDI01 dengan paid_until 10 hari lalu dan 1 invoice
// unpaid payable 150015 (base 150000 + kode tetap 15), plus 1 user admin penguji
// (confirmed_by ber-FK ke users).
func claimFixture(t *testing.T) (*store.DB, *InvoiceService, *ReconciliationService,
	*QrisFixedService, int64, int64, int64, int64) {

	t.Helper()
	ctx := context.Background()
	db := openTestDB(t)
	pkg := &store.Package{Code: "PPP20", Name: "Paket 20M", ServiceType: "pppoe",
		PriceIDR: 150000, BillingPeriodMonths: intp(1), ProfileName: "PPPoE-20M"}
	pid, _ := store.CreatePackage(ctx, db, pkg)
	pkg.ID = pid

	rtrID, err := store.CreateRouter(ctx, db, &store.Router{
		Name: "RTR-GW", Host: "192.168.88.1", APIPort: 8728,
		APIUsername: "billing-api", IsActive: true})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	lampau := support.FormatDate(support.AddDays(support.Now(), -10))
	cust := &store.Customer{CustomerCode: "BUDI01", FullName: "Budi", PackageID: &pid,
		Status: "active", AnchorDay: intp(22), PaidUntil: &lampau,
		PPPoEUsername: strp("budi"), RouterID: &rtrID}
	cid, err := store.CreateCustomer(ctx, db, cust)
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}

	akhir := support.FormatDate(support.AddDays(support.Now(), 20))
	inv := &store.Invoice{InvoiceNumber: "INV-TEST-0001", CustomerID: cid, PackageID: &pid,
		PeriodStart: support.FormatDate(support.AddDays(support.Now(), 1)), PeriodEnd: akhir,
		BaseAmount: 150000, UniqueCode: 15, PayableAmount: 150015}
	invID, err := store.CreateInTx(db, func(tx *store.TX) (int64, error) {
		return store.InsertInvoiceTx(ctx, tx, inv)
	})
	if err != nil {
		t.Fatalf("insert invoice: %v", err)
	}

	invoices := NewInvoiceService(db, 0)
	recon := NewReconciliationService(db, invoices, NewOrderService(db))
	qfix := NewQrisFixedService(db, 1, 999, 90)

	hash, err := support.HashPassword("admin-kunci-rahasia-12")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	adminID, err := store.CreateUser(ctx, db, &store.User{Username: "admin",
		DisplayName: "Admin Uji", PasswordHash: hash, IsActive: true})
	if err != nil {
		t.Fatalf("create user admin: %v", err)
	}
	return db, invoices, recon, qfix, cid, invID, pid, adminID
}

// countJobs hitung job retry_queue per tipe (apa pun statusnya).
func countJobs(t *testing.T, db *store.DB, jobType string) int {
	t.Helper()
	var n int
	if err := db.Read.QueryRow("SELECT COUNT(*) FROM retry_queue WHERE job_type=?", jobType).Scan(&n); err != nil {
		t.Fatalf("hitung job %s: %v", jobType, err)
	}
	return n
}

// Isolir cron §14.2-4: hanya pelanggan lewat tempo+tenggang tanpa garansi yang
// diisolir (disable+kick diantrekan), run kedua tidak mengisolir ulang.
func TestIsolirDueCron(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	pkg := &store.Package{Code: "PPP20", Name: "Paket 20M", ServiceType: "pppoe",
		PriceIDR: 150000, BillingPeriodMonths: intp(1), ProfileName: "PPPoE-20M"}
	pid, _ := store.CreatePackage(ctx, db, pkg)
	pkg.ID = pid

	rtrID, err := store.CreateRouter(ctx, db, &store.Router{
		Name: "RTR-GW", Host: "192.168.88.1", APIPort: 8728,
		APIUsername: "billing-api", IsActive: true})
	if err != nil {
		t.Fatalf("create router: %v", err)
	}

	lampau := support.FormatDate(support.AddDays(support.Now(), -10))
	tenggang := support.FormatDate(support.AddDays(support.Now(), -2))
	hariIni := support.Today()
	buat := func(kode, username string, pu *string, garansi *string) int64 {
		c := &store.Customer{CustomerCode: kode, FullName: kode, PackageID: &pid,
			Status: "active", PaidUntil: pu, ServiceGuaranteedUntil: garansi,
			PPPoEUsername: strp(username), RouterID: &rtrID}
		id, err := store.CreateCustomer(ctx, db, c)
		if err != nil {
			t.Fatalf("create %s: %v", kode, err)
		}
		return id
	}
	idLewat := buat("LEWAT1", "lewat1", &lampau, nil)        // lewat tempo+tenggang
	idTengg := buat("TENGG1", "tengg1", &tenggang, nil)      // masih tenggang
	idGaransi := buat("GARAN1", "garan1", &lampau, &hariIni) // garansi aktif
	tanpaPPP := &store.Customer{CustomerCode: "NOPPP1", FullName: "NoPPP", PackageID: &pid,
		Status: "active", PaidUntil: &lampau, RouterID: &rtrID} // tanpa PPPoE username
	idNoPPP, _ := store.CreateCustomer(ctx, db, tanpaPPP)

	invoices := NewInvoiceService(db, 0)
	isolated, err := invoices.IsolirDue(ctx, 3)
	if err != nil {
		t.Fatalf("isolir: %v", err)
	}
	if isolated != 1 {
		t.Fatalf("isolated = %d, ingin 1", isolated)
	}
	c, _ := store.GetCustomer(ctx, db, idLewat)
	if c.Status != "isolated" {
		t.Fatalf("status pelanggan lewat tempo = %s, ingin isolated", c.Status)
	}
	if countJobs(t, db, JobPPPoEDisable) != 1 || countJobs(t, db, JobPPPoEKick) != 1 {
		t.Fatalf("antrean isolir salah: disable=%d kick=%d, ingin 1 dan 1",
			countJobs(t, db, JobPPPoEDisable), countJobs(t, db, JobPPPoEKick))
	}
	for _, id := range []int64{idTengg, idGaransi, idNoPPP} {
		c, _ := store.GetCustomer(ctx, db, id)
		if c.Status != "active" {
			t.Fatalf("pelanggan %s harus tetap active, dapat %s", c.CustomerCode, c.Status)
		}
	}

	// Run kedua: pelanggan sudah isolated — tidak ada isolir ulang dan tidak ada job baru.
	isolated, err = invoices.IsolirDue(ctx, 3)
	if err != nil || isolated != 0 {
		t.Fatalf("run kedua isolated = %d (err %v), ingin 0", isolated, err)
	}
	if countJobs(t, db, JobPPPoEDisable) != 1 {
		t.Fatalf("job disable dobel: %d, ingin tetap 1", countJobs(t, db, JobPPPoEDisable))
	}
}

// Alur claim pelanggan §14.6: isolir → claim nominal persis → konfirmasi admin
// melunasi 1 kali, memajukan tempo ke period_end, reaktivasi (enable+kick);
// konfirmasi kedua ditolak tanpa efek kedua.
func TestClaimKonfirmasiReaktivasi(t *testing.T) {
	ctx := context.Background()
	db, invoices, recon, _, cid, invID, _, adminID := claimFixture(t)

	// Isolir dulu: pelanggan lewat tempo.
	if n, err := invoices.IsolirDue(ctx, 3); err != nil || n != 1 {
		t.Fatalf("persiapan isolir = %d (err %v), ingin 1", n, err)
	}

	claimID, err := recon.CreateClaim(ctx, cid, invID, 150015, "10.20.0.5")
	if err != nil {
		t.Fatalf("create claim: %v", err)
	}
	m, err := store.GetManualQris(ctx, db, claimID)
	if err != nil || m.Status != "claim" {
		t.Fatalf("status claim = %v/%s, ingin claim", err, m.Status)
	}

	if err := recon.ConfirmClaim(ctx, claimID, adminID, "10.0.0.2"); err != nil {
		t.Fatalf("konfirmasi: %v", err)
	}

	invStatus := ""
	if err := db.Read.QueryRow("SELECT status FROM invoices WHERE id=?", invID).Scan(&invStatus); err != nil {
		t.Fatal(err)
	}
	if invStatus != "paid" {
		t.Fatalf("invoice = %s, ingin paid", invStatus)
	}
	c, _ := store.GetCustomer(ctx, db, cid)
	if c.Status != "active" {
		t.Fatalf("pelanggan = %s, ingin active (reaktivasi)", c.Status)
	}
	akhir := support.FormatDate(support.AddDays(support.Now(), 20))
	if c.PaidUntil == nil || *c.PaidUntil != akhir {
		t.Fatalf("paid_until = %v, ingin %s (tempo maju ke period_end)", c.PaidUntil, akhir)
	}
	if countJobs(t, db, JobPPPoEEnable) != 1 {
		t.Fatalf("job enable = %d, ingin 1 (reaktivasi)", countJobs(t, db, JobPPPoEEnable))
	}
	if countJobs(t, db, JobPPPoEKick) != 2 {
		t.Fatalf("job kick = %d, ingin 2 (isolir + release)", countJobs(t, db, JobPPPoEKick))
	}
	if audit, err := store.ListAudit(ctx, db, ActionQrisClaimConfirm, 10, 0); err != nil || len(audit) != 1 {
		t.Fatalf("audit konfirmasi = %d (err %v), ingin 1", len(audit), err)
	}

	// Konfirmasi kedua: tanpa efek — tempo tidak maju 2 kali (§4.8).
	if err := recon.ConfirmClaim(ctx, claimID, adminID, "10.0.0.2"); !errors.Is(err, ErrClaimNotPending) {
		t.Fatalf("konfirmasi kedua err = %v, ingin ErrClaimNotPending", err)
	}
	c2, _ := store.GetCustomer(ctx, db, cid)
	if c2.PaidUntil == nil || *c2.PaidUntil != akhir {
		t.Fatalf("paid_until setelah konfirmasi kedua = %v, ingin tetap %s", c2.PaidUntil, akhir)
	}
}

// Claim nominal tidak cocok masuk unmatched dan wajib bisa ditolak (§4.8:
// konfirmasi nominal salah wajib ditolak); tolak tidak melunasi, konfirmasi atas
// claim yang sudah ditolak tidak ber-efek, dan tolak kedua tidak dobel audit.
func TestClaimTolakNominalTidakCocok(t *testing.T) {
	ctx := context.Background()
	db, _, recon, _, cid, invID, _, adminID := claimFixture(t)

	claimID, err := recon.CreateClaim(ctx, cid, invID, 150000, "10.20.0.5")
	if err != nil {
		t.Fatalf("create claim salah nominal: %v", err)
	}
	m, _ := store.GetManualQris(ctx, db, claimID)
	if m.Status != "unmatched" {
		t.Fatalf("status = %s, ingin unmatched (nominal tidak persis)", m.Status)
	}
	invStatus := ""
	if err := db.Read.QueryRow("SELECT status FROM invoices WHERE id=?", invID).Scan(&invStatus); err != nil {
		t.Fatal(err)
	}
	if invStatus != "unpaid" {
		t.Fatalf("invoice = %s, ingin tetap unpaid", invStatus)
	}

	if err := recon.RejectClaim(ctx, claimID, adminID, "10.0.0.2"); err != nil {
		t.Fatalf("tolak claim unmatched: %v", err)
	}
	m, _ = store.GetManualQris(ctx, db, claimID)
	if m.Status != "rejected" {
		t.Fatalf("status setelah tolak = %s, ingin rejected", m.Status)
	}
	if audit, err := store.ListAudit(ctx, db, ActionQrisClaimReject, 10, 0); err != nil || len(audit) != 1 {
		t.Fatalf("audit tolak = %d (err %v), ingin 1", len(audit), err)
	}
	if err := recon.RejectClaim(ctx, claimID, adminID, "10.0.0.2"); !errors.Is(err, ErrClaimNotPending) {
		t.Fatalf("tolak kedua err = %v, ingin ErrClaimNotPending", err)
	}
	if err := recon.ConfirmClaim(ctx, claimID, adminID, "10.0.0.2"); !errors.Is(err, ErrClaimNotPending) {
		t.Fatalf("konfirmasi claim ditolak err = %v, ingin ErrClaimNotPending", err)
	}
	if err := db.Read.QueryRow("SELECT status FROM invoices WHERE id=?", invID).Scan(&invStatus); err != nil {
		t.Fatal(err)
	}
	if invStatus != "unpaid" {
		t.Fatalf("invoice setelah tolak = %s, ingin tetap unpaid", invStatus)
	}
}

// Assign kode tetap §12.6: kode yang diminta tapi payable-nya dipakai ditolak
// (bukan digeser diam-diam), kandidat terkecil memilih kode bebas, assign ulang
// idempotent, dan payable karantina dihormati.
func TestQrisFixedAssignTanpaTabrakan(t *testing.T) {
	ctx := context.Background()
	db, _, _, qfix, cid1, _, pid, _ := claimFixture(t)

	// Pelanggan kedua dengan base sama.
	rtrID, err := store.CreateRouter(ctx, db, &store.Router{
		Name: "RTR-GW2", Host: "192.168.88.2", APIPort: 8728,
		APIUsername: "billing-api", IsActive: true})
	if err != nil {
		t.Fatalf("create router 2: %v", err)
	}
	cust2 := &store.Customer{CustomerCode: "CITS02", FullName: "Citra", PackageID: &pid,
		Status: "active", PaidUntil: strp("2026-12-22"), PPPoEUsername: strp("citra"), RouterID: &rtrID}
	cid2, err := store.CreateCustomer(ctx, db, cust2)
	if err != nil {
		t.Fatalf("create customer 2: %v", err)
	}

	code, err := qfix.Assign(ctx, cid1, 150000, 15, false, "10.0.0.9")
	if err != nil || code != 15 {
		t.Fatalf("assign 15 = %d (err %v), ingin 15", code, err)
	}
	// Tabrakan payable 150015 ditolak, bukan digeser (§12.6-3).
	if _, err := qfix.Assign(ctx, cid2, 150000, 15, false, "10.0.0.9"); !errors.Is(err, ErrPayableCollision) {
		t.Fatalf("assign tabrakan err = %v, ingin ErrPayableCollision", err)
	}
	// Kandidat terkecil untuk cid2: kode 1 (payable 150001) karena 150015 dipakai.
	var smallest int64
	if err := db.WithTx(ctx, func(tx *store.TX) error {
		smallest, err = qfix.AssignSmallestTx(ctx, tx, cid2, 150000)
		return err
	}); err != nil || smallest != 1 {
		t.Fatalf("assign terkecil = %d (err %v), ingin 1", smallest, err)
	}
	// Idempotent: cid1 sudah punya kode aktif base sama → kode lama.
	var lagi int64
	if err := db.WithTx(ctx, func(tx *store.TX) error {
		lagi, err = qfix.AssignSmallestTx(ctx, tx, cid1, 150000)
		return err
	}); err != nil || lagi != 15 {
		t.Fatalf("assign ulang = %d (err %v), ingin 15 (idempotent)", lagi, err)
	}
	// Regenerate cid1 ke kode 20: kode lama 15 masuk karantina 90 hari.
	code, err = qfix.Assign(ctx, cid1, 150000, 20, true, "10.0.0.9")
	if err != nil || code != 20 {
		t.Fatalf("regenerate 20 = %d (err %v), ingin 20", code, err)
	}
	// Payable 150015 karantina: permintaan kode 15 oleh pelanggan lain ditolak.
	if _, err := qfix.Assign(ctx, cid2, 150000, 15, false, "10.0.0.9"); !errors.Is(err, ErrQuarantined) {
		t.Fatalf("assign masa karantina err = %v, ingin ErrQuarantined", err)
	}
}
