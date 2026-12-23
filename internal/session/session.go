// Package session — store SQLite tabel sessions; cookie hanya membawa token acak,
// database menyimpan SHA-256 hex token (§16). Rotate token + CSRF setelah login.
package session

import (
        "context"
        "crypto/subtle"
        "errors"
        "net/http"
        "strings"
        "time"

        "github.com/Randy122-reso/Billas-Go-x86/internal/store"
        "github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// CookieName kontrak §16.
const CookieName = "billas_session"

// CSRFCookieName cookie CSRF terpisah membawa token mentah; database menyimpan hash.
const CSRFCookieName = "billas_csrf"

// TTL sesi 24 jam (§16).
const TTL = 24 * time.Hour

// Manager sesi admin dan pelanggan.
type Manager struct {
        db *store.DB
}

func NewManager(db *store.DB) *Manager { return &Manager{db: db} }

// Current hasil resolusi sesi request.
type Current struct {
        ID        int64
        UserType  string // admin | customer
        UserID    int64
        CSRFHash  string
        ExpiresAt time.Time
}

// HashToken SHA-256 hex dari token cookie.
func HashToken(token string) string { return support.SHA256Hex([]byte(token)) }

// Create sesi baru untuk user; mengembalikan ID, token mentah, dan csrf hash.
func (m *Manager) Create(ctx context.Context, userType string, userID int64) (id int64, token string, csrfHash string, err error) {
        token, err = support.RandomToken()
        if err != nil {
                return 0, "", "", err
        }
        csrfToken, err := support.RandomToken()
        if err != nil {
                return 0, "", "", err
        }
        csrfHash = HashToken(csrfToken)
        exp := support.FormatTS(support.Now().Add(TTL))
        id, err = store.CreateSession(ctx, m.db, HashToken(token), csrfHash, userType, userID, exp)
        if err != nil {
                return 0, "", "", err
        }
        return id, token, csrfHash, nil
}

// Resolve membaca cookie dan memuat sesi valid.
func (m *Manager) Resolve(ctx context.Context, r *http.Request) (*Current, error) {
        c, err := r.Cookie(CookieName)
        if err != nil || c.Value == "" {
                return nil, nil
        }
        s, err := store.SessionByTokenHash(ctx, m.db, HashToken(c.Value))
        if err != nil || s == nil {
                return nil, err
        }
        exp, err := support.ParseTS(s.ExpiresAt)
        if err != nil || support.Now().After(exp) {
                _ = store.DeleteSession(ctx, m.db, s.ID)
                return nil, nil
        }
        // Touch last_seen (fire and forget).
        _ = store.TouchSession(ctx, m.db, s.ID)
        return &Current{ID: s.ID, UserType: s.UserType, UserID: s.UserID,
                CSRFHash: s.CSRFHash, ExpiresAt: exp}, nil
}

// Rotate setelah login: token lama diganti agar session fixation tidak berlaku (§16).
// Mengembalikan token sesi mentah dan token CSRF mentah (cookie terpisah).
func (m *Manager) Rotate(ctx context.Context, id int64) (token string, csrfToken string, err error) {
        token, err = support.RandomToken()
        if err != nil {
                return "", "", err
        }
        csrfToken, err = support.RandomToken()
        if err != nil {
                return "", "", err
        }
        exp := support.FormatTS(support.Now().Add(TTL))
        if err := store.RotateSession(ctx, m.db, id, HashToken(token), HashToken(csrfToken), exp); err != nil {
                return "", "", err
        }
        return token, csrfToken, nil
}

// CSRFValid membandingkan token form/header dengan hash sesi secara constant-time.
func (m *Manager) CSRFValid(cur *Current, provided string) bool {
        if cur == nil || provided == "" {
                return false
        }
        return subtle.ConstantTimeCompare([]byte(HashToken(provided)), []byte(cur.CSRFHash)) == 1
}

// Logout menghapus sesi (logout bisa dicabut dari server §1-6).
func (m *Manager) Logout(ctx context.Context, id int64) error {
        return store.DeleteSession(ctx, m.db, id)
}

// SetCookie menulis cookie sesi. Secure hanya pada request HTTPS (§16.4):
// login dari alamat privat HTTP di dalam tunnel terenkripsi tetap bekerja.
func SetCookie(w http.ResponseWriter, r *http.Request, token string, https bool) {
        http.SetCookie(w, &http.Cookie{
                Name:     CookieName,
                Value:    token,
                Path:     "/",
                MaxAge:   int(TTL.Seconds()),
                HttpOnly: true,
                SameSite: http.SameSiteLaxMode,
                Secure:   https,
        })
}

// SetCSRFCookie menulis cookie CSRF terpisah (dibaca template untuk hidden field).
func SetCSRFCookie(w http.ResponseWriter, token string) {
        http.SetCookie(w, &http.Cookie{
                Name: CSRFCookieName, Value: token, Path: "/",
                MaxAge: int(TTL.Seconds()), HttpOnly: false,
                SameSite: http.SameSiteLaxMode,
        })
}

// ClearCookies menghapus cookie sesi dan CSRF.
func ClearCookies(w http.ResponseWriter) {
        http.SetCookie(w, &http.Cookie{
                Name: CookieName, Value: "", Path: "/", MaxAge: -1,
                HttpOnly: true, SameSite: http.SameSiteLaxMode,
        })
        http.SetCookie(w, &http.Cookie{
                Name: CSRFCookieName, Value: "", Path: "/", MaxAge: -1,
                SameSite: http.SameSiteLaxMode,
        })
}

var errNoSession = errors.New("tanpa sesi")

var _ = strings.TrimSpace
