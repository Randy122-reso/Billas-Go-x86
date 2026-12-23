// handlers_qris_admin.go — antrean rekonsiliasi QRIS Modul 8 (§13).
package httpapi

import (
	"fmt"
	"net/http"

	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// GET /admin/qris-reconciliation — antrean claim dan unmatched Modul 8.
func (s *Server) handleQrisReconciliation(w http.ResponseWriter, r *http.Request) {
	claims, _ := store.ListManualQris(r.Context(), s.db, []string{"claim"}, 50)
	unmatched, _ := store.ListManualQris(r.Context(), s.db, []string{"unmatched"}, 50)
	confirmed, _ := store.ListManualQris(r.Context(), s.db, []string{"confirmed", "rejected"}, 20)
	s.render.Page(w, r, http.StatusOK, "admin/qris_reconciliation.html", map[string]any{
		"Title":     "Rekonsiliasi QRIS",
		"Claims":    claims,
		"Unmatched": unmatched,
		"Recent":    confirmed,
		"Flash":     flashFrom(r),
	})
}

// POST /admin/qris-reconciliation/{id}/confirm — konfirmasi dari BRImerchant.
func (s *Server) handleQrisClaimConfirm(w http.ResponseWriter, r *http.Request) {
	adminID := sessFrom(r).UserID
	id := atoi64(r.PathValue("id"))
	if err := s.recon.ConfirmClaim(r.Context(), id, adminID, clientFrom(r).SourceIP); err != nil {
		s.flashRedirect(w, r, "/admin/qris-reconciliation", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/qris-reconciliation", "ok",
		"claim dikonfirmasi: invoice lunas, tempo maju 1 kali, audit tercatat")
}

// POST /admin/qris-reconciliation/{id}/reject.
func (s *Server) handleQrisClaimReject(w http.ResponseWriter, r *http.Request) {
	adminID := sessFrom(r).UserID
	if err := s.recon.RejectClaim(r.Context(), atoi64(r.PathValue("id")), adminID, clientFrom(r).SourceIP); err != nil {
		s.flashRedirect(w, r, "/admin/qris-reconciliation", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/qris-reconciliation", "ok", "claim ditolak")
}

// POST /admin/qris-reconciliation/unmatched — catat pembayaran tanpa claim.
func (s *Server) handleQrisUnmatched(w http.ResponseWriter, r *http.Request) {
	adminID := sessFrom(r).UserID
	if err := r.ParseForm(); err != nil {
		web.RenderError(s.render, w, http.StatusBadRequest, "form tidak valid")
		return
	}
	amount := atoi64(r.PostFormValue("amount"))
	if amount <= 0 {
		s.flashRedirect(w, r, "/admin/qris-reconciliation", "err", "nominal wajib > 0")
		return
	}
	paidAt := r.PostFormValue("paid_at")
	if paidAt == "" {
		paidAt = support.FormatTS(support.Now())
	}
	if err := s.recon.RecordUnmatched(r.Context(), amount, paidAt,
		r.PostFormValue("reference"), adminID, clientFrom(r).SourceIP); err != nil {
		s.flashRedirect(w, r, "/admin/qris-reconciliation", "err", err.Error())
		return
	}
	s.flashRedirect(w, r, "/admin/qris-reconciliation", "ok",
		fmt.Sprintf("pembayaran %d dicatat unmatched", amount))
}
