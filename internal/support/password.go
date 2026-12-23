package support

import "golang.org/x/crypto/bcrypt"

// HashPassword bcrypt cost 12 (§16). Password admin minimal 12 karakter,
// password portal minimal 8 karakter — validasi panjang ada di domain.
func HashPassword(plain string) (string, error) {
        b, err := bcrypt.GenerateFromPassword([]byte(plain), 12)
        return string(b), err
}

// CheckPassword membandingkan password dengan hash bcrypt.
func CheckPassword(hash, plain string) bool {
        return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}
