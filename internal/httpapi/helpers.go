// helper bersama handlers.
package httpapi

import (
	"context"

	"github.com/Randy122-reso/Billas-Go-x86/internal/qris"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

func archTag() string { return "linux/" + goarch() }

func goarch() string { return "amd64" } // target tunggal §0.1

func validateQRISPayload(p string) error { return qris.ValidatePayload(p) }

func decodeNMID(p string) (string, error) { return qris.DecodeNMID(p) }

func domainDecrypt(id int64, enc string, key []byte) (string, error) {
	plain, err := support.DecryptAESGCM(key, enc)
	if err != nil {
		return "", err
	}
	// format simpan: <id>:<password>
	for i := 0; i < len(plain); i++ {
		if plain[i] == ':' {
			return plain[i+1:], nil
		}
	}
	return plain, nil
}

func r_ctx() context.Context { return context.Background() }

// settingStrCtx baca settings dengan ctx request.
func (s *Server) settingStrCtx(ctx context.Context, key, def string) string {
	v, err := s.db.GetSettingString(ctx, key)
	if err != nil || v == "" {
		return def
	}
	return v
}
