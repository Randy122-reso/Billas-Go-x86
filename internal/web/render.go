// Package web — template + statik embed (§9, §15): semua masuk binary, tidak ada
// file view terpisah di container. Akses langsung ke template lewat HTTP wajib 404:
// hanya folder static yang terekspos.
package web

import (
	"embed"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/Randy122-reso/Billas-Go-x86/internal/qris"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

//go:embed templates
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// StaticFS dipakai handler static httpapi.
var StaticFS = staticFS

// MenuFlags — status fitur flag-gated untuk menu admin (§15.1): Simulator,
// API Tester, dan BurstCalc disembunyikan dari menu saat flag OFF.
// Menyembunyikan menu bukan pengganti guard route 403 (guard tetap middleware).
type MenuFlags struct {
	Simulator bool
	APITester bool
	BurstCalc bool
	Nodara    bool
}

// MenuFlagsFunc membaca status flag per render; dipasang httpapi dari resolver
// settings/env lewat SetMenuFlags supaya toggle settings langsung tercermin.
type MenuFlagsFunc func() MenuFlags

// Render engine template dengan FuncMap §15.1.
type Render struct {
	tmpl      map[string]*template.Template
	menuFlags MenuFlagsFunc
}

// SetMenuFlags memasang penyedia flag menu admin (dipanggil NewServer).
func (r *Render) SetMenuFlags(f MenuFlagsFunc) { r.menuFlags = f }

// funcMap wajib §15.1: rupiah, tanggal, tanggalWaktu, csrfField, selected,
// checked, poster.
func funcMap() template.FuncMap {
	return template.FuncMap{
		"rupiah":       qris.FormatRupiah,
		"tanggal":      support.TanggalIndo,
		"tanggalWaktu": support.TanggalWaktuIndo,
		"csrfField": func(v string) template.HTML {
			// Satu-satunya template.HTML di paket web (§15.1): potongan field
			// CSRF dibangun server; nilai token di-escape atribut supaya
			// nilai cookie tidak bisa keluar dari atribut value.
			return template.HTML(`<input type="hidden" name="_csrf" value="` + template.HTMLEscapeString(v) + `">`)
		},
		"selected":      func(a, b any) bool { return a == b },
		"checked":       func(b bool) bool { return b },
		"poster":        func(p any) bool { return p != nil },
		"rnetInstruksi": func() string { return qris.PosterInstruction },
		"derefF": func(p *float64) float64 {
			if p == nil {
				return 0
			}
			return *p
		},
		"derefI": func(p *int) int {
			if p == nil {
				return 0
			}
			return *p
		},
	}
}

// New mem-parse semua template; partial dipakai bersama.
func New() (*Render, error) {
	r := &Render{tmpl: map[string]*template.Template{}}
	pages := []string{
		"public/portal.html", "public/voucher.html",
		"wifi/portal.html", "wifi/payment.html", "wifi/voucher.html",
		"customer/login.html", "customer/check.html", "customer/invoice.html",
		"customer/payment_status.html", "customer/account.html", "customer/qris_unique.html",
		"admin/login.html", "admin/dashboard.html", "admin/customers.html",
		"admin/packages.html", "admin/routers.html", "admin/invoices.html",
		"admin/vouchers.html", "admin/wifi_sessions.html", "admin/analytics.html",
		"admin/reconciliation.html", "admin/qris_reconciliation.html",
		"admin/settings.html", "admin/burst.html", "admin/simulator.html",
		"admin/api_tester.html",
		"admin/nodara.html", "admin/nodara_map.html", "admin/nodara_topology.html",
		"admin/nodara_nodes.html", "admin/nodara_unmapped.html",
		"admin/nodara_events.html", "admin/nodara_integrations.html",
	}
	funcs := funcMap()
	for _, page := range pages {
		t, err := template.New("layout").Funcs(funcs).
			ParseFS(templateFS, "templates/layout.html", "templates/partials/*.html", "templates/"+page)
		if err != nil {
			return nil, err
		}
		r.tmpl[page] = t
	}
	return r, nil
}

// Page merender halaman lengkap dengan layout. CSRF dan flash diinjeksi otomatis
// dari request supaya form admin/pelanggan selalu membawa _csrf.
func (r *Render) Page(w http.ResponseWriter, req *http.Request, status int, name string, data map[string]any) {
	t, ok := r.tmpl[name]
	if !ok {
		http.Error(w, "template tidak dikenal: "+name, http.StatusInternalServerError)
		return
	}
	if data == nil {
		data = map[string]any{}
	}
	if _, present := data["CSRF"]; !present {
		if c, err := req.Cookie("billas_csrf"); err == nil && c.Value != "" {
			data["CSRF"] = c.Value
		} else {
			data["CSRF"] = ""
		}
	}
	if _, present := data["Flash"]; !present {
		q := req.URL.Query()
		if q.Get("msg") != "" {
			data["Flash"] = map[string]string{"kind": q.Get("kind"), "msg": q.Get("msg")}
		}
	}
	if _, present := data["IsAdmin"]; !present {
		data["IsAdmin"] = len(req.URL.Path) >= 6 && req.URL.Path[:6] == "/admin"
	}
	// Menu admin: flag fitur diinjeksi per render (§15.1) — tanpa penyedia
	// flag, link Simulator/API Tester/BurstCalc tersembunyi (fail-safe OFF).
	if _, present := data["MenuFlags"]; !present {
		if r.menuFlags != nil {
			data["MenuFlags"] = r.menuFlags()
		} else {
			data["MenuFlags"] = MenuFlags{}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := t.ExecuteTemplate(w, "layout", data); err != nil {
		// Header sudah terkirim sehingga body tidak bisa diganti halaman error;
		// kegagalan render tetap dicatat, tidak ditelan senyap supaya halaman
		// rusak kelihatan di log saat diagnosis.
		slog.Error("render template gagal", "page", name, "err", err)
	}
}

var _ = url.QueryEscape

// RenderError halaman error sederhana.
func RenderError(r *Render, w http.ResponseWriter, status int, msg string) {
	if r != nil {
		if errPage, ok := r.tmpl["public/portal.html"]; ok {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(status)
			_ = errPage.ExecuteTemplate(w, "layout", map[string]any{
				"Title": "Error", "Error": msg, "Packages": []any{}, "Brand": "Billas",
			})
			return
		}
	}
	http.Error(w, msg, status)
}
