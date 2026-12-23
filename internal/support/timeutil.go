// Waktu selalu Asia/Jakarta (§5 prinsip 9). tzdata di-embed lewat import
// time/tzdata di cmd/billas supaya zona dikenal tanpa file zona di image scratch.
package support

import (
        "fmt"
        "time"
)

// Loc zona waktu bisnis.
var Loc = jakarta()

func jakarta() *time.Location {
        loc, err := time.LoadLocation("Asia/Jakarta")
        if err != nil {
                return time.FixedZone("WIB", 7*3600)
        }
        return loc
}

// Now waktu sekarang di Asia/Jakarta.
func Now() time.Time { return time.Now().In(Loc) }

// Today tanggal bisnis hari ini (YYYY-MM-DD).
func Today() string { return Now().Format("2006-01-02") }

// FormatTS timestamp TEXT YYYY-MM-DD HH:MM:SS (§11.1).
func FormatTS(t time.Time) string { return t.In(Loc).Format("2006-01-02 15:04:05") }

// ParseTS mengurai timestamp TEXT.
func ParseTS(s string) (time.Time, error) {
        return time.ParseInLocation("2006-01-02 15:04:05", s, Loc)
}

// FormatDate tanggal bisnis YYYY-MM-DD.
func FormatDate(t time.Time) string { return t.In(Loc).Format("2006-01-02") }

// ParseDate mengurai tanggal bisnis.
func ParseDate(s string) (time.Time, error) {
        return time.ParseInLocation("2006-01-02", s, Loc)
}

// DateOnly memotong jam ke 00:00:00 lokal.
func DateOnly(t time.Time) time.Time {
        return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Loc)
}

var bulanIndo = []string{
        "Januari", "Februari", "Maret", "April", "Mei", "Juni",
        "Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

// TanggalIndo memformat tanggal bisnis: 22 Desember 2026 (§15.1).
func TanggalIndo(dateStr string) string {
        t, err := ParseDate(dateStr)
        if err != nil {
                return dateStr
        }
        return fmt.Sprintf("%d %s %d", t.Day(), bulanIndo[int(t.Month())-1], t.Year())
}

// TanggalWaktuIndo memformat timestamp: 22 Desember 2026 15.04 (§15.1).
func TanggalWaktuIndo(ts string) string {
        t, err := ParseTS(ts)
        if err != nil {
                return ts
        }
        return fmt.Sprintf("%d %s %d %02d.%02d", t.Day(), bulanIndo[int(t.Month())-1], t.Year(), t.Hour(), t.Minute())
}

// AddDays menambah n hari pada tanggal.
func AddDays(t time.Time, n int) time.Time { return t.AddDate(0, 0, n) }

// LastDayOfMonth hari terakhir bulan.
func LastDayOfMonth(year int, month time.Month) int {
        return time.Date(year, month+1, 0, 0, 0, 0, 0, Loc).Day()
}
