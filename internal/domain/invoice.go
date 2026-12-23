// domain/invoice.go — algoritma periode, paid_until, dan garansi (§12.3 normatif)
// plus markPaid monoton dan isolir. Semua perhitungan periode ada di 1 fungsi
// murni yang ditest dengan tabel kasus (§4.3).
package domain

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// invoiceIssueWindowDays jendela terbit invoice: invoice berikutnya diterbitkan
// ketika paid_until tinggal <= 7 hari. Keputusan implementasi v1.1.0 (dicatat Changelog).
const invoiceIssueWindowDays = 7

// NextPaidUntil menghitung paid_until berikutnya dari paid_until lama:
// bulan = bulan(paid_until lama) + months, hari = anchor di-clamp ke akhir bulan.
// Fungsi murni — anchor 22, 29, 30, 31, Februari kabisat dan bukan ditest tabel kasus.
// Contoh normatif: anchor 22, paid_until 22 Des 2026 -> paid_until berikut 22 Jan 2027.
// Anchor 31, paid_until 31 Jan -> 28 Feb (bukan kabisat), lalu 31 Mar (anchor kembali).
func NextPaidUntil(prev time.Time, months int, anchorDay int) time.Time {
	if months < 1 {
		months = 1
	}
	if anchorDay < 1 || anchorDay > 31 {
		anchorDay = int(prev.Day())
	}
	y, m := prev.Year(), int(prev.Month())
	total := (y*12 + (m - 1)) + months
	y2, m2 := total/12, total%12+1
	last := support.LastDayOfMonth(y2, time.Month(m2))
	day := anchorDay
	if day > last {
		day = last
	}
	return time.Date(y2, time.Month(m2), day, 0, 0, 0, 0, support.Loc)
}

// NextPeriod periode invoice berikutnya (§12.3-1,2): start = paid_until lama + 1 hari,
// end = NextPaidUntil. Bayar telat lewat tenggang yang sudah isolir menggeser anchor
// ke tanggal bayar (§12.3-5) — caller mengganti anchor di situ.
func NextPeriod(paidUntil time.Time, months, anchorDay int) (time.Time, time.Time) {
	start := support.AddDays(support.DateOnly(paidUntil), 1)
	end := NextPaidUntil(paidUntil, months, anchorDay)
	if !end.After(support.DateOnly(paidUntil)) {
		end = NextPaidUntil(paidUntil, months+1, anchorDay)
	}
	return start, end
}

// FirstPeriod periode pertama pelanggan baru: mulai tanggal aktivasi,
// paid_until = clamp anchor pada bulan aktivasi + months.
func FirstPeriod(activation time.Time, months, anchorDay int) (time.Time, time.Time) {
	anchor := anchorDay
	if anchor < 1 || anchor > 31 {
		anchor = int(activation.Day())
	}
	end := NextPaidUntil(support.AddDays(support.DateOnly(activation), -1), months, anchor)
	if !end.After(support.DateOnly(activation)) {
		end = NextPaidUntil(support.DateOnly(activation), months, anchor)
	}
	return support.DateOnly(activation), end
}

// markPaidInvoiceTx melunasi invoice dan memajukan tempo dalam query update yang sama:
// paid_until = MAX(paid_until_lama, period_end), garansi = MAX(garansi_lama,
// paid_until_baru + guaranteeDays) (§12.3-6,7). Monoton di query, bukan hanya di kode.
func markPaidInvoiceTx(ctx context.Context, tx *sql.Tx, invoiceID, customerID int64,
	periodEnd time.Time, guaranteeDays int) error {

	now := support.FormatTS(support.Now())
	periodEndStr := support.FormatDate(periodEnd)
	res, err := tx.ExecContext(ctx, `
                UPDATE invoices SET status='paid', paid_amount=payable_amount, paid_at=?, updated_at=?
                WHERE id=? AND status='unpaid'`,
		now, now, invoiceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInvoiceNotUnpaid // konfirmasi kedua tidak memajukan tempo 2 kali
	}
	_, err = tx.ExecContext(ctx, `
                UPDATE customers SET
                        paid_until = MAX(COALESCE(paid_until, ''), ?),
                        service_guaranteed_until = MAX(
                                COALESCE(service_guaranteed_until, ''),
                                date(MAX(COALESCE(paid_until, ''), ?), '+' || CAST(? AS INTEGER) || ' days')
                        ),
                        updated_at = ?
                WHERE id = ?`,
		periodEndStr, periodEndStr, guaranteeDays, now, customerID)
	return err
}

// InvoiceService logika invoice dan isolir.
type InvoiceService struct {
	db            *store.DB
	guaranteeDays int
}

func NewInvoiceService(db *store.DB, guaranteeDays int) *InvoiceService {
	return &InvoiceService{db: db, guaranteeDays: guaranteeDays}
}

// MarkInvoicePaid melunasi invoice dalam 1 transaksi bersama audit dan reaktivasi.
func (s *InvoiceService) MarkInvoicePaid(ctx context.Context, invoice *store.Invoice,
	actorType string, actorID int64, detail string, ip string) error {

	periodEnd, err := support.ParseDate(invoice.PeriodEnd)
	if err != nil {
		return fmt.Errorf("period_end invoice invalid: %w", err)
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := markPaidInvoiceTx(ctx, tx, invoice.ID, invoice.CustomerID, periodEnd, s.guaranteeDays); err != nil {
			return err
		}
		if err := reaktivasiJikaIsolirTx(ctx, tx, invoice.CustomerID, ip); err != nil {
			return err
		}
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: actorType, ActorID: actorID, Action: ActionInvoiceMarkPaid,
			Entity: "invoice", EntityID: fmt.Sprintf("%d", invoice.ID),
			DetailJSON: detail, IPAddress: ip,
		})
	})
}

// IsolirDue cron isolir (§14.2-4, §12.5-2): nonaktifkan PPP secret pelanggan lewat
// tempo dan tenggang, kecuali garansi aktif, lalu kick sesi aktif.
// paid_until inklusif: pelanggan berhak layanan sampai akhir tanggal itu.
func (s *InvoiceService) IsolirDue(ctx context.Context, graceDays int) (isolated int, err error) {
	today := support.Today()
	now := support.Now()
	customers, err := store.ListCustomers(ctx, s.db, "", 1000, 0)
	if err != nil {
		return 0, err
	}
	for _, c := range customers {
		if c.Status == "stopped" || c.PPPoEUsername == nil || c.PaidUntil == nil {
			continue
		}
		// Garansi aktif wajib skip walaupun invoice terlihat unpaid (§4.4, §12.5-2).
		if c.ServiceGuaranteedUntil != nil && *c.ServiceGuaranteedUntil >= today {
			continue
		}
		pu, err := support.ParseDate(*c.PaidUntil)
		if err != nil {
			continue
		}
		graceEnd := support.AddDays(pu, graceDays)
		if !now.After(graceEnd.AddDate(0, 0, 1)) && c.Status == "active" {
			continue // masih dalam tenggang atau sebelum paid_until (inklusif)
		}
		if c.Status != "isolated" {
			if err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
				if err := store.UpdateCustomerStatusTx(ctx, tx, c.ID, "isolated"); err != nil {
					return err
				}
				if err := enqueueIsolirJobsTx(ctx, tx, c); err != nil {
					return err
				}
				return store.InsertAuditTx(ctx, tx, store.AuditEntry{
					ActorType: "system", Action: ActionIsolirApply,
					Entity: "customer", EntityID: fmt.Sprintf("%d", c.ID),
					DetailJSON: jsonObj(map[string]any{"paid_until": *c.PaidUntil, "today": today}),
				})
			}); err != nil {
				return isolated, err
			}
			isolated++
		}
	}
	return isolated, nil
}

// reaktivasiJikaIsolirTx pelanggan sedang isolir dan bayar: antrekan enable + kick,
// audit isolir.release (§14.2-3).
func reaktivasiJikaIsolirTx(ctx context.Context, tx *sql.Tx, customerID int64, ip string) error {
	c, err := customerTx(ctx, tx, customerID)
	if err != nil || c == nil {
		return err
	}
	if c.Status != "isolated" {
		return nil
	}
	if err := store.UpdateCustomerStatusTx(ctx, tx, customerID, "active"); err != nil {
		return err
	}
	if c.PPPoEUsername != nil && c.RouterID != nil {
		if err := store.EnqueueRetryTx(ctx, tx, JobPPPoEEnable, *c.RouterID,
			jsonObj(map[string]any{"username": *c.PPPoEUsername}), 0); err != nil {
			return err
		}
		if err := store.EnqueueRetryTx(ctx, tx, JobPPPoEKick, *c.RouterID,
			jsonObj(map[string]any{"username": *c.PPPoEUsername}), 0); err != nil {
			return err
		}
	}
	return store.InsertAuditTx(ctx, tx, store.AuditEntry{
		ActorType: "system", Action: ActionIsolirRelease,
		Entity: "customer", EntityID: fmt.Sprintf("%d", customerID), IPAddress: ip,
	})
}

func customerTx(ctx context.Context, tx *sql.Tx, id int64) (*store.Customer, error) {
	row := tx.QueryRowContext(ctx, "SELECT "+store.CustomerCols+" FROM customers WHERE id=?", id)
	return store.ScanCustomer(row)
}

func enqueueIsolirJobsTx(ctx context.Context, tx *sql.Tx, c *store.Customer) error {
	if c.PPPoEUsername == nil || c.RouterID == nil {
		return nil
	}
	if err := store.EnqueueRetryTx(ctx, tx, JobPPPoEDisable, *c.RouterID,
		jsonObj(map[string]any{"username": *c.PPPoEUsername}), 0); err != nil {
		return err
	}
	return store.EnqueueRetryTx(ctx, tx, JobPPPoEKick, *c.RouterID,
		jsonObj(map[string]any{"username": *c.PPPoEUsername}), 0)
}

// IssueDueInvoices cron invoices (§14.2-1): terbitkan invoice periode berikutnya
// untuk pelanggan aktif yang paid_until-nya masuk jendela terbit, jika tidak ada
// invoice unpaid. QR pakai kode tetap Modul 8 bila ada.
func (s *InvoiceService) IssueDueInvoices(ctx context.Context, qrisFixedEnabled bool,
	assignFixedCode func(ctx context.Context, tx *sql.Tx, customerID int64, base int64) (int64, error)) (int, error) {

	today := support.Now()
	count := 0
	customers, err := store.ListCustomers(ctx, s.db, "active", 1000, 0)
	if err != nil {
		return 0, err
	}
	for _, c := range customers {
		if c.PPPoEUsername == nil || c.PackageID == nil || c.PaidUntil == nil {
			continue
		}
		pu, err := support.ParseDate(*c.PaidUntil)
		if err != nil {
			continue
		}
		// Jendela terbit: paid_until tinggal <= 7 hari.
		if pu.After(support.AddDays(today, invoiceIssueWindowDays)) {
			continue
		}
		pkg, err := store.GetPackage(ctx, s.db, *c.PackageID)
		if err != nil || pkg == nil || pkg.BillingPeriodMonths == nil {
			continue
		}
		created, err := store.CreateInTx(s.db, func(tx *sql.Tx) (bool, error) {
			hasUnpaid, err := store.HasUnpaidInvoiceTx(ctx, tx, c.ID)
			if err != nil || hasUnpaid {
				return false, err
			}
			months, anchor := int(*pkg.BillingPeriodMonths), anchorOf(c)
			start, end := NextPeriod(pu, months, anchor)
			inv := &store.Invoice{
				CustomerID:    c.ID,
				PackageID:     c.PackageID,
				PeriodStart:   support.FormatDate(start),
				PeriodEnd:     support.FormatDate(end),
				BaseAmount:    pkg.PriceIDR,
				PayableAmount: pkg.PriceIDR,
			}
			inv.InvoiceNumber = GenerateInvoiceNumber(today)
			// Kode tetap Modul 8: payable = base + kode tetap, QR nominal terkunci.
			if qrisFixedEnabled && assignFixedCode != nil {
				if code, err := assignFixedCode(ctx, tx, c.ID, pkg.PriceIDR); err == nil && code > 0 {
					inv.UniqueCode = code
					inv.PayableAmount = pkg.PriceIDR + code
				}
			}
			if _, err := store.InsertInvoiceTx(ctx, tx, inv); err != nil {
				return false, err
			}
			return true, store.InsertAuditTx(ctx, tx, store.AuditEntry{
				ActorType: "system", Action: ActionInvoiceCreate,
				Entity: "invoice", EntityID: inv.InvoiceNumber,
				DetailJSON: jsonObj(map[string]any{"customer": c.CustomerCode, "payable": inv.PayableAmount}),
			})
		})
		if err != nil {
			return count, err
		}
		if created {
			count++
		}
	}
	return count, nil
}

func anchorOf(c *store.Customer) int {
	if c.AnchorDay != nil && *c.AnchorDay >= 1 && *c.AnchorDay <= 31 {
		return int(*c.AnchorDay)
	}
	if c.PaidUntil != nil {
		if pu, err := support.ParseDate(*c.PaidUntil); err == nil {
			return pu.Day()
		}
	}
	return support.Now().Day()
}

// GenerateInvoiceNumber format INV-<YYYYMMDD>-<4 digit urut per hari> (§13).
// Generate dalam transaksi dengan retry jika tabrakan unik (InsertInvoiceTx).
func GenerateInvoiceNumber(now time.Time) string {
	return fmt.Sprintf("INV-%s-%04d", now.Format("20060102"), seqOfDay(now))
}

var (
	invoiceSeqMu sync.Mutex
	invoiceSeq   int64
)

func seqOfDay(now time.Time) int64 {
	invoiceSeqMu.Lock()
	defer invoiceSeqMu.Unlock()
	invoiceSeq++
	if invoiceSeq > 9999 {
		invoiceSeq = 1
	}
	return invoiceSeq
}

// ExpireDueInvoices cron invoice_expire: invoice unpaid lewat due menjadi expired.
func (s *InvoiceService) ExpireDueInvoices(ctx context.Context) (int64, error) {
	res, err := s.db.Write.ExecContext(ctx, `
                UPDATE invoices SET status='expired', updated_at=?
                WHERE status='unpaid' AND due_at IS NOT NULL AND due_at <= ?`,
		support.FormatTS(support.Now()), support.FormatTS(support.Now()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
