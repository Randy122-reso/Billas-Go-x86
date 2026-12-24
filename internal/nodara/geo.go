// geo.go — geodesi dan penamaan titik Nodara (§12.10 dokumen rencana):
// jarak haversine, suffix berurutan, kunci cache geocode 5 desimal,
// kode tampil node, singkatan wilayah, dan warisan wilayah titik baru.
package nodara

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// earthRadiusMeters radius bumi konvensi haversine: 6371000 meter.
const earthRadiusMeters = 6371000.0

// HaversineMeters jarak lingkaran besar antara 2 koordinat dalam meter.
func HaversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const deg = math.Pi / 180
	dLat := (lat2 - lat1) * deg
	dLng := (lng2 - lng1) * deg
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*deg)*math.Cos(lat2*deg)*math.Sin(dLng/2)*math.Sin(dLng/2)
	// Clamp agar aman dari galat float pada koordinat identik (a bisa sedikit di atas 1).
	a = math.Min(1, math.Max(0, a))
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(a))
}

// NextSuffix mengembalikan suffix belum terpakai dengan urutan normatif
// "", "A".."Z", lalu "AA","AB", ... (perbandingan case-sensitive persis).
func NextSuffix(used []string) string {
	taken := make(map[string]struct{}, len(used))
	for _, u := range used {
		taken[u] = struct{}{}
	}
	cur := ""
	for {
		if _, ok := taken[cur]; !ok {
			return cur
		}
		cur = nextSuffixStep(cur)
	}
}

// nextSuffixStep melangkah 1 posisi: "" → "A", "Z" → "AA", "AZ" → "BA", "ZZ" → "AAA".
func nextSuffixStep(cur string) string {
	if cur == "" {
		return "A"
	}
	b := []byte(cur)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < 'Z' {
			b[i]++
			return string(b)
		}
		b[i] = 'A'
	}
	return string(b) + "A"
}

// GeocodeKey kunci cache koordinat dibulatkan 5 desimal, deterministik:
// format titik desimal tanpa nol berlebihan, contoh 5.45 tetap "5.45".
func GeocodeKey(v float64) string {
	s := strconv.FormatFloat(v, 'f', 5, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	if s == "" || s == "-" || s == "-0" {
		s = "0"
	}
	return s
}

// DisplayCode menyusun kode tampil node, contoh ("HJB","odp",3) → "HJB-ODP-03"
// dengan nomor urut 2 digit zero-padded.
func DisplayCode(wilayahAbbrev, nodeType string, seq int) string {
	return fmt.Sprintf("%s-%s-%02d", wilayahAbbrev, displayTypeLabel(nodeType), seq)
}

// displayTypeLabel memetakan tipe node ke label kode tampil.
func displayTypeLabel(nodeType string) string {
	switch strings.ToLower(nodeType) {
	case "olt":
		return "OLT"
	case "pon":
		return "PON"
	case "odc":
		return "ODC"
	case "odp":
		return "ODP"
	default:
		return strings.ToUpper(nodeType)
	}
}

// WilayahAbbrev singkatan wilayah untuk kode tampil (contoh "Hujung Barat" → "HJB").
// Aturan: ambil maksimal 3 kata (kata < 3 huruf diabaikan), dari tiap kata diambil
// maksimal 2 huruf konsonan kapital pertama (vokal dilewati), berhenti saat total
// 3 huruf; nama satu kata dilanjutkan sampai 3 huruf (contoh "Barat" → "BRT").
// Hasil kosong menjadi "NODE".
func WilayahAbbrev(wilayah string) string {
	words := strings.Fields(strings.ToUpper(wilayah))
	// Kumpulkan konsonan tiap kata yang memenuhi syarat, maksimal 3 kata.
	type kons struct {
		cons  []rune
		taken int
	}
	ws := []kons{}
	for _, w := range words {
		if len([]rune(w)) < 3 {
			continue // kata pendek diabaikan
		}
		if len(ws) >= 3 {
			break // maksimal 3 kata
		}
		k := kons{}
		for _, r := range w {
			switch r {
			case 'A', 'I', 'U', 'E', 'O':
				continue // bukan konsonan
			default:
				k.cons = append(k.cons, r)
			}
		}
		ws = append(ws, k)
	}

	var out []rune
	// Fase 1: maksimal 2 konsonan per kata, berhenti saat total 3 huruf.
	for i := range ws {
		w := &ws[i]
		for w.taken < len(w.cons) && w.taken < 2 && len(out) < 3 {
			out = append(out, w.cons[w.taken])
			w.taken++
		}
		if len(out) >= 3 {
			break
		}
	}
	if len(out) >= 3 {
		return string(out)
	}
	// Fase 2 (backfill): lanjutkan sisa konsonan kata-kata awal untuk nama pendek.
	for i := range ws {
		w := &ws[i]
		for w.taken < len(w.cons) && len(out) < 3 {
			out = append(out, w.cons[w.taken])
			w.taken++
		}
		if len(out) >= 3 {
			break
		}
	}
	if len(out) == 0 {
		return "NODE"
	}
	return string(out)
}

// WilayahPoint titik pembanding untuk warisan wilayah.
type WilayahPoint struct {
	Wilayah   string
	Manual    bool
	Latitude  float64
	Longitude float64
}

// SuggestWilayah mewarisi wilayah dari titik berwilayah terdekat dalam radius
// (default 300 meter §12.10). Wilayah manual didahulukan: pilih manual terdekat
// yang masih dalam radius; jika tidak ada manual, pilih terdekat biasa.
// Tidak ketemu → ("", false).
func SuggestWilayah(neighbors []WilayahPoint, lat, lng float64, radiusMeters float64) (string, bool) {
	bestManual := ""
	bestManualDist := math.Inf(1)
	bestAny := ""
	bestAnyDist := math.Inf(1)
	for _, p := range neighbors {
		if p.Wilayah == "" {
			continue // titik tanpa wilayah tidak mewarisi
		}
		d := HaversineMeters(lat, lng, p.Latitude, p.Longitude)
		if d > radiusMeters {
			continue // di luar radius
		}
		if p.Manual && d < bestManualDist {
			bestManualDist = d
			bestManual = p.Wilayah
		}
		if d < bestAnyDist {
			bestAnyDist = d
			bestAny = p.Wilayah
		}
	}
	if bestManual != "" {
		return bestManual, true
	}
	if bestAny != "" {
		return bestAny, true
	}
	return "", false
}
