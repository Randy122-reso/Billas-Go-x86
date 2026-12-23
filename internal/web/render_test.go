// render_test.go — §15.1 di level paket web: csrfField wajib bersih (satu-
// satunya template.HTML, nilai di-escape), menu admin menyembunyikan modul
// flag-gated saat OFF, dan menu hanya tampil di halaman admin.
package web

import (
	"bytes"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// §15.1: nilai token csrfField di-escape atribut supaya nilai cookie tidak
// bisa keluar dari atribut value; token normal tetap utuh.
func TestCsrfFieldEscapeNilai(t *testing.T) {
	tmpl, err := template.New("t").Funcs(funcMap()).Parse(`{{csrfField .}}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var b bytes.Buffer
	jahat := `"><script>alert(1)</script>`
	if err := tmpl.Execute(&b, jahat); err != nil {
		t.Fatalf("exec: %v", err)
	}
	got := b.String()
	if strings.Contains(got, "<script>") {
		t.Errorf("nilai berbahaya lolos tanpa escape: %s", got)
	}
	want := `<input type="hidden" name="_csrf" value="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;">`
	if got != want {
		t.Errorf("escape tidak sesuai:\n dapat  %s\n ingin  %s", got, want)
	}
	var b2 bytes.Buffer
	if err := tmpl.Execute(&b2, "token-amannya-123"); err != nil {
		t.Fatalf("exec token normal: %v", err)
	}
	if !strings.Contains(b2.String(), `value="token-amannya-123"`) {
		t.Errorf("token normal berubah: %s", b2.String())
	}
}

// §15.1: menu admin menyembunyikan Simulator/API Tester/BurstCalc saat flag
// OFF; link inti tetap tampil. Menyembunyikan menu bukan pengganti guard 403.
func TestAdminMenuSesuaiFlag(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}
	tpl := r.tmpl["admin/dashboard.html"].Lookup("admin_menu")
	if tpl == nil {
		t.Fatal("partial admin_menu tidak ter-parse")
	}
	flagged := []string{"/admin/burst", "/admin/simulator", "/admin/api-tester"}
	inti := []string{"/admin/dashboard", "/admin/customers", "/admin/settings"}

	var b bytes.Buffer
	if err := tpl.Execute(&b, map[string]any{"MenuFlags": MenuFlags{}}); err != nil {
		t.Fatalf("exec flag OFF: %v", err)
	}
	for _, l := range flagged {
		if strings.Contains(b.String(), l) {
			t.Errorf("flag OFF: link %s masih tampil", l)
		}
	}
	for _, l := range inti {
		if !strings.Contains(b.String(), l) {
			t.Errorf("link inti %s hilang saat flag OFF", l)
		}
	}

	b.Reset()
	if err := tpl.Execute(&b, map[string]any{"MenuFlags": MenuFlags{Simulator: true, APITester: true, BurstCalc: true}}); err != nil {
		t.Fatalf("exec flag ON: %v", err)
	}
	for _, l := range flagged {
		if !strings.Contains(b.String(), l) {
			t.Errorf("flag ON: link %s tidak tampil", l)
		}
	}
}

// §15.1/§15.2: Page menginjeksi MenuFlags (fail-safe OFF tanpa penyedia flag,
// tampil saat penyedia menyatakan ON) dan menu admin hanya dirender di halaman
// admin — navigasi sesuai peran.
func TestPageInjeksiMenuFlagsDanPeran(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}
	req := httptest.NewRequest("GET", "/admin/login", nil)

	// Tanpa penyedia flag: link flag-gated tersembunyi (fail-safe OFF).
	rec := httptest.NewRecorder()
	r.Page(rec, req, http.StatusOK, "admin/login.html", map[string]any{"Title": "Login Admin"})
	body := rec.Body.String()
	if !strings.Contains(body, "/admin/dashboard") {
		t.Errorf("menu inti admin tidak tampil di halaman admin")
	}
	for _, l := range []string{"/admin/burst", "/admin/simulator", "/admin/api-tester"} {
		if strings.Contains(body, l) {
			t.Errorf("tanpa penyedia flag, link %s harus tersembunyi (fail-safe OFF)", l)
		}
	}

	// Penyedia ON: link tampil.
	r.SetMenuFlags(func() MenuFlags {
		return MenuFlags{Simulator: true, APITester: true, BurstCalc: true}
	})
	rec2 := httptest.NewRecorder()
	r.Page(rec2, req, http.StatusOK, "admin/login.html", map[string]any{"Title": "Login Admin"})
	for _, l := range []string{"/admin/burst", "/admin/simulator", "/admin/api-tester"} {
		if !strings.Contains(rec2.Body.String(), l) {
			t.Errorf("flag ON: link %s harus tampil", l)
		}
	}

	// Halaman publik: tanpa menu admin (navigasi sesuai peran).
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("GET", "/", nil)
	r.Page(rec3, req3, http.StatusOK, "public/portal.html",
		map[string]any{"Title": "Portal", "Packages": []any{}})
	if strings.Contains(rec3.Body.String(), "/admin/customers") {
		t.Errorf("menu admin tampil di halaman publik — harus sesuai peran")
	}
}
