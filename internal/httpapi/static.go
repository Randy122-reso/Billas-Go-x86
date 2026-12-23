// static.go — handler static embed: hanya folder static yang terekspos (§13);
// cache header static public max-age=86400, halaman HTML no-store (di middleware).
package httpapi

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/Randy122-reso/Billas-Go-x86/internal/web"
)

// static melayani file embed dengan content type dan cache header.
func (s *Server) static(fsys fs.FS, name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			// Path tidak dikenal wajib 404 — embed hanya mengekspos folder static.
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		// Basis path hanya boleh "/" — mencegah traversal di luar static.
		if strings.Contains(r.URL.Path, "..") {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write(data)
	}
}

var _ = web.StaticFS
