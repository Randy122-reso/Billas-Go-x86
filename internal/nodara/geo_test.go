// geo_test.go — geodesi, suffix, kunci geocode, kode tampil, singkatan wilayah,
// dan warisan wilayah (§12.10/§18.1: waris radius 300 meter, wilayah manual
// menang, suffix kosong lalu A B C, kunci cache 5 desimal).
package nodara

import (
	"math"
	"testing"
)

// Jarak dikenal: 1 derajat di ekuator ≈ 111194,93 meter untuk radius 6371000.
func TestHaversineMetersSatuDerajat(t *testing.T) {
	want := 111194.93
	if d := HaversineMeters(0, 0, 1, 0); math.Abs(d-want) > 1 {
		t.Fatalf("1 derajat lintang = %.2f m, ingin %.2f ± 1", d, want)
	}
	if d := HaversineMeters(0, 0, 0, 1); math.Abs(d-want) > 1 {
		t.Fatalf("1 derajat bujur ekuator = %.2f m, ingin %.2f ± 1", d, want)
	}
}

// Titik sama → 0 meter; fungsi simetris.
func TestHaversineMetersTitikSamaDanSimetri(t *testing.T) {
	if d := HaversineMeters(-6.2, 106.8, -6.2, 106.8); d != 0 {
		t.Fatalf("jarak titik sama = %.10f, ingin 0", d)
	}
	a := HaversineMeters(-6.2, 106.8, -6.9, 107.6)
	b := HaversineMeters(-6.9, 107.6, -6.2, 106.8)
	if math.Abs(a-b) > 1e-9 {
		t.Fatalf("jarak tidak simetris: %.10f vs %.10f", a, b)
	}
}

// Urutan suffix normatif: "", A..Z, lalu AA, AB; yang terpakai dilewati
// (case-sensitive persis) — Lampiran B.3 "suffix berurutan".
func TestNextSuffixUrutan(t *testing.T) {
	if got := NextSuffix(nil); got != "" {
		t.Fatalf("suffix pertama = %q, ingin kosong", got)
	}
	if got := NextSuffix([]string{""}); got != "A" {
		t.Fatalf("sesudah kosong = %q, ingin A", got)
	}
	if got := NextSuffix([]string{"", "A", "C"}); got != "B" {
		t.Fatalf("lewati C terpakai = %q, ingin B", got)
	}
	// Huruf kecil tidak dianggap terpakai (case-sensitive persis).
	if got := NextSuffix([]string{"", "a"}); got != "A" {
		t.Fatalf("suffix 'a' harus berbeda dari 'A', dapat %q", got)
	}

	used := []string{""}
	for c := 'A'; c <= 'Z'; c++ {
		used = append(used, string(c))
	}
	if got := NextSuffix(used); got != "AA" {
		t.Fatalf("sesudah Z = %q, ingin AA", got)
	}
	used = append(used, "AA")
	if got := NextSuffix(used); got != "AB" {
		t.Fatalf("sesudah AA = %q, ingin AB", got)
	}
}

// Kunci geocode: pembulatan 5 desimal, tanpa nol berlebihan, deterministik.
func TestGeocodeKeyLimaDesimal(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{5.45, "5.45"},
		{5.4500001, "5.45"},
		{5.454, "5.454"},
		{-6.2, "-6.2"},
		{0, "0"},
		{-0.0000001, "0"},
		{106.816666, "106.81667"},
		{-75.123456, "-75.12346"},
	}
	for _, c := range cases {
		if got := GeocodeKey(c.in); got != c.want {
			t.Fatalf("GeocodeKey(%v) = %q, ingin %q", c.in, got, c.want)
		}
	}
	// Koordinat berdekatan dalam 5 desimal berbagi kunci cache yang sama.
	if GeocodeKey(5.45000001) != GeocodeKey(5.45000002) {
		t.Fatalf("kunci koordinat berdekatan harus sama")
	}
}

// Kode tampil normatif: HJB-ODP-03 dan tipe lain.
func TestDisplayCode(t *testing.T) {
	cases := []struct {
		abbr, typ string
		seq       int
		want      string
	}{
		{"HJB", "odp", 3, "HJB-ODP-03"},
		{"HJB", "OLT", 12, "HJB-OLT-12"},
		{"TGS", "pon", 1, "TGS-PON-01"},
		{"ABC", "odc", 0, "ABC-ODC-00"},
	}
	for _, c := range cases {
		if got := DisplayCode(c.abbr, c.typ, c.seq); got != c.want {
			t.Fatalf("DisplayCode(%q,%q,%d) = %q, ingin %q", c.abbr, c.typ, c.seq, got, c.want)
		}
	}
}

// Singkatan wilayah: Hujung Barat → HJB (normatif), kosong → NODE,
// kata pendek diabaikan, nama satu kata diambil sampai 3 konsonan.
func TestWilayahAbbrev(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Hujung Barat", "HJB"},
		{"", "NODE"},
		{"   ", "NODE"},
		{"Turgak Selatan", "TRS"}, // TR dari kata pertama + S dari kata kedua
		{"Barat", "BRT"},
		{"de Paulus", "PLS"},     // kata pendek "de" diabaikan
		{"Kampung RT 04", "KMP"}, // RT dan 04 diabaikan, satu kata memenuhi 3 konsonan
		{"Aue Oui", "NODE"},      // tidak ada konsonan
	}
	for _, c := range cases {
		if got := WilayahAbbrev(c.in); got != c.want {
			t.Fatalf("WilayahAbbrev(%q) = %q, ingin %q", c.in, got, c.want)
		}
	}
}

// Warisan wilayah radius 300 meter (Lampiran B.3 "waris wilayah").
func TestSuggestWilayahRadius(t *testing.T) {
	neighbors := []WilayahPoint{
		{Wilayah: "Hujung Barat", Latitude: 0, Longitude: 0},
		{Wilayah: "", Latitude: 0.0009, Longitude: 0}, // lebih dekat tapi tanpa wilayah, tidak mewarisi
	}
	// Titik baru 120 meter dari titik Hujung Barat → waris Hujung Barat.
	if w, ok := SuggestWilayah(neighbors, 0.001079, 0, 300); !ok || w != "Hujung Barat" {
		t.Fatalf("waris wilayah = %q (%v), ingin Hujung Barat", w, ok)
	}
	// Luar radius 300 meter → tidak mewarisi.
	if w, ok := SuggestWilayah(neighbors, 0.01, 0, 300); ok || w != "" {
		t.Fatalf("di luar radius = %q (%v), ingin kosong/false", w, ok)
	}
	// Tepat di tepi radius (jarak == radius) tetap masuk.
	d := HaversineMeters(0, 0, 0.0005, 0)
	if w, ok := SuggestWilayah(neighbors, 0.0005, 0, d); !ok || w != "Hujung Barat" {
		t.Fatalf("tepi radius = %q (%v), ingin Hujung Barat", w, ok)
	}
	// Sedikit di luar radius (jarak > radius) tidak masuk.
	if w, ok := SuggestWilayah(neighbors, 0.0005, 0, d-0.5); ok || w != "" {
		t.Fatalf("sedikit di luar radius = %q (%v), ingin kosong/false", w, ok)
	}
}

// Wilayah manual didahulukan walau ada titik biasa lebih dekat.
func TestSuggestWilayahManualMenang(t *testing.T) {
	neighbors := []WilayahPoint{
		{Wilayah: "Hujung Barat", Latitude: 0, Longitude: 0}, // lebih dekat, bukan manual
		{Wilayah: "Turgak Baru", Manual: true, Latitude: 0.0005, Longitude: 0},
	}
	if w, ok := SuggestWilayah(neighbors, 0.0002, 0, 300); !ok || w != "Turgak Baru" {
		t.Fatalf("manual harus menang, dapat %q (%v)", w, ok)
	}
	// Manual di luar radius diabaikan: terdekat biasa yang dipakai.
	neighbors = []WilayahPoint{
		{Wilayah: "Hujung Barat", Latitude: 0, Longitude: 0},
		{Wilayah: "Turgak Jauh", Manual: true, Latitude: 0.01, Longitude: 0},
	}
	if w, ok := SuggestWilayah(neighbors, 0.0002, 0, 300); !ok || w != "Hujung Barat" {
		t.Fatalf("manual luar radius harus diabaikan, dapat %q (%v)", w, ok)
	}
}
