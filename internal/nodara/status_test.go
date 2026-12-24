// status_test.go — mesin status Nodara wajib lulus Lampiran B.3 persis,
// termasuk eligible 2 tidak pernah merah, putus bergantian tidak merah sebelum
// burst/hold terpenuhi, dan agregasi induk dari pelanggan (§12.10/§18.1).
package nodara

import "testing"

// inDefault input ber-HasData dengan konfigurasi default.
func inDefault(eligible, online, offline, burst, held int) NodeInput {
	return NodeInput{
		Counts:       Counts{Eligible: eligible, Online: online, Offline: offline},
		BurstOffline: burst,
		HeldSeconds:  held,
		HasData:      true,
	}
}

// Lampiran B.3 — ODP putus penuh: eligible 4, offline 4 serentak, bertahan 30 detik → merah.
func TestNodeStatusMerahPutusPenuh(t *testing.T) {
	got := NodeStatus(inDefault(4, 0, 4, 4, 30), ConfigDefaults())
	if got != "merah" {
		t.Fatalf("putus penuh = %q, ingin merah", got)
	}
}

// Lampiran B.3 — ambang 75 persen: eligible 4, offline 3 serentak, bertahan 30 detik → merah.
func TestNodeStatusMerah75Persen(t *testing.T) {
	got := NodeStatus(inDefault(4, 1, 3, 3, 30), ConfigDefaults())
	if got != "merah" {
		t.Fatalf("75 persen = %q, ingin merah", got)
	}
}

// Lampiran B.3 — di bawah minimum: eligible 2, offline 2 → kuning_tua, tidak pernah merah.
func TestNodeStatusKuningTuaDiBawahMinimum(t *testing.T) {
	got := NodeStatus(inDefault(2, 0, 2, 2, 30), ConfigDefaults())
	if got != "kuning_tua" {
		t.Fatalf("eligible 2 offline 2 = %q, ingin kuning_tua", got)
	}
}

// Lampiran B.3 — sebagian offline: eligible 10, offline 6 → kuning_tua.
func TestNodeStatusKuningTuaSebagian(t *testing.T) {
	got := NodeStatus(inDefault(10, 4, 6, 6, 30), ConfigDefaults())
	if got != "kuning_tua" {
		t.Fatalf("eligible 10 offline 6 = %q, ingin kuning_tua", got)
	}
}

// Lampiran B.3 — putus bergantian: eligible 10, offline 8 terkumpul perlahan
// tanpa burst → bukan merah sampai burst dan hold terpenuhi.
func TestNodeStatusPutusBergantianBukanMerah(t *testing.T) {
	got := NodeStatus(inDefault(10, 2, 8, 5, 600), ConfigDefaults())
	if got == "merah" {
		t.Fatalf("burst < offline tidak boleh merah, dapat %q", got)
	}
	if got != "kuning_tua" {
		t.Fatalf("putus bergantian = %q, ingin kuning_tua", got)
	}
	// Setelah burst dalam jendela mencapai offline dan pola bertahan, menjadi merah.
	got = NodeStatus(inDefault(10, 2, 8, 8, 30), ConfigDefaults())
	if got != "merah" {
		t.Fatalf("burst dan hold terpenuhi = %q, ingin merah", got)
	}
}

// Merah butuh hold minimal: pola baru muncul (hold < RedHoldSeconds) belum merah.
func TestNodeStatusHoldKurangBukanMerah(t *testing.T) {
	got := NodeStatus(inDefault(4, 0, 4, 4, 10), ConfigDefaults())
	if got != "kuning_tua" {
		t.Fatalf("hold 10 detik = %q, ingin kuning_tua", got)
	}
}

// Lampiran B.3 — isolir bukan gangguan: 1 pelanggan isolir keluar denominator,
// sisa 3 eligible semua online → hijau.
func TestNodeStatusHijauIsolirKeluarDenominator(t *testing.T) {
	got := NodeStatus(inDefault(3, 3, 0, 0, 0), ConfigDefaults())
	if got != "hijau" {
		t.Fatalf("eligible 3 online 3 = %q, ingin hijau", got)
	}
}

// Ada offline di bawah 50 persen eligible → kuning biasa.
func TestNodeStatusKuning(t *testing.T) {
	got := NodeStatus(inDefault(10, 8, 2, 2, 5), ConfigDefaults())
	if got != "kuning" {
		t.Fatalf("eligible 10 offline 2 = %q, ingin kuning", got)
	}
}

// HasData false → abu, berapa pun offline-nya (polling gagal tidak mengubah status).
func TestNodeStatusAbuTanpaData(t *testing.T) {
	in := inDefault(10, 0, 10, 10, 600)
	in.HasData = false
	if got := NodeStatus(in, ConfigDefaults()); got != "abu" {
		t.Fatalf("tanpa data = %q, ingin abu", got)
	}
}

// Eligible 0 → abu (belum terpetakan / semua tidak ikut hitung).
func TestNodeStatusAbuEligibleNol(t *testing.T) {
	in := inDefault(0, 0, 0, 0, 0)
	if got := NodeStatus(in, ConfigDefaults()); got != "abu" {
		t.Fatalf("eligible 0 = %q, ingin abu", got)
	}
}

// ConfigDefaults normatif §12.10: 3, 75, 60, 30.
func TestConfigDefaults(t *testing.T) {
	cfg := ConfigDefaults()
	if cfg.RedMinCustomers != 3 || cfg.RedOfflinePercent != 75 ||
		cfg.RedBurstSeconds != 60 || cfg.RedHoldSeconds != 30 {
		t.Fatalf("ConfigDefaults = %+v, ingin 3/75/60/30", cfg)
	}
}

// Lampiran B.3 — induk agregat: ODC membawahi ODP 10 eligible 8 offline serentak
// dua-duanya → agregat 20 eligible 16 offline → ODC merah dari pelanggan langsung.
func TestParentStatusODCMerah(t *testing.T) {
	odp := []NodeInput{
		inDefault(10, 2, 8, 8, 30),
		inDefault(10, 2, 8, 8, 30),
	}
	status, total := ParentStatus(odp, ConfigDefaults())
	if status != "merah" {
		t.Fatalf("ODC agregat = %q, ingin merah", status)
	}
	if total.Eligible != 20 || total.Online != 4 || total.Offline != 16 {
		t.Fatalf("agregat salah: %+v, ingin eligible 20 online 4 offline 16", total)
	}
}

// Induk tanpa data di seluruh anak → abu.
func TestParentStatusTanpaData(t *testing.T) {
	anak := []NodeInput{
		inDefault(10, 10, 0, 0, 0),
		inDefault(10, 10, 0, 0, 0),
	}
	for i := range anak {
		anak[i].HasData = false
	}
	status, total := ParentStatus(anak, ConfigDefaults())
	if status != "abu" {
		t.Fatalf("induk tanpa data = %q, ingin abu", status)
	}
	if total.Eligible != 20 {
		t.Fatalf("total eligible = %d, ingin 20", total.Eligible)
	}
}

// Induk hijau bila seluruh pelanggan di bawahnya online.
func TestParentStatusHijau(t *testing.T) {
	anak := []NodeInput{
		inDefault(7, 7, 0, 0, 0),
		inDefault(5, 5, 0, 0, 0),
	}
	status, total := ParentStatus(anak, ConfigDefaults())
	if status != "hijau" {
		t.Fatalf("induk semua online = %q, ingin hijau", status)
	}
	if total.Eligible != 12 || total.Online != 12 || total.Offline != 0 {
		t.Fatalf("agregat salah: %+v", total)
	}
}

// Gangguan massal: di level router eligible 100 offline 85 serentak mesin status
// tetap menjawab merah; event router_mass_outage dan penekanan notifikasi node
// dihitung di domain, bukan di fungsi murni ini (§12.10).
func TestNodeStatusGangguanMassalTetapMerah(t *testing.T) {
	got := NodeStatus(inDefault(100, 15, 85, 85, 30), ConfigDefaults())
	if got != "merah" {
		t.Fatalf("gangguan massal = %q, ingin merah di mesin status", got)
	}
}
