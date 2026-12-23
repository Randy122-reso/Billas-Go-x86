// Package support menyediakan utilitas kripto, password, waktu, dan HTTP
// sesuai kontrak Bab 16 dokumen rencana.
package support

import (
        "crypto/aes"
        "crypto/cipher"
        "crypto/hmac"
        "crypto/rand"
        "crypto/sha256"
        "crypto/subtle"
        "encoding/base64"
        "errors"
        "fmt"
        "strings"
)

// AAD tetap untuk AES-256-GCM (Bab 16).
const encryptionAAD = "billas-secret-v1"

// prefixFormat simpan terenkripsi.
const encryptionPrefix = "v1:"

// EncryptAESGCM mengenkripsi plaintext dengan kunci 32 byte.
// Format simpan: `v1:` + base64 standar dari nonce 12 byte acak diikuti ciphertext dan tag.
func EncryptAESGCM(key32 []byte, plaintext string) (string, error) {
        if len(key32) != 32 {
                return "", errors.New("kunci enkripsi wajib 32 byte")
        }
        block, err := aes.NewCipher(key32)
        if err != nil {
                return "", err
        }
        gcm, err := cipher.NewGCM(block)
        if err != nil {
                return "", err
        }
        nonce := make([]byte, gcm.NonceSize())
        if _, err := rand.Read(nonce); err != nil {
                return "", err
        }
        out := gcm.Seal(nonce, nonce, []byte(plaintext), []byte(encryptionAAD))
        return encryptionPrefix + base64.StdEncoding.EncodeToString(out), nil
}

// DecryptAESGCM mendekripsi format `v1:...`. Format lain ditolak, kunci salah ditolak.
func DecryptAESGCM(key32 []byte, stored string) (string, error) {
        if len(key32) != 32 {
                return "", errors.New("kunci enkripsi wajib 32 byte")
        }
        if !strings.HasPrefix(stored, encryptionPrefix) {
                return "", errors.New("format terenkripsi tidak dikenal: wajib berawalan v1:")
        }
        raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, encryptionPrefix))
        if err != nil {
                return "", fmt.Errorf("base64 invalid: %w", err)
        }
        block, err := aes.NewCipher(key32)
        if err != nil {
                return "", err
        }
        gcm, err := cipher.NewGCM(block)
        if err != nil {
                return "", err
        }
        if len(raw) < gcm.NonceSize() {
                return "", errors.New("ciphertext terlalu pendek")
        }
        nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
        pt, err := gcm.Open(nil, nonce, ct, []byte(encryptionAAD))
        if err != nil {
                return "", errors.New("dekripsi gagal: kunci salah atau data rusak")
        }
        return string(pt), nil
}

// HMACSHA256Hex menghitung HMAC-SHA256 dan mengembalikan hex.
func HMACSHA256Hex(secret, data []byte) string {
        m := hmac.New(sha256.New, secret)
        m.Write(data)
        return hexEncode(m.Sum(nil))
}

// ConstantTimeEqual membandingkan string secara constant-time.
func ConstantTimeEqual(a, b string) bool {
        return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// RandomBytes crypto/rand.
func RandomBytes(n int) ([]byte, error) {
        b := make([]byte, n)
        if _, err := rand.Read(b); err != nil {
                return nil, err
        }
        return b, nil
}

// RandomToken mengembalikan token acak 32 byte base64url tanpa padding (§16 session).
func RandomToken() (string, error) {
        b, err := RandomBytes(32)
        if err != nil {
                return "", err
        }
        return base64.RawURLEncoding.EncodeToString(b), nil
}

// SHA256Hex hash hex dari data.
func SHA256Hex(data []byte) string {
        h := sha256.Sum256(data)
        return hexEncode(h[:])
}

const hexDigits = "0123456789abcdef"

func hexEncode(b []byte) string {
        out := make([]byte, len(b)*2)
        for i, v := range b {
                out[i*2] = hexDigits[v>>4]
                out[i*2+1] = hexDigits[v&0x0f]
        }
        return string(out)
}
