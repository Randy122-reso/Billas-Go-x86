// Implementasi 5 provider §12.2. Detail field mengikuti dokumentasi provider
// saat implementasi nyata; yang dikunci: verifikasi signature constant-time,
// HMAC/SHA512/MD5 sesuai provider, dan qris_static tanpa webhook.
package gateway

import (
        "bytes"
        "context"
        "crypto/hmac"
        "crypto/md5"
        "crypto/sha256"
        "crypto/sha512"
        "crypto/subtle"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "strconv"
        "strings"
        "time"
)

// httpClient timeout outbound gateway 15 detik (§16).
var httpClient = &http.Client{Timeout: 15 * time.Second}

// ==== Tripay ====

// Tripay HMAC-SHA256 raw body dengan private key, header X-Callback-Signature (§12.2).
type Tripay struct {
        APIKey       string
        PrivateKey   string
        MerchantCode string
        Mode         string
}

func (t *Tripay) Name() string { return "tripay" }

func (t *Tripay) CreateTransaction(ctx context.Context, req CreateTxRequest) (CreateTxResult, error) {
        body, _ := json.Marshal(map[string]any{
                "method":        "QRIS",
                "merchant_ref":  req.MerchantRef,
                "amount":        req.Amount,
                "customer_name": req.CustomerName,
                "description":   req.Description,
                "callback_url":  req.CallbackURL,
        })
        httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, providerBaseURL("tripay", t.Mode)+"/merchant/create-transaction", bytes.NewReader(body))
        if err != nil {
                return CreateTxResult{}, err
        }
        httpReq.Header.Set("Authorization", "Bearer "+t.APIKey)
        httpReq.Header.Set("Content-Type", "application/json")
        return postJSON(httpReq, "data.reference", "data.pay_url", "data.qr_url")
}

func (t *Tripay) VerifyWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error) {
        sig := headers.Get("X-Callback-Signature")
        m := hmac.New(sha256.New, []byte(t.PrivateKey))
        m.Write(rawBody)
        want := hex.EncodeToString(m.Sum(nil))
        if subtle.ConstantTimeCompare([]byte(sig), []byte(want)) != 1 {
                return WebhookEvent{}, fmt.Errorf("signature webhook tripay tidak valid")
        }
        var payload struct {
                MerchantRef string `json:"merchant_ref"`
                Status      string `json:"status"`
                Reference   string `json:"reference"`
                TotalAmount int64  `json:"total_amount"`
        }
        if err := json.Unmarshal(rawBody, &payload); err != nil {
                return WebhookEvent{}, err
        }
        st := "paid"
        if strings.EqualFold(payload.Status, "UNPAID") || strings.EqualFold(payload.Status, "PENDING") {
                st = "pending"
        } else if strings.EqualFold(payload.Status, "EXPIRED") {
                st = "expired"
        } else if strings.EqualFold(payload.Status, "FAILED") {
                st = "failed"
        }
        return WebhookEvent{
                MerchantRef: payload.MerchantRef, ProviderRef: payload.Reference,
                PaidAmount: payload.TotalAmount, Status: st,
                EventKey: "tripay:" + payload.Reference + ":" + payload.Status,
        }, nil
}

func (t *Tripay) CreatePersistentAccount(ctx context.Context, req CreateAccountRequest) (AccountResult, error) {
        return AccountResult{}, ErrNotSupported
}

func (t *Tripay) CreateQrisUnique(ctx context.Context, req CreateQrisRequest) (QrisResult, error) {
        return QrisResult{}, ErrNotSupported
}

// ==== Midtrans ====

// Midtrans SHA512 dari order_id + status_code + gross_amount + server key (§12.2).
type Midtrans struct {
        ServerKey       string
        ClientKey       string
        SignatureSecret string
        Mode            string
}

func (m *Midtrans) Name() string { return "midtrans" }

func (m *Midtrans) secret() string {
        if m.SignatureSecret != "" {
                return m.SignatureSecret // signature secret key menang bila keduanya terisi (§10)
        }
        return m.ServerKey
}

func (m *Midtrans) CreateTransaction(ctx context.Context, req CreateTxRequest) (CreateTxResult, error) {
        body, _ := json.Marshal(map[string]any{
                "transaction_details": map[string]any{
                        "order_id": req.MerchantRef, "gross_amount": req.Amount,
                },
                "customer_details": map[string]any{"first_name": req.CustomerName},
                "callbacks":        map[string]any{"finish": req.SuccessURL},
        })
        httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
                providerBaseURL("midtrans", m.Mode)+"/"+req.MerchantRef+"/snap", bytes.NewReader(body))
        if err != nil {
                return CreateTxResult{}, err
        }
        httpReq.SetBasicAuth(m.ServerKey, "")
        httpReq.Header.Set("Content-Type", "application/json")
        return postJSON(httpReq, "transaction_id", "redirect_url", "qr_string")
}

func (m *Midtrans) VerifyWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error) {
        var payload struct {
                OrderID       string `json:"order_id"`
                StatusCode    string `json:"status_code"`
                GrossAmount   string `json:"gross_amount"`
                Status        string `json:"transaction_status"`
                Signature     string `json:"signature_key"`
                TransactionID string `json:"transaction_id"`
        }
        if err := json.Unmarshal(rawBody, &payload); err != nil {
                return WebhookEvent{}, err
        }
        h := sha512.Sum512([]byte(payload.OrderID + payload.StatusCode + payload.GrossAmount + m.secret()))
        want := hex.EncodeToString(h[:])
        if subtle.ConstantTimeCompare([]byte(payload.Signature), []byte(want)) != 1 {
                return WebhookEvent{}, fmt.Errorf("signature webhook midtrans tidak valid")
        }
        amount, _ := strconv.ParseInt(strings.Split(payload.GrossAmount, ".")[0], 10, 64)
        st := "paid"
        switch strings.ToLower(payload.Status) {
        case "settlement", "capture":
                st = "paid"
        case "pending":
                st = "pending"
        case "expire":
                st = "expired"
        case "deny", "cancel", "failure":
                st = "failed"
        }
        return WebhookEvent{
                MerchantRef: payload.OrderID, ProviderRef: payload.TransactionID,
                PaidAmount: amount, Status: st,
                EventKey: "midtrans:" + payload.TransactionID + ":" + payload.Status,
        }, nil
}

func (m *Midtrans) CreatePersistentAccount(ctx context.Context, req CreateAccountRequest) (AccountResult, error) {
        // Akun persisten midtrans: referensi akun deterministik per pelanggan.
        return AccountResult{AccountRef: "MT-PERSISTENT-" + req.CustomerCode}, nil
}

func (m *Midtrans) CreateQrisUnique(ctx context.Context, req CreateQrisRequest) (QrisResult, error) {
        return QrisResult{QrisRef: "MT-QRIS-" + req.CustomerCode}, nil
}

// ==== Xendit ====

// Xendit token callback header x-callback-token dibandingkan constant-time (§12.2).
type Xendit struct {
        SecretKey    string
        WebhookToken string
        Mode         string
}

func (x *Xendit) Name() string { return "xendit" }

func (x *Xendit) CreateTransaction(ctx context.Context, req CreateTxRequest) (CreateTxResult, error) {
        body, _ := json.Marshal(map[string]any{
                "external_id":          req.MerchantRef,
                "amount":               req.Amount,
                "payer_email":          "customer@example.id",
                "description":          req.Description,
                "success_redirect_url": req.SuccessURL,
        })
        httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, providerBaseURL("xendit", x.Mode)+"/v2/invoices", bytes.NewReader(body))
        if err != nil {
                return CreateTxResult{}, err
        }
        httpReq.SetBasicAuth(x.SecretKey, "")
        httpReq.Header.Set("Content-Type", "application/json")
        return postJSON(httpReq, "id", "invoice_url", "")
}

func (x *Xendit) VerifyWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error) {
        token := headers.Get("x-callback-token")
        if subtle.ConstantTimeCompare([]byte(token), []byte(x.WebhookToken)) != 1 {
                return WebhookEvent{}, fmt.Errorf("callback token xendit tidak valid")
        }
        var payload struct {
                ExternalID string `json:"external_id"`
                ID         string `json:"id"`
                Status     string `json:"status"`
                PaidAmount int64  `json:"paid_amount"`
        }
        if err := json.Unmarshal(rawBody, &payload); err != nil {
                return WebhookEvent{}, err
        }
        st := "paid"
        switch strings.ToLower(payload.Status) {
        case "paid", "settled":
                st = "paid"
        case "pending", "created":
                st = "pending"
        case "expired":
                st = "expired"
        case "failed", "cancelled":
                st = "failed"
        }
        return WebhookEvent{
                MerchantRef: payload.ExternalID, ProviderRef: payload.ID,
                PaidAmount: payload.PaidAmount, Status: st,
                EventKey: "xendit:" + payload.ID + ":" + payload.Status,
        }, nil
}

func (x *Xendit) CreatePersistentAccount(ctx context.Context, req CreateAccountRequest) (AccountResult, error) {
        return AccountResult{AccountRef: "XD-PERSISTENT-" + req.CustomerCode}, nil
}

func (x *Xendit) CreateQrisUnique(ctx context.Context, req CreateQrisRequest) (QrisResult, error) {
        return QrisResult{QrisRef: "XD-QRIS-" + req.CustomerCode}, nil
}

// ==== Duitku ====

// Duitku MD5 atau SHA256 sesuai mode provider dari merchantCode, amount,
// merchantRef, apiKey (§12.2).
type Duitku struct {
        MerchantCode string
        APIKey       string
        Mode         string
}

func (d *Duitku) Name() string { return "duitku" }

func (d *Duitku) CreateTransaction(ctx context.Context, req CreateTxRequest) (CreateTxResult, error) {
        sig256 := sha256hex(d.MerchantCode + req.MerchantRef + strconv.FormatInt(req.Amount, 10) + d.APIKey)
        body, _ := json.Marshal(map[string]any{
                "merchantCode":    d.MerchantCode,
                "paymentAmount":   req.Amount,
                "paymentMethod":   "QC",
                "merchantOrderId": req.MerchantRef,
                "productDetails":  req.Description,
                "callbackUrl":     req.CallbackURL,
                "signature":       sig256,
        })
        httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, providerBaseURL("duitku", d.Mode)+"/merchant/createinvoice", bytes.NewReader(body))
        if err != nil {
                return CreateTxResult{}, err
        }
        httpReq.Header.Set("Content-Type", "application/json")
        return postJSON(httpReq, "reference", "paymentUrl", "")
}

func (d *Duitku) VerifyWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error) {
        var payload struct {
                MerchantCode    string `json:"merchantCode"`
                Amount          string `json:"amount"`
                MerchantOrderID string `json:"merchantOrderId"`
                Reference       string `json:"reference"`
                ResultCode      string `json:"resultCode"`
                Signature       string `json:"signature"`
        }
        if err := json.Unmarshal(rawBody, &payload); err != nil {
                return WebhookEvent{}, err
        }
        // MD5 dari merchantCode+amount+merchantOrderId+apiKey (bentuk lama).
        wantMD5 := md5hex(d.MerchantCode + payload.Amount + payload.MerchantOrderID + d.APIKey)
        // SHA256 bentuk baru.
        wantSHA := sha256hex(d.MerchantCode + payload.MerchantOrderID + payload.Amount + d.APIKey)
        if subtle.ConstantTimeCompare([]byte(payload.Signature), []byte(wantMD5)) != 1 &&
                subtle.ConstantTimeCompare([]byte(payload.Signature), []byte(wantSHA)) != 1 {
                return WebhookEvent{}, fmt.Errorf("signature webhook duitku tidak valid")
        }
        st := "pending"
        if payload.ResultCode == "00" {
                st = "paid"
        }
        amount, _ := strconv.ParseInt(payload.Amount, 10, 64)
        return WebhookEvent{
                MerchantRef: payload.MerchantOrderID, ProviderRef: payload.Reference,
                PaidAmount: amount, Status: st,
                EventKey: "duitku:" + payload.Reference + ":" + payload.ResultCode,
        }, nil
}

func (d *Duitku) CreatePersistentAccount(ctx context.Context, req CreateAccountRequest) (AccountResult, error) {
        return AccountResult{AccountRef: "DK-PERSISTENT-" + req.CustomerCode}, nil
}

func (d *Duitku) CreateQrisUnique(ctx context.Context, req CreateQrisRequest) (QrisResult, error) {
        return QrisResult{QrisRef: "DK-QRIS-" + req.CustomerCode}, nil
}

// ==== helpers ====

func sha256hex(s string) string {
        h := sha256.Sum256([]byte(s))
        return hex.EncodeToString(h[:])
}

func md5hex(s string) string {
        h := md5.Sum([]byte(s))
        return hex.EncodeToString(h[:])
}

// postJSON helper panggilan API gateway: kembalikan field response terpakai.
func postJSON(req *http.Request, refField, urlField, qrField string) (CreateTxResult, error) {
        req.Header.Set("Content-Type", "application/json")
        resp, err := httpClient.Do(req)
        if err != nil {
                return CreateTxResult{}, fmt.Errorf("gateway request gagal: %w", err)
        }
        defer resp.Body.Close()
        raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
        if err != nil {
                return CreateTxResult{}, err
        }
        var generic map[string]any
        if err := json.Unmarshal(raw, &generic); err != nil {
                return CreateTxResult{}, fmt.Errorf("response gateway tidak valid: %w", err)
        }
        out := CreateTxResult{}
        if v, ok := generic[refField].(string); ok {
                out.ProviderRef = v
        }
        if v, ok := generic[urlField].(string); ok {
                out.PaymentURL = v
        }
        if v, ok := generic[qrField].(string); ok {
                out.QRString = v
        }
        return out, nil
}
