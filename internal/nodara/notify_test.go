// notify_test.go — pesan kanonik, dedup key, cooldown, dan gangguan massal.
package nodara

import (
	"strings"
	"testing"
)

func TestBuildCanonicalMessageNodeDown(t *testing.T) {
	msg := BuildCanonicalMessage("node_down", "HJB-ODP-03", "Hujung Barat", 10, 3, 7,
		"2025-01-02 15:04:05", "fiber ODP putus", "https://app.example.id/", 42)

	if !strings.Contains(msg.Title, "HJB-ODP-03") || !strings.Contains(msg.Title, "Hujung Barat") ||
		!strings.Contains(msg.Title, "diduga down") {
		t.Fatalf("judul harus memuat node, wilayah, dan dugaan down: %q", msg.Title)
	}
	for _, want := range []string{
		"HJB-ODP-03",
		"Hujung Barat",
		"Pelanggan eligible: 10",
		"Online: 3",
		"Offline: 7",
		"Sejak: 2025-01-02 15:04:05",
		"Dugaan penyebab: fiber ODP putus",
		"https://app.example.id/admin/nodara/map?node=42",
	} {
		if !strings.Contains(msg.Body, want) {
			t.Fatalf("body harus memuat %q:\n%s", want, msg.Body)
		}
	}
	if strings.Count(msg.Body, "\n") < 3 {
		t.Fatalf("body wajib multi-baris:\n%s", msg.Body)
	}
}

func TestBuildCanonicalMessageVariasiKind(t *testing.T) {
	up := BuildCanonicalMessage("node_up", "HJB-ODP-03", "", 10, 10, 0, "2025-01-02 16:00:00", "", "", 7)
	if !strings.Contains(up.Title, "pulih online") {
		t.Fatalf("node_up harus pulih online: %q", up.Title)
	}
	if !strings.Contains(up.Body, "/admin/nodara/map?node=7") {
		t.Fatalf("appURL kosong wajib tautan relatif:\n%s", up.Body)
	}
	if strings.Contains(up.Body, "Dugaan penyebab") {
		t.Fatalf("cause kosong tidak boleh ditulis:\n%s", up.Body)
	}

	mass := BuildCanonicalMessage("router_mass_outage", "RTR-01", "Turgak Selatan", 10, 1, 9,
		"2025-01-02 15:04:05", "reboot router", "https://app.example.id", 88)
	if !strings.Contains(mass.Title, "Gangguan massal") || !strings.Contains(mass.Title, "RTR-01") {
		t.Fatalf("judul massal salah: %q", mass.Title)
	}

	rt := BuildCanonicalMessage("router_down", "RTR-01", "", 10, 0, 10, "2025-01-02 15:04:05", "", "", 88)
	if !strings.Contains(rt.Title, "sync putus") {
		t.Fatalf("judul router_down salah: %q", rt.Title)
	}
}

func TestDedupKeyFormatPersis(t *testing.T) {
	if got := DedupKeyNodeDown(3, "2025-01-02 15:04:05"); got != "node-down:3:2025-01-02 15:04:05" {
		t.Fatalf("dedup node-down salah: %q", got)
	}
	if got := DedupKeyNodeUp(12, "2025-01-02 16:00:00"); got != "node-up:12:2025-01-02 16:00:00" {
		t.Fatalf("dedup node-up salah: %q", got)
	}
	if got := DedupKeyRouterDown(9, "2025-01-02 15:30:00"); got != "router-down:9:2025-01-02 15:30:00" {
		t.Fatalf("dedup router-down salah: %q", got)
	}
}

func TestCooldownElapsed(t *testing.T) {
	// 899 detik: masih dalam cooldown 900.
	if CooldownElapsed("2025-01-02 15:00:00", 900, "2025-01-02 15:14:59") {
		t.Fatal("899 detik masih dalam cooldown")
	}
	// 900 detik: tepat lewat (elapsed >= cooldown).
	if !CooldownElapsed("2025-01-02 15:00:00", 900, "2025-01-02 15:15:00") {
		t.Fatal("900 detik harus lewat cooldown")
	}
	// Format salah → false (jangan pernah kirim lebih cepat karena data rusak).
	if CooldownElapsed("bukan-tanggal", 900, "2025-01-02 15:15:00") {
		t.Fatal("format lastSentAt salah harus false")
	}
	if CooldownElapsed("2025-01-02 15:00:00", 900, "salah") {
		t.Fatal("format now salah harus false")
	}
	// Cooldown 0: langsung lewat.
	if !CooldownElapsed("2025-01-02 15:00:00", 0, "2025-01-02 15:00:00") {
		t.Fatal("cooldown 0 langsung lewat")
	}
}

func TestIsMassOutage(t *testing.T) {
	if !IsMassOutage(100, 85, 80) {
		t.Fatal("85 dari 100 (percent 80) harus massal")
	}
	if IsMassOutage(100, 79, 80) {
		t.Fatal("79 dari 100 tidak massal")
	}
	if !IsMassOutage(10, 8, 80) {
		t.Fatal("tepat 80 persen harus massal")
	}
	if IsMassOutage(0, 0, 80) {
		t.Fatal("eligible 0 tidak pernah dianggap massal")
	}
}
