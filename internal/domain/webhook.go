// domain/webhook.go — pipeline webhook multi-provider §14.5: raw body dulu,
// signature constant-time sebelum parse bisnis, idempotency (provider, event_key),
// nominal dibandingkan persis, event dobel tidak memberi efek dobel.
package domain

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// WebhookResult hasil pipeline untuk handler.
type WebhookResult struct {
	Status     string // ok | duplicate | mismatch | unmatched
	Detail     string
	OrderID    int64
	VoucherURL string
}

// WebhookService pipeline tunggal: handler publik dan simulator masuk di sini.
type WebhookService struct {
	db            *store.DB
	providers     map[string]Provider
	invoices      *InvoiceService
	vouchers      *VoucherService
	orders        *OrderService
	guaranteeDays int
}

func NewWebhookService(db *store.DB, providers map[string]Provider,
	invoices *InvoiceService, vouchers *VoucherService, orders *OrderService, guaranteeDays int) *WebhookService {
	return &WebhookService{db: db, providers: providers, invoices: invoices,
		vouchers: vouchers, orders: orders, guaranteeDays: guaranteeDays}
}

// Providers map provider terdaftar.
func (s *WebhookService) Providers() map[string]Provider { return s.providers }

// Provider webhook satu provider.
func (s *WebhookService) Provider(name string) Provider { return s.providers[name] }

// Handle menjalankan pipeline penuh untuk 1 event terverifikasi.
// simulated=true menandai event dari Webhook Simulator (modul 6) — tetap pipeline
// yang sama, tanpa jalur pintas (§4.6).
func (s *WebhookService) Handle(ctx context.Context, provider string, headers http.Header,
	rawBody []byte, simulated bool) (*WebhookResult, error) {

	p := s.providers[provider]
	if p == nil {
		return nil, ErrUnknownReference
	}
	// 1-2. Signature diverifikasi per provider sebelum parse bisnis.
	event, err := p.VerifyWebhook(headers, rawBody)
	if err != nil {
		return nil, err
	}
	if event.MerchantRef == "" {
		return &WebhookResult{Status: "unmatched", Detail: "merchant_ref kosong"}, nil
	}

	var result *WebhookResult
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		// 3. Insert webhook_events dengan kunci (provider, event_key); tabrakan = dobel.
		we := &store.WebhookEvent{
			Provider:    provider,
			EventKey:    event.EventKey,
			MerchantRef: event.MerchantRef,
			Amount:      &event.PaidAmount,
			Status:      "received",
			RawBodyHash: support.SHA256Hex(rawBody),
		}
		if simulated {
			we.Status = "simulated"
		}
		id, dup, err := store.InsertWebhookEventTx(ctx, tx, we)
		if err != nil {
			return err
		}
		if dup {
			result = &WebhookResult{Status: "duplicate", Detail: "event dobel: efek bisnis 1 kali"}
			return nil
		}

		// 4. Cocokkan merchant_ref.
		txn, err := store.TxnByMerchantRefTx(ctx, tx, event.MerchantRef)
		if err != nil {
			return err
		}
		if txn == nil {
			// Referensi tidak dikenal masuk unmatched, bukan auto-lunas.
			if err := store.UpdateWebhookEventStatusTx(ctx, tx, id, "unmatched"); err != nil {
				return err
			}
			result = &WebhookResult{Status: "unmatched", Detail: "merchant_ref tidak dikenal"}
			return nil
		}
		// Nominal dibandingkan persis; beda masuk mismatch, tidak auto-lunas (§12.5-6).
		if event.PaidAmount != txn.Amount {
			if err := store.UpdateWebhookEventStatusTx(ctx, tx, id, "mismatch"); err != nil {
				return err
			}
			if err := store.UpdateTxnStatusTx(ctx, tx, txn.ID, "mismatch", event.ProviderRef, &event.PaidAmount); err != nil {
				return err
			}
			result = &WebhookResult{Status: "mismatch",
				Detail: fmt.Sprintf("nominal webhook %d tidak cocok dengan payable %d", event.PaidAmount, txn.Amount)}
			return nil
		}

		// 5. Nominal cocok: satu dari buat voucher order / markPaid invoice / alokasi akun.
		switch {
		case txn.OrderID != nil && *txn.OrderID > 0:
			if err := s.fulfillOrderTx(ctx, tx, *txn.OrderID); err != nil {
				return err
			}
			result = &WebhookResult{Status: "ok", OrderID: *txn.OrderID}
		case txn.InvoiceID != nil && *txn.InvoiceID > 0:
			inv, err := invoiceTx(ctx, tx, *txn.InvoiceID)
			if err != nil {
				return err
			}
			if inv == nil {
				return ErrUnknownReference
			}
			pe, err := support.ParseDate(inv.PeriodEnd)
			if err != nil {
				return err
			}
			if err := markPaidInvoiceTx(ctx, tx, inv.ID, inv.CustomerID, pe, s.guaranteeDays); err != nil {
				return err
			}
			if err := reaktivasiJikaIsolirTx(ctx, tx, inv.CustomerID, ""); err != nil {
				return err
			}
			if err := store.UpdateWebhookEventStatusTx(ctx, tx, id, "processed"); err != nil {
				return err
			}
			result = &WebhookResult{Status: "ok"}
		case txn.CustomerID != nil && *txn.CustomerID > 0:
			c, err := customerTx(ctx, tx, *txn.CustomerID)
			if err != nil || c == nil {
				return ErrUnknownReference
			}
			// Alokasi akun persisten §12.4 lewat saldo dalam transaksi yang sama.
			if err := store.AdjustBalanceTx(ctx, tx, c.ID, event.PaidAmount); err != nil {
				return err
			}
			if err := store.InsertAuditTx(ctx, tx, store.AuditEntry{
				ActorType: "provider", Action: ActionBalanceCredit,
				Entity: "customer", EntityID: fmt.Sprintf("%d", c.ID),
				DetailJSON: jsonObj(map[string]any{"amount": event.PaidAmount, "provider": provider}),
			}); err != nil {
				return err
			}
			if err := store.UpdateWebhookEventStatusTx(ctx, tx, id, "processed"); err != nil {
				return err
			}
			result = &WebhookResult{Status: "ok"}
		default:
			if err := store.UpdateWebhookEventStatusTx(ctx, tx, id, "unmatched"); err != nil {
				return err
			}
			result = &WebhookResult{Status: "unmatched", Detail: "transaksi tanpa target order/invoice/akun"}
		}
		return nil
	})
	return result, err
}

// fulfillOrderTx melunasi order dan membuat voucher idempotent + antrekan push
// hotspot user, semua dalam transaksi yang sama (§14.1-3, §14.5-5).
func (s *WebhookService) fulfillOrderTx(ctx context.Context, tx *sql.Tx, orderID int64) error {
	order, err := orderByIDTx(ctx, tx, orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return ErrUnknownReference
	}
	if order.Status == "paid" {
		return nil // idempotent: efek bisnis 1 kali
	}
	if order.Status == "expired" {
		// Pembayaran untuk order yang sudah expire masuk unmatched, bukan auto-lunas (§4.1).
		return ErrOrderExpired
	}
	if err := store.UpdateOrderStatusTx(ctx, tx, order.ID, "paid"); err != nil {
		return err
	}
	if err := store.InsertAuditTx(ctx, tx, store.AuditEntry{
		ActorType: "system", Action: ActionOrderPaid,
		Entity: "order", EntityID: order.PublicToken,
	}); err != nil {
		return err
	}
	// Voucher idempotent per order.
	pkg := (*store.Package)(nil)
	if order.PackageID != nil {
		p, err := packageTx(ctx, tx, *order.PackageID)
		if err != nil {
			return err
		}
		pkg = p
	}
	profile := ""
	if pkg != nil {
		profile = pkg.ProfileName
	}
	username, password, err := generateForOrder(order.Source)
	if err != nil {
		return err
	}
	expiresAt := support.Now()
	if pkg != nil && pkg.DurationDays != nil {
		expiresAt = expiresAt.Add(time.Duration(*pkg.DurationDays) * 24 * time.Hour)
	} else {
		expiresAt = expiresAt.Add(24 * time.Hour)
	}
	enc, err := support.EncryptAESGCM(encryptionKeyRef(), fmt.Sprintf("%d:%s", order.ID, password))
	if err != nil {
		return err
	}
	if _, err := store.InsertVoucherTx(ctx, tx, &store.Voucher{
		OrderID: order.ID, Username: username, PasswordEnc: enc,
		ProfileName: profile, Source: order.Source,
		ExpiresAt: support.FormatTS(expiresAt),
	}); err != nil {
		return err
	}
	if err := store.InsertAuditTx(ctx, tx, store.AuditEntry{
		ActorType: "system", Action: ActionVoucherCreate,
		Entity: "voucher", EntityID: username,
		DetailJSON: jsonObj(map[string]any{"order_id": order.ID, "source": order.Source}),
	}); err != nil {
		return err
	}
	// Push hotspot user ke MikroTik: async via retry_queue dalam transaksi yang sama.
	if pkg != nil && pkg.DurationDays != nil {
		routers, err := store.ListRoutersTx(ctx, tx)
		if err != nil {
			return err
		}
		limitUptime := ""
		if pkg.DurationDays != nil {
			limitUptime = fmt.Sprintf("%dd", *pkg.DurationDays)
		}
		for _, r := range routers {
			if r.IsActive {
				if err := store.EnqueueRetryTx(ctx, tx, JobHotspotCreate, r.ID, jsonObj(map[string]any{
					"username": username, "password": password, "profile": profile,
					"limit_uptime": limitUptime, "comment": fmt.Sprintf("order:%s", order.PublicToken),
				}), 0); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func generateForOrder(source string) (string, string, error) {
	if source == "captive_portal" {
		return GenerateCaptiveCredentials(8)
	}
	return GenerateHotspotCredentials()
}

func orderByIDTx(ctx context.Context, tx *sql.Tx, id int64) (*store.Order, error) {
	row := tx.QueryRowContext(ctx, "SELECT "+store.OrderCols+" FROM orders WHERE id=?", id)
	return store.ScanOrder(row)
}

func invoiceTx(ctx context.Context, tx *sql.Tx, id int64) (*store.Invoice, error) {
	row := tx.QueryRowContext(ctx, "SELECT "+store.InvoiceCols+" FROM invoices WHERE id=?", id)
	return store.ScanInvoice(row)
}

func packageTx(ctx context.Context, tx *sql.Tx, id int64) (*store.Package, error) {
	row := tx.QueryRowContext(ctx, "SELECT "+store.PackageCols+" FROM packages WHERE id=?", id)
	return store.ScanPackage(row)
}
