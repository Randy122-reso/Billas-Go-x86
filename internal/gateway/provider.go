// Package gateway — abstraction payment gateway §12.1 dan verifikasi signature
// per provider §12.2. Yang dikunci dokumen: raw body dibaca lebih dulu, signature
// diverifikasi constant-time sebelum parse bisnis, nominal dibandingkan persis,
// dan event dobel tidak memberi efek dobel.
package gateway

import (
        "context"
        "errors"
        "net/http"
)

// ErrNotSupported provider tidak mendukung kemampuan tertentu (§12.1).
var ErrNotSupported = errors.New("provider tidak mendukung kemampuan ini")

// CreateTxRequest permintaan transaksi (§12.1).
type CreateTxRequest struct {
        MerchantRef  string
        Amount       int64
        CustomerName string
        Description  string
        CallbackURL  string
        SuccessURL   string
        QRString     string // untuk qris_static: payload nominal terkunci
}

// CreateTxResult hasil transaksi.
type CreateTxResult struct {
        PaymentURL  string
        QRString    string
        ProviderRef string
        ExpiresAt   string
}

// WebhookEvent event ternormalisasi (§12.1).
type WebhookEvent struct {
        MerchantRef string
        ProviderRef string
        PaidAmount  int64
        Status      string // paid | pending | expired | failed
        EventKey    string
}

// CreateAccountRequest akun persisten (Modul 2).
type CreateAccountRequest struct {
        CustomerID   int64
        CustomerCode string
        FullName     string
}

// AccountResult akun persisten.
type AccountResult struct {
        AccountRef string
}

// CreateQrisRequest QRIS unik (Modul 4).
type CreateQrisRequest struct {
        CustomerID   int64
        Amount       int64
        CustomerCode string
}

// QrisResult QRIS unik.
type QrisResult struct {
        QrisRef  string
        QRString string
}

// Provider interface resmi §12.1 — kontrak tidak boleh bergeser.
type Provider interface {
        Name() string
        CreateTransaction(ctx context.Context, req CreateTxRequest) (CreateTxResult, error)
        VerifyWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error)
        CreatePersistentAccount(ctx context.Context, req CreateAccountRequest) (AccountResult, error)
        CreateQrisUnique(ctx context.Context, req CreateQrisRequest) (QrisResult, error)
}

// BaseURLFor base URL per provider dan mode — dipakai juga API tester.
func BaseURLFor(name, mode string) string {
        return providerBaseURL(name, mode)
}

// providerBaseURL per provider dan mode sandbox/production.
func providerBaseURL(name, mode string) string {
        switch name {
        case "tripay":
                if mode == "production" {
                        return "https://tripay.co.id/api"
                }
                return "https://tripay.co.id/api-sandbox"
        case "midtrans":
                if mode == "production" {
                        return "https://api.midtrans.com/v2"
                }
                return "https://api.sandbox.midtrans.com/v2"
        case "xendit":
                return "https://api.xendit.co"
        case "duitku":
                if mode == "production" {
                        return "https://passport.duitku.com/webapi"
                }
                return "https://sandbox.duitku.com/webapi"
        }
        return ""
}
