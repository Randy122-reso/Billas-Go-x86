// handlers_public.go — portal publik, voucher, health, ready (§13).
package httpapi

import (
	"net/http"

	"github.com/Randy122-reso/Billas-Go-x86/internal/config"
	"github.com/Randy122-reso/Billas-Go-x86/internal/qris"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// GET / — portal paket hotspot aktif (§13).
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	pkgs, err := store.ListPackages(r.Context(), s.db, true)
	if err != nil {
		web.RenderError(s.render, w, http.StatusInternalServerError, "gagal memuat paket")
		return
	}
	hotspot := []*store.Package{}
	for _, p := range pkgs {
		if p.ServiceType == "hotspot" && s.cfg.HotspotEnabled {
			hotspot = append(hotspot, p)
		}
	}
	s.render.Page(w, r, http.StatusOK, "public/portal.html", map[string]any{
		"Title":    "Portal Hotspot",
		"Brand":    s.settingStr("site.brand_name", "R.NET WIFI"),
		"Packages": hotspot,
	})
}

// GET /voucher/{orderId} — voucher + countdown kalender + poster order sekali (§13).
func (s *Server) handleVoucher(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := r.PathValue("orderId")
	order, err := store.GetOrderByToken(ctx, s.db, token)
	if err != nil || order == nil {
		web.RenderError(s.render, w, http.StatusNotFound, "order tidak ditemukan")
		return
	}
	v, err := store.GetVoucherByOrder(ctx, s.db, order.ID)
	if err != nil || v == nil {
		web.RenderError(s.render, w, http.StatusNotFound, "voucher belum tersedia")
		return
	}
	// Password voucher: tidak masalah dari jalur ini karena halaman voucher publik
	// milik token; password tetap tidak pernah masuk log (§12.5-9).
	var password string
	if v.PasswordShownAt == nil {
		plain, err := domainDecrypt(v.ID, v.PasswordEnc, s.encKey())
		if err == nil {
			password = plain
			_ = s.vouchers.MarkShown(ctx, v.ID, clientFrom(r).SourceIP)
		}
	}
	s.render.Page(w, r, http.StatusOK, "public/voucher.html", map[string]any{
		"Title":        "Voucher Hotspot",
		"Username":     v.Username,
		"Password":     password,
		"ShownBefore":  v.PasswordShownAt != nil,
		"ExpiresAt":    v.ExpiresAt,
		"ExpiresHuman": support.TanggalWaktuIndo(v.ExpiresAt),
		"Brand":        s.settingStr("site.brand_name", "R.NET WIFI"),
	})
}

// GET /health — liveness (Lampiran A.1).
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": config.Version,
		"arch":    archTag(),
	})
}

// GET /ready — database + config + gateway + status qris_static NMID ter-mask (Lampiran A.1).
func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := map[string]any{"status": "ok"}
	if err := s.db.Read.PingContext(ctx); err != nil {
		out["status"] = "fail"
		out["database"] = "fail"
		writeJSON(w, http.StatusServiceUnavailable, out)
		return
	}
	out["database"] = "ok"

	// Status qris_static: payload kosong/invalid membuat /ready tidak sehat (fail-safe §10).
	qrisStaticStatus := "disabled"
	if s.cfg.QrisStaticEnabled {
		if s.cfg.QrisStaticPayload == "" {
			qrisStaticStatus = "not_configured"
		} else if err := validateQRISPayload(s.cfg.QrisStaticPayload); err == nil {
			qrisStaticStatus = "ok"
			if nmid, err := decodeNMID(s.cfg.QrisStaticPayload); err == nil {
				out["nmidMasked"] = qris.MaskNMID(nmid)
			}
		} else {
			qrisStaticStatus = "invalid"
		}
	}
	out["qrisStatic"] = qrisStaticStatus

	gateways := map[string]string{}
	for _, name := range s.cfg.PaymentFallbackChain {
		switch name {
		case "qris_static":
			gateways[name] = qrisStaticStatus
		default:
			if s.cfg.GatewayConfigured(name) {
				gateways[name] = "configured"
			} else {
				gateways[name] = "not_configured"
			}
		}
	}
	out["gateways"] = gateways
	if s.resolver.BurstApplyEnabled() {
		out["burstApply"] = "on"
	} else {
		out["burstApply"] = "off"
	}
	if s.resolver.ZerotierTestEnabled() {
		out["zerotierRemoteTest"] = "test"
	} else {
		out["zerotierRemoteTest"] = "off"
	}

	// Payload QRIS kosong dengan QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION=true
	// di production membuat /ready gagal (§10).
	if s.cfg.QrisRequirePayloadProd && s.cfg.AppEnv == "production" &&
		s.cfg.QrisStaticEnabled && qrisStaticStatus != "ok" {
		out["status"] = "fail"
		writeJSON(w, http.StatusServiceUnavailable, out)
		return
	}
	if qrisStaticStatus == "invalid" {
		out["status"] = "fail"
		writeJSON(w, http.StatusServiceUnavailable, out)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) settingStr(key, def string) string {
	v, err := s.db.GetSettingString(r_ctx(), key)
	if err != nil || v == "" {
		return def
	}
	return v
}

func (s *Server) encKey() []byte { return s.encKeyRef }
