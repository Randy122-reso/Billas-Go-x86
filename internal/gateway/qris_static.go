// qris_static.go — provider QRIS statis Modul 8: QR nominal terkunci dari payload
// merchant asli, tanpa webhook (rekonsiliasi manual BRImerchant §12.2).
package gateway

import (
        "context"
        "net/http"

        "github.com/Randy122-reso/Billas-Go-x86/internal/qris"
)

// QRISStatic provider QRIS statis.
type QRISStatic struct {
        Payload string
}

func (q *QRISStatic) Name() string { return "qris_static" }

// CreateTransaction mengembalikan QR nominal terkunci via qris.WithAmount.
func (q *QRISStatic) CreateTransaction(ctx context.Context, req CreateTxRequest) (CreateTxResult, error) {
        if q.Payload == "" {
                return CreateTxResult{}, ErrNotSupported
        }
        payload := q.Payload
        if req.Amount > 0 {
                out, err := qris.WithAmount(q.Payload, req.Amount)
                if err != nil {
                        return CreateTxResult{}, err
                }
                payload = out
        }
        return CreateTxResult{QRString: payload}, nil
}

// VerifyWebhook QRIS statis tidak punya webhook — rekonsiliasi manual.
func (q *QRISStatic) VerifyWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error) {
        return WebhookEvent{}, ErrNotSupported
}

func (q *QRISStatic) CreatePersistentAccount(ctx context.Context, req CreateAccountRequest) (AccountResult, error) {
        return AccountResult{}, ErrNotSupported
}

func (q *QRISStatic) CreateQrisUnique(ctx context.Context, req CreateQrisRequest) (QrisResult, error) {
        return QrisResult{}, ErrNotSupported
}
