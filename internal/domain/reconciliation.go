// domain/reconciliation.go — rekonsiliasi umum + batch §14.10 dan antrean claim
// QRIS Modul 8 (§4.8): konfirmasi hanya nominal persis, 1 kali, dalam 1 transaksi.
package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// ReconciliationService rekonsiliasi.
type ReconciliationService struct {
	db       *store.DB
	invoices *InvoiceService
	orders   *OrderService
}

func NewReconciliationService(db *store.DB, invoices *InvoiceService, orders *OrderService) *ReconciliationService {
	return &ReconciliationService{db: db, invoices: invoices, orders: orders}
}

// ConfirmManual konfirmasi manual umum (papan rekonsiliasi): hanya jika nominal
// persis sama dengan payable kandidat dan kandidat belum lunas (§14.10).
func (s *ReconciliationService) ConfirmManual(ctx context.Context, txnID int64,
	adminID int64, ip string) error {

	txn, err := s.getTxn(ctx, txnID)
	if err != nil || txn == nil {
		return errors.New("transaksi tidak ditemukan")
	}
	if txn.Status != "mismatch" && txn.Status != "unmatched" && txn.Status != "pending" {
		return errors.New("transaksi sudah diproses")
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		switch {
		case txn.OrderID != nil && *txn.OrderID > 0:
			wh := &WebhookService{}
			if err := wh.fulfillOrderTx(ctx, tx, *txn.OrderID); err != nil {
				return err
			}
		case txn.InvoiceID != nil && *txn.InvoiceID > 0:
			inv, err := invoiceTx(ctx, tx, *txn.InvoiceID)
			if err != nil || inv == nil {
				return errors.New("invoice tidak ditemukan")
			}
			if inv.Status != "unpaid" {
				return errors.New("invoice sudah lunas — batch yang sama 2 kali tidak melunasi 2 kali")
			}
			if inv.PayableAmount != txn.Amount {
				return fmt.Errorf("nominal %d tidak persis payable %d — tidak bisa dipaksa dari papan ini", txn.Amount, inv.PayableAmount)
			}
			pe, err := support.ParseDate(inv.PeriodEnd)
			if err != nil {
				return err
			}
			if err := markPaidInvoiceTx(ctx, tx, inv.ID, inv.CustomerID, pe, 0); err != nil {
				return err
			}
			if err := reaktivasiJikaIsolirTx(ctx, tx, inv.CustomerID, ip); err != nil {
				return err
			}
		default:
			return errors.New("transaksi tanpa target kandidat")
		}
		if err := store.UpdateTxnStatusTx(ctx, tx, txn.ID, "paid", "", &txn.Amount); err != nil {
			return err
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", ActorID: adminID, Action: ActionReconConfirm,
			Entity: "payment_transaction", EntityID: txn.MerchantRef, IPAddress: ip,
		})
	})
}

func (s *ReconciliationService) getTxn(ctx context.Context, id int64) (*store.PaymentTxn, error) {
	row := s.db.Read.QueryRowContext(ctx, "SELECT "+store.TxnCols+" FROM payment_transactions WHERE id=?", id)
	return store.ScanTxn(row)
}

// BatchPreview pratinjau tempelan teks: cocok tepat 1 / ambigu / tidak cocok,
// tanpa mengubah data (§14.10).
type BatchRow struct {
	Line   int    `json:"line"`
	Amount int64  `json:"amount"`
	Date   string `json:"date"`
	Ref    string `json:"ref"`
	Result string `json:"result"` // matched | ambiguous | unmatched
	Target string `json:"target"`
}

// BatchPreview parse maksimal 200 baris format `nominal,tanggal,referensi`.
func (s *ReconciliationService) BatchPreview(ctx context.Context, text string) ([]BatchRow, error) {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > 200 {
		return nil, errors.New("batch maksimal 200 baris")
	}
	out := []BatchRow{}
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var amount int64
		var date, ref string
		parts := strings.SplitN(line, ",", 3)
		if len(parts) < 3 {
			out = append(out, BatchRow{Line: i + 1, Result: "unmatched", Ref: line})
			continue
		}
		fmt.Sscanf(parts[0], "%d", &amount)
		date = strings.TrimSpace(parts[1])
		ref = strings.TrimSpace(parts[2])
		row := BatchRow{Line: i + 1, Amount: amount, Date: date, Ref: ref}
		// Kandidat: invoice unpaid bernominal persis dan belum lunas.
		inv, err := s.findUnpaidByPayable(ctx, amount)
		if err != nil {
			return nil, err
		}
		switch {
		case len(inv) == 1:
			row.Result = "matched"
			row.Target = inv[0].InvoiceNumber
		case len(inv) > 1:
			row.Result = "ambiguous" // nominal ambigu tidak pernah auto-lunas
		default:
			row.Result = "unmatched"
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *ReconciliationService) findUnpaidByPayable(ctx context.Context, amount int64) ([]*store.Invoice, error) {
	rows, err := s.db.Read.QueryContext(ctx,
		"SELECT "+store.InvoiceCols+" FROM invoices WHERE status='unpaid' AND payable_amount=? ORDER BY period_start",
		amount)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*store.Invoice{}
	for rows.Next() {
		inv, err := store.ScanInvoice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// BatchApply terapkan: hanya baris cocok tepat 1 yang dikonfirmasi; lainnya
// menjadi unmatched. Batch yang sama 2 kali tidak melunasi 2 kali (invoice
// yang sudah paid dilewati) (§14.10).
func (s *ReconciliationService) BatchApply(ctx context.Context, text string, adminID int64, ip string) (applied int, err error) {
	preview, err := s.BatchPreview(ctx, text)
	if err != nil {
		return 0, err
	}
	for _, r := range preview {
		if r.Result != "matched" {
			continue
		}
		inv, err := s.invoiceByNumber(ctx, r.Target)
		if err != nil || inv == nil || inv.Status != "unpaid" {
			continue // sudah paid: dilewati
		}
		e := s.db.WithTx(ctx, func(tx *sql.Tx) error {
			pe, err := support.ParseDate(inv.PeriodEnd)
			if err != nil {
				return err
			}
			if err := markPaidInvoiceTx(ctx, tx, inv.ID, inv.CustomerID, pe, 0); err != nil {
				return err
			}
			if err := reaktivasiJikaIsolirTx(ctx, tx, inv.CustomerID, ip); err != nil {
				return err
			}
			return store.InsertAuditTx(ctx, tx, store.AuditEntry{
				ActorType: "admin", ActorID: adminID, Action: ActionReconBatch,
				Entity: "invoice", EntityID: inv.InvoiceNumber, IPAddress: ip,
				DetailJSON: jsonObj(map[string]any{"amount": r.Amount, "date": r.Date, "ref": r.Ref}),
			})
		})
		if e == nil {
			applied++
		}
	}
	return applied, nil
}

func (s *ReconciliationService) invoiceByNumber(ctx context.Context, number string) (*store.Invoice, error) {
	row := s.db.Read.QueryRowContext(ctx, "SELECT "+store.InvoiceCols+" FROM invoices WHERE invoice_number=?", number)
	inv, err := store.ScanInvoice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return inv, err
}

// ==== Modul 8: claim, konfirmasi, tolak, unmatched ====

// CreateClaim pelanggan klik sudah bayar: claim menunggu verifikasi.
// paid_until TIDAK berubah sebelum admin konfirmasi (§4.8, §12.5-7).
func (s *ReconciliationService) CreateClaim(ctx context.Context, customerID, invoiceID, amount int64, ip string) (int64, error) {
	var id int64
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		// Nominal tidak cocok dengan payable invoice masuk unmatched, tidak bisa konfirmasi langsung.
		status := "claim"
		inv, err := invoiceTx(ctx, tx, invoiceID)
		if err != nil {
			return err
		}
		if inv == nil {
			return errors.New("invoice tidak ditemukan")
		}
		if amount != inv.PayableAmount {
			status = "unmatched"
		}
		mid, err := store.InsertManualQrisTx(ctx, tx, &store.ManualQrisPayment{
			CustomerID: &customerID, InvoiceID: &invoiceID, Amount: amount,
			PaidAt: strPtr(support.FormatTS(support.Now())), Status: status,
		})
		if err != nil {
			return err
		}
		id = mid
		action := ActionQrisClaimCreate
		if status == "unmatched" {
			action = ActionReconConfirm
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "customer", Action: action,
			Entity: "manual_qris_payment", EntityID: fmt.Sprintf("%d", mid),
			DetailJSON: jsonObj(map[string]any{"amount": amount, "invoice": inv.InvoiceNumber}),
			IPAddress:  ip,
		})
	})
	return id, err
}

// ConfirmClaim admin konfirmasi dari riwayat BRImerchant: melunasi 1 kali,
// memajukan tempo 1 kali, antrekan reaktivasi jika isolir. Konfirmasi kedua pada
// claim yang sama tidak memajukan tempo 2 kali (§4.8).
func (s *ReconciliationService) ConfirmClaim(ctx context.Context, claimID, adminID int64, ip string) error {
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		// Kunci claim hanya jika masih 'claim'.
		ok, err := store.ConfirmClaimTx(ctx, tx, claimID, adminID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrClaimNotPending // konfirmasi kedua / claim bukan status claim: tidak ada efek
		}
		m, err := store.GetManualQrisTx(ctx, tx, claimID)
		if err != nil || m == nil {
			return errors.New("claim tidak ditemukan")
		}
		if m.InvoiceID == nil {
			return errors.New("claim tanpa invoice")
		}
		inv, err := invoiceTx(ctx, tx, *m.InvoiceID)
		if err != nil || inv == nil {
			return errors.New("invoice tidak ditemukan")
		}
		if inv.Status == "unpaid" {
			pe, err := support.ParseDate(inv.PeriodEnd)
			if err != nil {
				return err
			}
			if err := markPaidInvoiceTx(ctx, tx, inv.ID, inv.CustomerID, pe, 0); err != nil {
				return err
			}
		}
		if err := reaktivasiJikaIsolirTx(ctx, tx, inv.CustomerID, ip); err != nil {
			return err
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", ActorID: adminID, Action: ActionQrisClaimConfirm,
			Entity: "manual_qris_payment", EntityID: fmt.Sprintf("%d", claimID), IPAddress: ip,
		})
	})
}

// RejectClaim tolak claim: berlaku untuk claim nominal persis maupun claim
// nominal salah (unmatched) — konfirmasi nominal salah wajib ditolak (§4.8).
// Claim yang sudah diproses ditolak dengan error, bukan diam-diam tanpa efek.
func (s *ReconciliationService) RejectClaim(ctx context.Context, claimID, adminID int64, ip string) error {
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		ok, err := store.RejectClaimTx(ctx, tx, claimID, adminID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrClaimNotPending
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", ActorID: adminID, Action: ActionQrisClaimReject,
			Entity: "manual_qris_payment", EntityID: fmt.Sprintf("%d", claimID), IPAddress: ip,
		})
	})
}

// RecordUnmatched admin mencatat pembayaran tanpa claim sebagai unmatched (§4.8).
func (s *ReconciliationService) RecordUnmatched(ctx context.Context, amount int64,
	paidAt, reference string, adminID int64, ip string) error {

	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := store.InsertManualQrisTx(ctx, tx, &store.ManualQrisPayment{
			Amount: amount, PaidAt: strPtr(paidAt), Reference: reference, Status: "unmatched",
		}); err != nil {
			return err
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "admin", ActorID: adminID, Action: ActionReconConfirm,
			Entity: "manual_qris_payment", EntityID: reference, IPAddress: ip,
			DetailJSON: jsonObj(map[string]any{"amount": amount, "unmatched": true}),
		})
	})
}

func strPtr(s string) *string { return &s }
