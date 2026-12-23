// domain/captive.go — session token captive portal format §16.3:
// base64url(payload JSON) + "." + base64url(HMAC-SHA256) tanpa padding.
package domain

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// CaptivePayload isi token captive.
type CaptivePayload struct {
	RouterID int64  `json:"router_id"`
	SSID     string `json:"ssid"`
	MAC      string `json:"mac"`
	IP       string `json:"ip"`
	Exp      int64  `json:"exp"`
	Nonce    string `json:"nonce"`
}

// CaptiveService mengelola token dan session captive.
type CaptiveService struct {
	db           *store.DB
	secret       []byte
	allowedSSIDs map[string]bool
	ttl          int
}

func NewCaptiveService(db *store.DB, sessionSecret string, allowedSSIDs []string, ttlSec int) *CaptiveService {
	allow := map[string]bool{}
	for _, s := range allowedSSIDs {
		allow[s] = true
	}
	if ttlSec <= 0 {
		ttlSec = 1800
	}
	return &CaptiveService{db: db, secret: []byte(sessionSecret), allowedSSIDs: allow, ttl: ttlSec}
}

// IssueToken membuat session captive baru dan mengembalikan token HMAC (§16.3).
func (s *CaptiveService) IssueToken(ctx context.Context, routerID int64, ssid, mac, ip string) (string, error) {
	if !s.allowedSSIDs[ssid] {
		return "", ErrSSIDNotAllowed
	}
	nonce, err := support.RandomBytes(8)
	if err != nil {
		return "", err
	}
	pl := CaptivePayload{
		RouterID: routerID,
		SSID:     ssid,
		MAC:      mac,
		IP:       ip,
		Exp:      support.Now().Add(time.Duration(s.ttl) * time.Second).Unix(),
		Nonce:    fmt.Sprintf("%x", nonce),
	}
	raw, err := json.Marshal(pl)
	if err != nil {
		return "", err
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(raw)
	sig := support.HMACSHA256Hex(s.secret, []byte(payloadB64))
	token := payloadB64 + "." + base64.RawURLEncoding.EncodeToString([]byte(sig))

	_, err = store.CreateCaptiveSession(ctx, s.db, &store.CaptiveSession{
		RouterID:  &routerID,
		SSID:      ssid,
		ClientIP:  ip,
		ClientMAC: mac,
		TokenHash: support.SHA256Hex([]byte(token)),
		ExpiresAt: support.FormatTS(support.Now().Add(time.Duration(s.ttl) * time.Second)),
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// Validate memverifikasi token: signature constant-time, exp, baris session masih
// pending/ordered, dan SSID di WIFI_ALLOWED_SSIDS (§16.3).
func (s *CaptiveService) Validate(ctx context.Context, token string) (*store.CaptiveSession, *CaptivePayload, error) {
	if token == "" {
		return nil, nil, errEmptyToken
	}
	// Signature rusak
	var payloadB64, sigB64 string
	for i := len(token) - 1; i >= 0; i-- {
		if token[i] == '.' {
			payloadB64, sigB64 = token[:i], token[i+1:]
			break
		}
	}
	if payloadB64 == "" || sigB64 == "" {
		return nil, nil, ErrSessionExpired
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, nil, ErrSessionExpired
	}
	want := support.HMACSHA256Hex(s.secret, []byte(payloadB64))
	if !support.ConstantTimeEqual(string(sig), want) {
		return nil, nil, ErrSessionExpired
	}
	raw, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return nil, nil, ErrSessionExpired
	}
	var pl CaptivePayload
	if err := json.Unmarshal(raw, &pl); err != nil {
		return nil, nil, ErrSessionExpired
	}
	// Token kedaluwarsa
	if support.Now().Unix() > pl.Exp {
		return nil, nil, ErrSessionExpired
	}
	// SSID tidak diizinkan
	if !s.allowedSSIDs[pl.SSID] {
		return nil, nil, ErrSSIDNotAllowed
	}
	// Baris session masih pending/ordered
	sess, err := store.CaptiveSessionByTokenHash(ctx, s.db, support.SHA256Hex([]byte(token)))
	if err != nil {
		return nil, nil, err
	}
	if sess == nil || (sess.Status != "pending" && sess.Status != "ordered") {
		return nil, nil, ErrSessionExpired
	}
	if sess.ExpiresAt <= support.FormatTS(support.Now()) {
		return nil, nil, ErrSessionExpired
	}
	return sess, &pl, nil
}

// ExpireDue cron captive_sessions: session pending/ordered lewat TTL menjadi expired (§14.6).
func (s *CaptiveService) ExpireDue(ctx context.Context) (int64, error) {
	return store.ExpireDueCaptiveSessions(ctx, s.db)
}

var errEmptyToken = errors.New("token kosong")
