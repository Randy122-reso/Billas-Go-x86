// middleware.go — chain eksplisit: recover, security header §16.2, resolusi sesi,
// admin/customer only, CSRF, flag guard Modul 6/7/9, CIDR tepercaya apply, rate limit,
// static cache. Header forwarded hanya dipercaya dari sumber tunnel dikenal (§16.4).
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/session"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

type ctxKey int

const (
	ctxSession ctxKey = iota
	ctxClient
	ctxAdminID
)

// guard: resolusi alamat sumber §16.4 + sesi; tanpa efek akses (semua route boleh lewat).
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		client := support.ResolveClient(r, s.tunnel)
		sess, _ := s.sessions.Resolve(r.Context(), r)
		ctx := context.WithValue(r.Context(), ctxClient, client)
		ctx = context.WithValue(ctx, ctxSession, sess)
		next(w, r.WithContext(ctx))
	}
}

func clientFrom(r *http.Request) support.ClientInfo {
	if c, ok := r.Context().Value(ctxClient).(support.ClientInfo); ok {
		return c
	}
	return support.ResolveClient(r, s_tunnelDefault)
}

var s_tunnelDefault = support.TunnelSumber{}

func sessFrom(r *http.Request) *session.Current {
	if v, ok := r.Context().Value(ctxSession).(*session.Current); ok {
		return v
	}
	return nil
}

// adminOnly: sesi admin wajib. Tanpa sesi: redirect login untuk halaman, 401 JSON untuk API.
func (s *Server) adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessFrom(r)
		if sess == nil || sess.UserType != "admin" {
			if isAPIPath(r.URL.Path) {
				httpErrorJSON(w, http.StatusUnauthorized, "login admin diperlukan")
				return
			}
			http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

// customerOnly: sesi pelanggan wajib.
func (s *Server) customerOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessFrom(r)
		if sess == nil || sess.UserType != "customer" {
			if isAPIPath(r.URL.Path) {
				httpErrorJSON(w, http.StatusUnauthorized, "login pelanggan diperlukan")
				return
			}
			http.Redirect(w, r, "/portal/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func isAPIPath(p string) bool {
	return len(p) >= 5 && p[:5] == "/api/"
}

// csrf: semua POST form dan API admin wajib (§16). Webhook, cron, dan listener
// dikecualikan karena signature dan token sendiri.
func (s *Server) csrf(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := sessFrom(r)
		provided := r.Header.Get("X-CSRF-Token")
		if provided == "" {
			provided = r.PostFormValue("_csrf")
		}
		if !s.sessions.CSRFValid(sess, provided) {
			if isAPIPath(r.URL.Path) {
				httpErrorJSON(w, http.StatusForbidden, "CSRF gagal")
				return
			}
			web.RenderError(s.render, w, http.StatusForbidden, "CSRF token tidak valid — muat ulang halaman.")
			return
		}
		next(w, r)
	}
}

// flagBurst: Modul 9 flag-gated — flag OFF menjawab 403 (§4.9, §13).
func (s *Server) flagBurst(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.resolver.BurstCalcEnabled() {
			httpErrorJSON(w, http.StatusForbidden, "Modul BurstCalc OFF")
			return
		}
		next(w, r)
	}
}

// flagBurstApply: apply/restore flag-gated tambahan.
func (s *Server) flagBurstApply(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.resolver.BurstApplyEnabled() {
			httpErrorJSON(w, http.StatusForbidden, "FEATURE_BURST_APPLY OFF")
			return
		}
		next(w, r)
	}
}

// flagSimulator: Modul 6 flag OFF = 403 (§4.6).
func (s *Server) flagSimulator(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.resolver.SimulatorEnabled() {
			if isAPIPath(r.URL.Path) || r.URL.Path == "/admin/simulator/runs" {
				httpErrorJSON(w, http.StatusForbidden, "Webhook Simulator OFF")
				return
			}
			web.RenderError(s.render, w, http.StatusForbidden, "Webhook Simulator OFF (fitur admin default OFF).")
			return
		}
		next(w, r)
	}
}

// flagAPITester: Modul 7 flag OFF = 403 (§4.7).
func (s *Server) flagAPITester(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.resolver.APITesterEnabled() {
			if isAPIPath(r.URL.Path) || r.URL.Path == "/admin/api-tester/runs" {
				httpErrorJSON(w, http.StatusForbidden, "API Tester OFF")
				return
			}
			web.RenderError(s.render, w, http.StatusForbidden, "API Tester OFF (fitur admin default OFF).")
			return
		}
		next(w, r)
	}
}

// trustedCIDR: apply/restore hanya dari BURST_APPLY_TRUSTED_CIDRS (§12.9-1, §16.4).
// Header forwarded tidak pernah bisa membuat alamat tidak tepercaya menjadi tepercaya.
func (s *Server) trustedCIDR(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		client := clientFrom(r)
		if !support.IPTrustedCIDRs(client.SourceIP, s.cfg.BurstApplyTrustedCIDRs) {
			httpErrorJSON(w, http.StatusForbidden, "alamat sumber tidak tepercaya untuk apply")
			return
		}
		next(w, r)
	}
}

// rateLimit bucket tabel rate_limits, jendela tetap (§16.1): 429 + Retry-After.
func (s *Server) rateLimit(w http.ResponseWriter, r *http.Request, bucketKey string, limit int, window time.Duration) bool {
	if limit <= 0 {
		return true
	}
	now := support.Now()
	windowStart := now.Truncate(window).Format("2006-01-02 15:04:05")
	count, err := store.IncrementRateLimit(r.Context(), s.db, bucketKey, windowStart)
	if err != nil {
		return true // kegagalan rate limit tidak boleh menjatuhkan request
	}
	if count > int64(limit) {
		nextWindow := now.Truncate(window).Add(window)
		retry := int(time.Until(nextWindow).Seconds())
		if retry < 1 {
			retry = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		httpErrorJSON(w, http.StatusTooManyRequests, "terlalu banyak request; coba lagi nanti")
		return false
	}
	return true
}

// securityHeaders nilai persis §16.2. HSTS hanya request HTTPS.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		client := support.ResolveClient(r, s.tunnel)
		if client.HTTPS || r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		// Halaman HTML no-store; static cache ditangani handler static.
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// withRecover: panic di 1 handler tidak menjatuhkan proses §16; 500 dengan request ID.
func (s *Server) withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic handler", "path", r.URL.Path, "panic", rec)
				if !isAPIPath(r.URL.Path) {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.WriteHeader(http.StatusInternalServerError)
					fmt.Fprint(w, "<html><body><h1>500</h1><p>Terjadi kesalahan internal.</p></body></html>")
					return
				}
				httpErrorJSON(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// api wrapper: handler JSON dengan r.Body terbatas umum.
func api(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		next(w, r)
	}
}

func httpErrorJSON(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	fmt.Fprintf(w, `{"error":%q}`, msg)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := jsonEncoder(w)
	_ = enc(v)
}

func jsonEncoder(w http.ResponseWriter) func(any) error {
	return func(v any) error {
		b, err := jsonMarshal(v)
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	}
}

var errDomain = domain.ErrUnknownReference
var _ = errors.Is
