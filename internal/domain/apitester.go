// domain/apitester.go — Gateway API Tester Modul 7 (admin-only, flag default OFF,
// SSRF-safe dari konstruksi §4.7): URL dibangun dari base config + whitelist path,
// host tidak pernah dari input; redirect tidak diikuti; secret di-mask sebelum simpan.
package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

// APITesterService Modul 7.
type APITesterService struct {
	db        *store.DB
	creds     gateway.Deps
	baseURLs  map[string]string // per provider dan mode
	whitelist map[string][]string
	methods   map[string]bool
	timeout   time.Duration
	maxBody   int64
}

func NewAPITesterService(db *store.DB, creds gateway.Deps, mode string,
	methods []string, timeoutSec int, maxBody int64) *APITesterService {

	base := map[string]string{
		"tripay":   gateway.BaseURLFor("tripay", creds.TripayMode),
		"midtrans": gateway.BaseURLFor("midtrans", creds.MidtransMode),
		"xendit":   gateway.BaseURLFor("xendit", creds.XenditMode),
		"duitku":   gateway.BaseURLFor("duitku", creds.DuitkuMode),
	}
	_ = mode
	allow := map[string]bool{}
	for _, m := range methods {
		allow[m] = true
	}
	return &APITesterService{
		db: db, creds: creds, baseURLs: base,
		whitelist: map[string][]string{
			"tripay":   {"/api/merchant/", "/api/payment/"},
			"midtrans": {"/v2/"},
			"xendit":   {"/v2/invoices", "/v2/qr_codes", "/v3/"},
			"duitku":   {"/api/"},
		},
		methods: allow, timeout: time.Duration(timeoutSec) * time.Second, maxBody: maxBody,
	}
}

// SendRequest form Modul 7.
type SendRequest struct {
	Provider string `json:"provider"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Body     string `json:"body"`
}

// Send menjalankan request SSRF-safe dan menyimpan run ter-mask (§14.8).
func (s *APITesterService) Send(ctx context.Context, adminID int64, req SendRequest, ip string) (status string, respMasked string, err error) {
	// qris_static tidak punya API tester dan wajib ditolak dengan pesan jelas (§4.7).
	if req.Provider == "qris_static" {
		return "", "", errors.New("provider qris_static tidak punya API tester")
	}
	base, ok := s.baseURLs[req.Provider]
	if !ok || base == "" {
		return "", "", fmt.Errorf("provider %q tidak terkonfigurasi untuk API tester", req.Provider)
	}
	if !s.methods[req.Method] {
		return "", "", fmt.Errorf("method %q tidak di whitelist", req.Method)
	}
	// URL absolut dari input ditolak sebelum request dibuat (§4.7, §14.8).
	path := req.Path
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") ||
		strings.HasPrefix(path, "//") || strings.Contains(path, "://") {
		return "", "", errors.New("URL absolut ditolak: hanya path dalam whitelist")
	}
	allowed := false
	for _, prefix := range s.whitelist[req.Provider] {
		if strings.HasPrefix(path, prefix) {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", "", fmt.Errorf("path %q tidak masuk whitelist provider %s", path, req.Provider)
	}
	// Host tidak pernah dari input pengguna: URL dibangun dari base config.
	url := strings.TrimSuffix(base, "/") + path
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, url, strings.NewReader(req.Body))
	if err != nil {
		return "", "", err
	}
	// Kredensial header per provider.
	switch req.Provider {
	case "tripay":
		httpReq.Header.Set("Authorization", "Bearer "+s.creds.TripayAPIKey)
	case "midtrans":
		httpReq.SetBasicAuth(s.creds.MidtransServerKey, "")
	case "xendit":
		httpReq.SetBasicAuth(s.creds.XenditSecretKey, "")
	case "duitku":
		httpReq.Header.Set("Content-Type", "application/json")
	}
	// HTTP client khusus API tester: redirect ditolak (tidak diikuti).
	client := &http.Client{
		Timeout: s.timeout,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			return errors.New("redirect tidak diikuti (SSRF-safe)")
		},
	}
	httpResp, err := client.Do(httpReq)
	if err != nil {
		// Jalur error juga wajib menyimpan run ter-mask (§4.7): body dan
		// header tidak pernah tersimpan mentah, apa pun hasil request.
		s.recordRun(ctx, adminID, req, nil, s.maskFor(req.Provider, req.Body, httpReq.Header), err.Error())
		return "", err.Error(), err
	}
	defer httpResp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(httpResp.Body, s.maxBody))
	reqMasked := s.maskFor(req.Provider, req.Body, httpReq.Header)
	respMasked = s.maskJSON(string(raw))
	statusCode := httpResp.StatusCode
	s.recordRun(ctx, s.resolveAdmin(adminID), req, &statusCode, reqMasked, respMasked)
	_ = store.InsertAudit(ctx, s.db, store.AuditEntry{
		ActorType: "admin", ActorID: adminID, Action: ActionAPITesterSend,
		Entity: "api_tester_run", DetailJSON: jsonObj(map[string]any{
			"provider": req.Provider, "method": req.Method, "path": path, "status": statusCode}),
		IPAddress: ip,
	})
	return fmt.Sprintf("%d", statusCode), respMasked, nil
}

func (s *APITesterService) resolveAdmin(id int64) int64 { return id }

// maskFor menyembunyikan secret di request sebelum disimpan — masking di titik
// simpan, bukan hanya di titik tampil (§5-5).
func (s *APITesterService) maskFor(provider, body string, headers http.Header) string {
	out := ""
	if body != "" && json.Valid([]byte(body)) {
		out = s.maskJSON(body)
	} else {
		out = body
	}
	for _, h := range []string{"Authorization", "X-Api-Key", "x-callback-token"} {
		if v := headers.Get(h); v != "" {
			out += "\n" + h + ": <masked>"
		}
	}
	return strings.TrimSpace(out)
}

func (s *APITesterService) maskJSON(in string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(in), &m); err != nil {
		if len(in) > 512 {
			return in[:512] + "…"
		}
		return in
	}
	sensitive := map[string]bool{
		"server_key": true, "api_key": true, "private_key": true,
		"secret_key": true, "signature": true, "signature_key": true,
		"authorization": true, "token": true, "callback_token": true,
	}
	maskKeys(m, sensitive)
	out, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(out)
}

func maskKeys(m map[string]any, sensitive map[string]bool) {
	for k, v := range m {
		if sensitive[strings.ToLower(k)] {
			m[k] = "<masked>"
			continue
		}
		// Secret bisa berada di dalam array of object (respons provider
		// sering bersarang begitu) — telusuri juga (§4.7).
		if arr, ok := v.([]any); ok {
			for _, item := range arr {
				if sub, ok := item.(map[string]any); ok {
					maskKeys(sub, sensitive)
				}
			}
			continue
		}
		if sub, ok := v.(map[string]any); ok {
			maskKeys(sub, sensitive)
		}
	}
}

func (s *APITesterService) recordRun(ctx context.Context, adminID int64, req SendRequest,
	statusCode *int, reqMasked, respMasked string) {

	_, _ = store.InsertAPITesterRun(ctx, s.db, adminID, req.Provider, req.Method,
		req.Path, statusCode, reqMasked, respMasked)
}
