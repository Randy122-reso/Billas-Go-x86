// domain/order.go — order sekali bayar (hotspot & captive) + alokasi akun persisten
// §12.4 + alokasi saldo + kode acak 101-999 anti-tabrakan (§12.6).
package domain

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// OrderService pembuatan order.
type OrderService struct {
	db *store.DB
}

func NewOrderService(db *store.DB) *OrderService { return &OrderService{db: db} }

// NewPublicToken 32 karakter hex (§13).
func NewPublicToken() (string, error) {
	b, err := support.RandomBytes(16)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CreateHotspotOrder order sekali bayar: kode acak 101-999 (jika QRIS statis unique
// code ON), payable tidak boleh tabrakan dengan payable aktif kode tetap dan order
// pending lain; maksimal 20 percobaan (§12.6).
func (s *OrderService) CreateHotspotOrder(ctx context.Context, pkg *store.Package,
	source string, uniqueCode bool, expireMinutes int) (*store.Order, int64, error) {

	token, err := NewPublicToken()
	if err != nil {
		return nil, 0, err
	}
	base := pkg.PriceIDR
	var code int64
	if uniqueCode {
		code, err = s.randomUniqueCode(ctx, base)
		if err != nil {
			return nil, 0, err
		}
	}
	order := &store.Order{
		PublicToken:   token,
		Source:        source,
		PackageID:     &pkg.ID,
		BaseAmount:    base,
		UniqueCode:    code,
		PayableAmount: base + code,
	}
	if expireMinutes > 0 {
		t := support.FormatTS(support.Now().Add(time.Duration(expireMinutes) * time.Minute))
		order.ExpiresAt = &t
	}
	var orderID int64
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		id, err := store.InsertOrderTx(ctx, tx, order)
		if err != nil {
			return err
		}
		orderID = id
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "customer", Action: ActionOrderCreate,
			Entity: "order", EntityID: token,
			DetailJSON: jsonObj(map[string]any{"package": pkg.Code, "payable": order.PayableAmount, "source": source}),
		})
	})
	if err != nil {
		return nil, 0, err
	}
	order.ID = orderID
	return order, orderID, nil
}

func (s *OrderService) randomUniqueCode(ctx context.Context, base int64) (int64, error) {
	// Ambil payable aktif sekali di luar loop, cek juga order pending di transaksi insert.
	// Order dibuat dalam transaksi tulis serial; konflik hanya dengan kode tetap aktif.
	actives, err := store.ActivePayables(ctx, s.db)
	if err != nil {
		return 0, err
	}
	for attempt := 0; attempt < 20; attempt++ {
		b, err := support.RandomBytes(2)
		if err != nil {
			return 0, err
		}
		n := int(b[0])<<8 | int(b[1])
		code := int64(101 + n%899) // 101-999
		if _, taken := actives[base+code]; !taken {
			return code, nil
		}
	}
	return 0, fmt.Errorf("gagal memilih kode acak setelah 20 percobaan; coba lagi")
}

// AllocatePersistentPayment algoritma alokasi §12.4 (normatif):
// 1. Pembayaran masuk menambah balance_idr pelanggan dalam transaksi.
// 2. Selama ada invoice unpaid tertua dan saldo cukup: lunasi (markPaid), saldo dikurangi.
// 3. Sisa cukup untuk 1 periode paket tanpa invoice unpaid: invoice prepaid lunas.
// 4. Sisa di bawah itu tetap saldo prepaid.
// 5. Setiap kredit/debit saldo menulis audit; saldo tidak pernah negatif.
func (s *OrderService) AllocatePersistentPayment(ctx context.Context, customer *store.Customer,
	paidAmount int64, pkg *store.Package, actorType string, ip string) error {

	if customer == nil || pkg == nil || pkg.BillingPeriodMonths == nil {
		return fmt.Errorf("pelanggan atau paket tidak lengkap")
	}
	months, anchor := int(*pkg.BillingPeriodMonths), anchorOf(customer)

	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		// 1. Kredit saldo.
		if err := store.AdjustBalanceTx(ctx, tx, customer.ID, paidAmount); err != nil {
			return fmt.Errorf("%w: %v", ErrBalanceNegative, err)
		}
		if err := store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: actorType, Action: ActionBalanceCredit,
			Entity: "customer", EntityID: fmt.Sprintf("%d", customer.ID),
			DetailJSON: jsonObj(map[string]any{"amount": paidAmount}), IPAddress: ip,
		}); err != nil {
			return err
		}

		// 2. Lunasi invoice unpaid tertua selama saldo cukup.
		for {
			c2, err := customerTx(ctx, tx, customer.ID)
			if err != nil {
				return err
			}
			if c2.BalanceIDR <= 0 {
				break
			}
			inv, err := store.OldestUnpaidInvoiceTx(ctx, tx, customer.ID)
			if err != nil {
				return err
			}
			if inv == nil || inv.PayableAmount > c2.BalanceIDR {
				break
			}
			pe, err := support.ParseDate(inv.PeriodEnd)
			if err != nil {
				return err
			}
			if err := markPaidInvoiceTx(ctx, tx, inv.ID, customer.ID, pe, 0); err != nil {
				return err
			}
			if err := store.AdjustBalanceTx(ctx, tx, customer.ID, -inv.PayableAmount); err != nil {
				return err
			}
			if err := store.InsertAuditTx(ctx, tx, store.AuditEntry{
				ActorType: actorType, Action: ActionBalanceDebit,
				Entity: "invoice", EntityID: inv.InvoiceNumber,
				DetailJSON: jsonObj(map[string]any{"amount": inv.PayableAmount}), IPAddress: ip,
			}); err != nil {
				return err
			}
			if err := reaktivasiJikaIsolirTx(ctx, tx, customer.ID, ip); err != nil {
				return err
			}
		}

		// 3. Sisa cukup untuk 1 periode dan tidak ada invoice unpaid: invoice prepaid lunas.
		c3, err := customerTx(ctx, tx, customer.ID)
		if err != nil {
			return err
		}
		hasUnpaid, err := store.HasUnpaidInvoiceTx(ctx, tx, customer.ID)
		if err != nil {
			return err
		}
		if !hasUnpaid && c3.BalanceIDR >= pkg.PriceIDR {
			var start, end time.Time
			if c3.PaidUntil != nil {
				if pu, err := support.ParseDate(*c3.PaidUntil); err == nil {
					start, end = NextPeriod(pu, months, anchor)
				}
			}
			if start.IsZero() {
				start, end = FirstPeriod(support.Now(), months, anchor)
			}
			inv := &store.Invoice{
				CustomerID:    customer.ID,
				PackageID:     &pkg.ID,
				PeriodStart:   support.FormatDate(start),
				PeriodEnd:     support.FormatDate(end),
				BaseAmount:    pkg.PriceIDR,
				PayableAmount: pkg.PriceIDR,
			}
			inv.InvoiceNumber = GenerateInvoiceNumber(support.Now())
			id, err := store.InsertInvoiceTx(ctx, tx, inv)
			if err != nil {
				return err
			}
			pe, _ := support.ParseDate(inv.PeriodEnd)
			if err := markPaidInvoiceTx(ctx, tx, id, customer.ID, pe, 0); err != nil {
				return err
			}
			if err := store.AdjustBalanceTx(ctx, tx, customer.ID, -pkg.PriceIDR); err != nil {
				return err
			}
			if err := store.InsertAuditTx(ctx, tx, store.AuditEntry{
				ActorType: actorType, Action: ActionBalanceDebit,
				Entity: "invoice", EntityID: inv.InvoiceNumber,
				DetailJSON: jsonObj(map[string]any{"prepaid": true, "amount": pkg.PriceIDR}), IPAddress: ip,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
