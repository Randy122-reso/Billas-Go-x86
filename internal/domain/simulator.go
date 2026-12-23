// domain/simulator.go — Webhook Simulator Modul 6 (admin-only, flag default OFF):
// dispatch masuk pipeline webhook yang sama, bukan jalur pintas (§4.6).
// Mode sign menghasilkan signature asli per provider sehingga lulus verifikasi;
// mode bypass memakai header X-Billas-Simulated: 1 dan hanya jalan saat flag ON.
package domain

import (
	"context"
	"crypto/hmac"
	"crypto/md5" //nolint:gosec // bentuk signature duitku lama
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

// SimulatorService Modul 6.
type SimulatorService struct {
	db    *store.DB
	wh    *WebhookService
	mode  string
	creds gateway.Deps
}

func NewSimulatorService(db *store.DB, wh *WebhookService, mode string, creds gateway.Deps) *SimulatorService {
	return &SimulatorService{db: db, wh: wh, mode: mode, creds: creds}
}

// SimulateRequest form Modul 6.
type SimulateRequest struct {
	Provider   string `json:"provider"`
	Mode       string `json:"mode"` // sign | bypass
	TargetRef  string `json:"targetRef"`
	PaidAmount int64  `json:"paidAmount"`
	Status     string `json:"status"`
}

// Simulate membangun webhook sintetis lalu memanggil pipeline yang sama dengan
// penanda simulated; tidak ada jalur lunas sendiri (§14.7).
func (s *SimulatorService) Simulate(ctx context.Context, adminID int64, req SimulateRequest, ip string) (string, error) {
	if s.wh.Provider(req.Provider) == nil {
		return "", fmt.Errorf("provider %q tidak dikenal", req.Provider)
	}
	if req.Status == "" {
		req.Status = "paid"
	}
	if req.Mode == "" {
		req.Mode = s.mode
	}
	var payload []byte
	var headers = http.Header{}
	headers.Set("Content-Type", "application/json")

	reference := fmt.Sprintf("SIM-%d", time.Now().UnixNano())
	switch req.Provider {
	case "tripay":
		payload, _ = json.Marshal(map[string]any{
			"merchant_ref": req.TargetRef, "reference": reference,
			"status": "PAID", "total_amount": req.PaidAmount,
		})
		if req.Mode == "sign" {
			m := hmac.New(sha256.New, []byte(s.creds.TripayPrivateKey))
			m.Write(payload)
			headers.Set("X-Callback-Signature", hex.EncodeToString(m.Sum(nil)))
		} else {
			headers.Set("X-Billas-Simulated", "1")
		}
	case "midtrans":
		orderID := req.TargetRef
		statusCode := "200"
		gross := fmt.Sprintf("%d.00", req.PaidAmount)
		h := sha512.Sum512([]byte(orderID + statusCode + gross + s.creds.MidtransServerKey))
		sig := hex.EncodeToString(h[:])
		payload, _ = json.Marshal(map[string]any{
			"order_id": orderID, "status_code": statusCode, "gross_amount": gross,
			"transaction_status": "settlement", "transaction_id": reference,
			"signature_key": sig,
		})
		if req.Mode == "bypass" {
			headers.Set("X-Billas-Simulated", "1")
		}
	case "xendit":
		payload, _ = json.Marshal(map[string]any{
			"external_id": req.TargetRef, "id": reference,
			"status": "PAID", "paid_amount": req.PaidAmount,
		})
		if req.Mode == "sign" {
			headers.Set("x-callback-token", s.creds.XenditWebhookToken)
		} else {
			headers.Set("X-Billas-Simulated", "1")
		}
	case "duitku":
		amount := fmt.Sprintf("%d", req.PaidAmount)
		m := md5.Sum([]byte(s.creds.DuitkuMerchantCode + amount + req.TargetRef + s.creds.DuitkuAPIKey))
		payload, _ = json.Marshal(map[string]any{
			"merchantCode": s.creds.DuitkuMerchantCode, "amount": amount,
			"merchantOrderId": req.TargetRef, "reference": reference,
			"resultCode": "00", "signature": hex.EncodeToString(m[:]),
		})
		if req.Mode == "bypass" {
			headers.Set("X-Billas-Simulated", "1")
		}
	default:
		return "", fmt.Errorf("provider %s tidak punya simulator", req.Provider)
	}

	// Dispatch masuk pipeline webhook yang sama dengan penanda simulated.
	res, err := s.wh.Handle(ctx, req.Provider, headers, payload, true)
	result := "unknown"
	if res != nil {
		result = res.Status
	}
	// Riwayat run tersimpan dengan signature di-mask (§4.6); signature penuh
	// tidak pernah disimpan.
	signatureMasked := "<none>"
	if v := headers.Get("X-Callback-Signature"); v != "" {
		signatureMasked = maskSignature(v)
	} else if v := headers.Get("x-callback-token"); v != "" {
		signatureMasked = maskSignature(v)
	} else if req.Mode == "bypass" {
		signatureMasked = "bypass"
	}
	_, _ = store.InsertSimulatorRun(ctx, s.db, adminID, req.Provider, req.Mode,
		req.TargetRef, signatureMasked, result)
	_ = store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "admin", ActorID: adminID, Action: ActionSimulatorDispatch,
		Entity: "simulator_run", DetailJSON: jsonObj(map[string]any{
			"provider": req.Provider, "mode": req.Mode, "result": result}),
		IPAddress: ip,
	})
	if err != nil {
		return result, err
	}
	return result, nil
}

func maskSignature(sig string) string {
	if len(sig) <= 8 {
		return "****"
	}
	return sig[:4] + "****" + sig[len(sig)-4:]
}

var _ = strings.TrimSpace
