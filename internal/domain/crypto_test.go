// crypto_test.go — format enkripsi v1 §16: dekripsi benar, format lain ditolak,
// kunci salah ditolak; password voucher dan captive tanpa 0O1lI (§18.1).
package domain

import (
	"strings"
	"testing"

	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

var testKey = []byte("12345678901234567890123456789012")

func TestEncryptFormatV1(t *testing.T) {
	enc, err := support.EncryptAESGCM(testKey, "rahasia-voucher")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !strings.HasPrefix(enc, "v1:") {
		t.Fatalf("format simpan wajib berawalan v1: %q", enc)
	}
	plain, err := support.DecryptAESGCM(testKey, enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if plain != "rahasia-voucher" {
		t.Fatalf("plain salah: %q", plain)
	}
}

func TestDecryptFormatLainDitolak(t *testing.T) {
	if _, err := support.DecryptAESGCM(testKey, "bukan-v1-format"); err == nil {
		t.Fatalf("format lain wajib ditolak")
	}
}

func TestDecryptKunciSalahDitolak(t *testing.T) {
	enc, _ := support.EncryptAESGCM(testKey, "data")
	otherKey := []byte("abcdefghijklmnopqrstuvwxyz012345")
	if _, err := support.DecryptAESGCM(otherKey, enc); err == nil {
		t.Fatalf("kunci salah wajib ditolak")
	}
}

// Nonce acak: enkripsi 2 kali hasil ciphertext beda.
func TestEncryptNonceAcak(t *testing.T) {
	a, _ := support.EncryptAESGCM(testKey, "sama")
	b, _ := support.EncryptAESGCM(testKey, "sama")
	if a == b {
		t.Fatalf("nonce acak menghasilkan ciphertext identik")
	}
}

// Password voucher: panjang 8, alfabet tanpa 0O1lI, sumber crypto/rand (§18.1).
func TestPasswordVoucherTanpaAmbigu(t *testing.T) {
	ambigu := map[rune]bool{'0': true, 'O': true, '1': true, 'l': true, 'I': true}
	for i := 0; i < 200; i++ {
		u, p, err := GenerateHotspotCredentials()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		if len(p) != 8 {
			t.Fatalf("password wajib 8 karakter: %q", p)
		}
		if len(u) != 9 || u[0] != 'V' {
			t.Fatalf("username wajib V+8: %q", u)
		}
		for _, ch := range p + u {
			if ambigu[ch] {
				t.Fatalf("karakter ambigu %q muncul: %q", ch, p)
			}
		}
	}
}

// Captive credentials: prefix W.
func TestPasswordCaptivePrefixW(t *testing.T) {
	for i := 0; i < 50; i++ {
		u, _, err := GenerateCaptiveCredentials(8)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		if u[0] != 'W' || len(u) != 9 {
			t.Fatalf("username captive wajib W+8: %q", u)
		}
	}
}
