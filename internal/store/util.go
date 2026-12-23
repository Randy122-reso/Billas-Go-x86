package store

import (
        "math/rand"

        "github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// clockNow timestamp TEXT Asia/Jakarta untuk kolom created_at/updated_at.
func clockNow() string { return support.FormatTS(support.Now()) }

// backoffDelay base * 2^attempts dengan jitter ±20% (§16).
func backoffDelay(base, attempts int) int {
        if base <= 0 {
                base = 60
        }
        d := base
        for i := 0; i < attempts && d < 86400; i++ {
                d *= 2
        }
        jitter := d / 5
        if jitter > 0 {
                d += rand.Intn(2*jitter) - jitter
        }
        if d < 1 {
                d = 1
        }
        return d
}
