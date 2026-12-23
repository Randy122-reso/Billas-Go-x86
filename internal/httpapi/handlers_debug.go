// handlers_debug.go & handlers_internal.go — Modul 6 Simulator, Modul 7 API tester,
// dan endpoint internal (§13).
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/gateway"
	"github.com/Randy122-reso/Billas-Go-x86/internal/rosapi"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// ==== Modul 6 Simulator ====

// GET /admin/simulator — form + 20 run terakhir.
func (s *Server) handleSimulatorPage(w http.ResponseWriter, r *http.Request) {
	runs, _ := store.ListSimulatorRuns(r.Context(), s.db, 20)
	s.render.Page(w, r, http.StatusOK, "admin/simulator.html", map[string]any{
		"Title": "Webhook Simulator", "Runs": runs,
		"Providers": []string{"tripay", "midtrans", "xendit", "duitku"},
		"Flash":     flashFrom(r),
	})
}

// POST /admin/simulator/webhook — dispatch masuk pipeline yang sama (§14.7).
func (s *Server) handleSimulatorDispatch(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	if !s.rateLimit(w, r, "simulator:"+strconvI(sess.UserID), 20, time.Minute) {
		return
	}
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	req := domain.SimulateRequest{
		Provider: r.PostFormValue("provider"), Mode: r.PostFormValue("mode"),
		TargetRef: r.PostFormValue("target_ref"), PaidAmount: atoi64(r.PostFormValue("paid_amount")),
		Status: "paid",
	}
	result, err := s.simulator.Simulate(r.Context(), sess.UserID, req, clientFrom(r).SourceIP)
	if err != nil {
		s.flashRedirect(w, r, "/admin/simulator", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/simulator", "ok", "dispatch selesai: hasil pipeline "+result)
}

// GET /admin/simulator/runs — riwayat masked.
func (s *Server) handleSimulatorRuns(w http.ResponseWriter, r *http.Request) {
	runs, _ := store.ListSimulatorRuns(r.Context(), s.db, 20)
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

// ==== Modul 7 API Tester ====

// GET /admin/api-tester — form + 20 run.
func (s *Server) handleAPITesterPage(w http.ResponseWriter, r *http.Request) {
	runs, _ := store.ListAPITesterRuns(r.Context(), s.db, 20)
	s.render.Page(w, r, http.StatusOK, "admin/api_tester.html", map[string]any{
		"Title": "Gateway API Tester", "Runs": runs,
		"Providers": []string{"tripay", "midtrans", "xendit", "duitku"},
		"Methods":   s.cfg.APITesterAllowedMethods,
		"Flash":     flashFrom(r),
	})
}

// POST /admin/api-tester/send — kirim request SSRF-safe (§14.8).
func (s *Server) handleAPITesterSend(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	if !s.rateLimit(w, r, "api-tester:"+strconvI(sess.UserID), s.cfg.APITesterRatePerMin, time.Minute) {
		return
	}
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	req := domain.SendRequest{
		Provider: r.PostFormValue("provider"), Method: r.PostFormValue("method"),
		Path: r.PostFormValue("path"), Body: r.PostFormValue("body"),
	}
	status, respMasked, err := s.apitester.Send(r.Context(), sess.UserID, req, clientFrom(r).SourceIP)
	if err != nil {
		s.flashRedirect(w, r, "/admin/api-tester", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/api-tester", "ok", "request terkirim: status "+status+" — response ter-mask: "+truncate(respMasked, 120))
}

// GET /admin/api-tester/runs — riwayat masked.
func (s *Server) handleAPITesterRuns(w http.ResponseWriter, r *http.Request) {
	runs, _ := store.ListAPITesterRuns(r.Context(), s.db, 20)
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// testRouter cek koneksi API router (router.test audit §14.10).
func (s *Server) testRouter(ctx context.Context, routerID int64) (bool, string) {
	router, err := store.GetRouter(ctx, s.db, routerID)
	if err != nil || router == nil {
		return false, "router tidak ditemukan"
	}
	pass, err := support.DecryptAESGCM(s.encKey(), router.APIPasswordEnc)
	if err != nil {
		return false, "dekripsi password gagal"
	}
	client, err := rosapi.Dial(rosapi.Options{
		Host: router.Host, Port: router.APIPort, Username: router.APIUsername,
		Password: pass, UseTLS: router.UseTLS, TLSInsecure: router.TLSInsecure,
		TLSPinSHA256: deref(router.TLSPinSHA256),
	})
	if err != nil {
		return false, err.Error()
	}
	defer client.Close()
	if err := client.Login(); err != nil {
		return false, err.Error()
	}
	if _, err := client.Command("/system/resource/print"); err != nil {
		return false, err.Error()
	}
	return true, "login dan print lulus"
}

var _ = gateway.ErrNotSupported
var _ = json.Marshal
