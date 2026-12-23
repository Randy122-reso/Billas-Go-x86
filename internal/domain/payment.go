// domain/payment.go — pilih gateway dari fallback chain §10 dan buat transaksi
// gateway tercatat di payment_transactions.
package domain

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// Alias interface gateway agar domain dan handler memakai satu tipe.
type (
	Provider             = gateway.Provider
	CreateTxRequest      = gateway.CreateTxRequest
	CreateTxResult       = gateway.CreateTxResult
	WebhookEvent         = gateway.WebhookEvent
	CreateAccountRequest = gateway.CreateAccountRequest
	AccountResult        = gateway.AccountResult
	CreateQrisRequest    = gateway.CreateQrisRequest
	QrisResult           = gateway.QrisResult
)

// PaymentService pemilihan gateway + pembuatan transaksi.
type PaymentService struct {
	db        *store.DB
	providers map[string]Provider
	defaultGW string
	fallback  []string
	appURL    string
}

func NewPaymentService(db *store.DB, providers map[string]Provider, defaultGW string, fallback []string, appURL string) *PaymentService {
	return &PaymentService{db: db, providers: providers, defaultGW: defaultGW, fallback: fallback, appURL: appURL}
}

// Providers map provider aktif.
func (s *PaymentService) Providers() map[string]Provider { return s.providers }

// Provider nama provider aktif.
func (s *PaymentService) Provider(name string) Provider { return s.providers[name] }

// pickGateway memilih gateway: pilihan eksplisit tidak fallback diam-diam (§10).
// Tanpa pilihan eksplisit, default dulu lalu chain; provider tanpa kemampuan/secret dilewati.
func (s *PaymentService) pickGateway(explicit string, skip map[string]bool) (string, Provider) {
	if explicit != "" {
		return explicit, s.providers[explicit]
	}
	chain := append([]string{s.defaultGW}, s.fallback...)
	for _, name := range chain {
		if skip[name] {
			continue
		}
		if p, ok := s.providers[name]; ok && p != nil {
			return name, p
		}
	}
	return "", nil
}

// CreateTransactionForOrder membuat order + transaksi gateway dalam 1 transaksi (§14.1-1).
func (s *PaymentService) CreateTransactionForOrder(ctx context.Context, order *store.Order,
	customerName string, explicitProvider string) (provider string, txnID int64, result gateway.CreateTxResult, err error) {

	provider, p := s.pickGateway(explicitProvider, nil)
	if p == nil {
		return "", 0, result, fmt.Errorf("tidak ada gateway terkonfigurasi")
	}
	req := CreateTxRequest{
		MerchantRef:  GenerateMerchantRef(),
		Amount:       order.PayableAmount,
		CustomerName: customerName,
		Description:  "Order " + order.PublicToken[:12],
		CallbackURL:  s.appURL + "/api/webhook/" + provider,
		SuccessURL:   s.appURL + "/voucher/" + order.PublicToken,
	}
	result, err = p.CreateTransaction(ctx, req)
	if err != nil {
		return provider, 0, result, err
	}
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		t := &store.PaymentTxn{
			Provider: provider, MerchantRef: req.MerchantRef,
			OrderID: &order.ID, Amount: order.PayableAmount,
			PaymentURL: result.PaymentURL, QRString: result.QRString,
		}
		if result.ExpiresAt != "" {
			t.ExpiresAt = &result.ExpiresAt
		} else {
			e := support.FormatTS(support.Now().Add(15 * time.Minute))
			t.ExpiresAt = &e
		}
		id, err := store.InsertPaymentTxnTx(ctx, tx, t)
		if err != nil {
			return err
		}
		txnID = id
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "customer", Action: ActionOrderCreate,
			Entity: "payment_transaction", EntityID: req.MerchantRef,
			DetailJSON: jsonObj(map[string]any{"order_id": order.ID, "provider": provider, "amount": order.PayableAmount}),
		})
	})
	return provider, txnID, result, err
}

// CreateTransactionForInvoice transaksi pembayaran invoice (portal pelanggan §14.2).
func (s *PaymentService) CreateTransactionForInvoice(ctx context.Context, invoice *store.Invoice,
	payable int64, qrString string, customerName string, explicitProvider string) (provider string, txnID int64, result gateway.CreateTxResult, err error) {

	provider, p := s.pickGateway(explicitProvider, nil)
	if p == nil {
		return "", 0, gateway.CreateTxResult{}, fmt.Errorf("tidak ada gateway terkonfigurasi")
	}
	req := CreateTxRequest{
		MerchantRef:  GenerateMerchantRef(),
		Amount:       payable,
		CustomerName: customerName,
		Description:  "Invoice " + invoice.InvoiceNumber,
		CallbackURL:  s.appURL + "/api/webhook/" + provider,
		SuccessURL:   s.appURL + "/portal/payment-status/" + fmt.Sprintf("%d", invoice.ID),
		QRString:     qrString,
	}
	result, err = p.CreateTransaction(ctx, req)
	if err != nil {
		return provider, 0, gateway.CreateTxResult{}, err
	}
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		t := &store.PaymentTxn{
			Provider: provider, MerchantRef: req.MerchantRef,
			InvoiceID: &invoice.ID, CustomerID: &invoice.CustomerID,
			Amount: payable, QRString: result.QRString, PaymentURL: result.PaymentURL,
		}
		if result.ExpiresAt != "" {
			t.ExpiresAt = &result.ExpiresAt
		}
		id, err := store.InsertPaymentTxnTx(ctx, tx, t)
		if err != nil {
			return err
		}
		txnID = id
		return store.InsertAuditTx(ctx, tx, store.AuditEntry{
			ActorType: "customer", Action: ActionOrderCreate,
			Entity: "payment_transaction", EntityID: req.MerchantRef,
			DetailJSON: jsonObj(map[string]any{"invoice_id": invoice.ID, "provider": provider, "amount": payable}),
		})
	})
	return provider, txnID, result, err
}
