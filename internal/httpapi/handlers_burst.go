// handlers_burst.go — Modul 9 BurstCalc: UI, meta, calc, preset, journal,
// export/import, router status/targets, apply, restore (§13).
package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/burst"
	"github.com/Randy122-reso/Billas-Go-x86/internal/domain"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// GET /admin/burst — kalkulator, preset, journal, panel apply.
func (s *Server) handleBurstPage(w http.ResponseWriter, r *http.Request) {
	s.render.Page(w, r, http.StatusOK, "admin/burst.html", map[string]any{
		"Title":        "BurstCalc",
		"Defaults":     burst.DefaultInput(),
		"ApplyOn":      s.resolver.BurstApplyEnabled(),
		"TrustedCIDRs": s.cfg.BurstApplyTrustedCIDRs,
		"Routers":      s.listRoutersSafe(r),
		"Flash":        flashFrom(r),
	})
}

func (s *Server) listRoutersSafe(r *http.Request) []*store.Router {
	list, err := store.ListRouters(r.Context(), s.db)
	if err != nil {
		return []*store.Router{}
	}
	return list
}

// GET /api/admin/burst/meta — default input, status flag apply, router terpilih.
func (s *Server) handleBurstMeta(w http.ResponseWriter, r *http.Request) {
	def := burst.DefaultInput()
	router, _ := store.DefaultRouter(r.Context(), s.db)
	var routerID int64
	var routerName string
	if router != nil {
		routerID, routerName = router.ID, router.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"defaults":     def,
		"applyOn":      s.resolver.BurstApplyEnabled(),
		"trustedCIDRs": s.cfg.BurstApplyTrustedCIDRs,
		"routerId":     routerID,
		"routerName":   routerName,
	})
}

// POST /api/admin/burst/calc — hitung ulang di server; input di luar rentang 422.
func (s *Server) handleBurstCalc(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	if !s.rateLimit(w, r, "burst-calc:"+strconvI(sess.UserID), s.cfg.BurstRateCalcPerMin, time.Minute) {
		return
	}
	var in burst.Input
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "body JSON invalid")
		return
	}
	rl, snippets, warnings, err := burst.CalcFull(in)
	if err != nil {
		httpErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	// Journal calc (kind=calc, FIFO 200 §4.9).
	_, _ = store.InsertBurstJournal(r.Context(), s.db, &store.BurstJournalEntry{
		AdminUserID: sess.UserID, Kind: "calc",
		InputJSON: string(domain.JsonObj(in)), NewValue: rl,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"rateLimit": rl,
		"warnings":  warnings,
		"snippets":  snippets,
	})
}

// GET /api/admin/burst/presets.
func (s *Server) handleBurstPresetsList(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	presets, err := store.ListBurstPresets(r.Context(), s.db, sess.UserID)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"presets": presets})
}

// POST /api/admin/burst/presets — create/update/delete lewat field action.
func (s *Server) handleBurstPresetsAction(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	var req struct {
		Action    string      `json:"action"` // create|update|delete
		ID        int64       `json:"id"`
		Name      string      `json:"name"`
		PackageID *int64      `json:"packageId"`
		Input     burst.Input `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "body JSON invalid")
		return
	}
	switch req.Action {
	case "create":
		p, err := s.burst.SavePreset(r.Context(), sess.UserID, req.Name, req.Input, req.PackageID, clientFrom(r).SourceIP)
		if err != nil {
			httpErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"preset": p})
	case "update":
		if err := s.burst.UpdatePreset(r.Context(), sess.UserID, req.ID, req.Name, req.Input, req.PackageID, clientFrom(r).SourceIP); err != nil {
			httpErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	case "delete":
		if err := s.burst.DeletePreset(r.Context(), sess.UserID, req.ID, clientFrom(r).SourceIP); err != nil {
			httpErrorJSON(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		httpErrorJSON(w, http.StatusBadRequest, "action tidak dikenal")
	}
}

// POST /api/admin/burst/presets/import.
func (s *Server) handleBurstImport(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	data, err := io.ReadAll(io.LimitReader(r.Body, s.cfg.BurstMaxBodyBytes))
	if err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "body terlalu besar")
		return
	}
	imported, _, err := s.burst.ImportFile(r.Context(), sess.UserID, data, clientFrom(r).SourceIP)
	if err != nil {
		httpErrorJSON(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": imported})
}

// GET /api/admin/burst/journal.
func (s *Server) handleBurstJournal(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	journal, err := store.ListBurstJournal(r.Context(), s.db, sess.UserID, domain.BurstLimitJournal)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"journal": journal})
}

// GET /api/admin/burst/export.
func (s *Server) handleBurstExport(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	data, err := s.burst.ExportFile(r.Context(), sess.UserID)
	if err != nil {
		httpErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=burst-export.json")
	w.Write(data)
}

// GET /api/admin/burst/router/status — status koneksi API router, tanpa secret (§13).
func (s *Server) handleBurstRouterStatus(w http.ResponseWriter, r *http.Request) {
	routerID := atoi64(r.URL.Query().Get("routerId"))
	router, err := store.GetRouter(r.Context(), s.db, routerID)
	if err != nil || router == nil {
		httpErrorJSON(w, http.StatusNotFound, "router tidak ditemukan")
		return
	}
	ok, msg := s.testRouter(r.Context(), routerID)
	writeJSON(w, http.StatusOK, map[string]any{
		"routerId": routerID, "name": router.Name, "ok": ok, "message": msg,
	})
}

// GET /api/admin/burst/router/targets — daftar target per kind.
func (s *Server) handleBurstRouterTargets(w http.ResponseWriter, r *http.Request) {
	routerID := atoi64(r.URL.Query().Get("routerId"))
	kind := r.URL.Query().Get("kind")
	targets, err := s.burstApply.FetchTargets(r.Context(), routerID, kind)
	if err != nil {
		code := http.StatusInternalServerError
		var ae *domain.ApplyError
		if e, ok := err.(*domain.ApplyError); ok {
			code = e.Code
			_ = ae
		}
		httpErrorJSON(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": targets, "kind": kind})
}

// POST /api/admin/burst/apply — diff + read-back + idempotensi (§12.9).
func (s *Server) handleBurstApply(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	if !s.rateLimit(w, r, "burst-apply:"+strconvI(sess.UserID), s.cfg.BurstRateApplyPerMin, time.Minute) {
		return
	}
	var req domain.ApplyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "body JSON invalid")
		return
	}
	res, err := s.burstApply.Apply(r.Context(), sess.UserID, req, clientFrom(r).SourceIP)
	if err != nil {
		var ae *domain.ApplyError
		if e, ok := err.(*domain.ApplyError); ok {
			writeJSON(w, e.Code, map[string]any{"error": e.Message, "currentValue": e.CurrentValue})
			return
		}
		_ = ae
		httpErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// POST /api/admin/burst/restore — restore nilai lama dari journal.
func (s *Server) handleBurstRestore(w http.ResponseWriter, r *http.Request) {
	sess := sessFrom(r)
	if !s.rateLimit(w, r, "burst-apply:"+strconvI(sess.UserID), s.cfg.BurstRateApplyPerMin, time.Minute) {
		return
	}
	var req struct {
		JournalID int64 `json:"journalId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpErrorJSON(w, http.StatusBadRequest, "body JSON invalid")
		return
	}
	res, err := s.burstApply.Restore(r.Context(), sess.UserID, req.JournalID, clientFrom(r).SourceIP)
	if err != nil {
		if e, ok := err.(*domain.ApplyError); ok {
			writeJSON(w, e.Code, map[string]any{"error": e.Message, "currentValue": e.CurrentValue})
			return
		}
		httpErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func strconvI(n int64) string { return support.FormatTS(support.Now()) + "-" + strconvItoa(n) }

func strconvItoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

var _ = web.RenderError
