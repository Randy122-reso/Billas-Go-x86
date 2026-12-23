// Package web — template + statik embed (§9, §15): semua masuk binary, tidak ada
// file view terpisah di container. Akses langsung ke template lewat HTTP wajib 404:
// hanya folder static yang terekspos.
package web

import (
	"embed"
	"html/template"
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

// Render engine template dengan FuncMap §15.1.
type Render struct {
	tmpl map[string]*template.Template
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
	}
	funcs := template.FuncMap{
		"rupiah":       qris.FormatRupiah,
		"tanggal":      support.TanggalIndo,
		"tanggalWaktu": support.TanggalWaktuIndo,
		"csrfField": func(v string) template.HTML {
			return template.HTML(`<input type="hidden" name="_csrf" value="` + v + `">`)
		},
		"selected":      func(a, b any) bool { return a == b },
		"checked":       func(b bool) bool { return b },
		"poster":        func(p any) bool { return p != nil },
		"rnetInstruksi": func() string { return qris.PosterInstruction },
	}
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
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := t.ExecuteTemplate(w, "layout", data); err != nil {
		_ = err // header sudah terkirim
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
