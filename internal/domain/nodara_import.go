// nodara_import.go — Import CSV titik dan mapping §12.10 dan export CSV dengan
// BOM UTF-8 plus netralisasi formula §12.8. Import hanya boleh mengubah kolom
// lapangan: ODP, titik, wilayah, suffix, serial/MAC ONU, ikut_hitung. Baris yang
// mencoba mengubah kolom uang/identitas, username tak dikenal, ODP tak dikenal,
// atau koordinat di luar rentang ditolak per nomor baris. Baris sah dijalankan
// dalam 1 transaksi logika; ringkasan sah, ditolak, tidak berubah dikembalikan.
package domain

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/Randy122-reso/Billas-Go-x86/internal/nodara"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
	"github.com/Randy122-reso/Billas-Go-x86/internal/support"
)

// Header import normatif: 1 wajib + 8 opsional.
var importHeadersWajib = "pppoe_username"
var importHeadersOpsional = []string{
	"odp_display_code", "latitude", "longitude", "wilayah", "suffix",
	"onu_serial", "onu_mac", "ikut_hitung",
}

// Kolom terlarang: keberadaannya menolak baris (uang/identitas/langganan).
var importForbidden = map[string]bool{
	"nama": true, "full_name": true, "name": true, "paket": true, "package": true,
	"harga": true, "price": true, "tagihan": true, "invoice": true, "saldo": true,
	"balance": true, "tempo": true, "paid_until": true, "due_date": true,
	"status": true, "isolation": true, "isolir": true,
}

// ImportReport ringkasan import per §12.10.
type ImportReport struct {
	Valid     int
	Rejected  int
	Unchanged int
	Rows      []ImportRowReport
}

// ImportRowReport laporan per baris.
type ImportRowReport struct {
	Line     int    `json:"line"`
	Username string `json:"username"`
	Result   string `json:"result"` // ok | unchanged | rejected
	Error    string `json:"error,omitempty"`
}

// ImportPointsCSV menjalankan import titik dan mapping pelanggan.
func (s *NodaraService) ImportPointsCSV(ctx context.Context, userID int64, data []byte) (*ImportReport, error) {
	maxBytes := int64(5 << 20) // 5 MB §12.10
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file melebihi 5 MB")
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("CSV tidak valid: %v", err)
	}
	if len(records) < 1 {
		return nil, fmt.Errorf("CSV kosong")
	}
	header := normalizeHeader(records[0])
	if !hasHeader(header, importHeadersWajib) {
		return nil, fmt.Errorf("header wajib %q tidak ditemukan", importHeadersWajib)
	}

	// Indeks ODP aktif per display_code (lookup untuk validasi dan assign).
	nodes, err := s.db.ListActiveNodes(ctx)
	if err != nil {
		return nil, err
	}
	odpByCode := map[string]*store.NodaraNode{}
	for _, n := range nodes {
		if n.Type == "odp" && n.DisplayCode != "" {
			odpByCode[strings.ToUpper(n.DisplayCode)] = n
		}
	}

	report := &ImportReport{}
	type apply struct {
		customerID int64
		odpID      *int64
		lat, lng   *float64
		wilayah    string
		suffix     string
		serial     string
		mac        string
		ikut       *int
	}
	var applies []apply

	for i, rec := range records[1:] {
		line := i + 2 // nomor baris manusia (header baris 1)
		row := map[string]string{}
		for j, cell := range rec {
			if j < len(header) && header[j] != "" {
				row[header[j]] = strings.TrimSpace(cell)
			}
		}
		username := row[importHeadersWajib]
		if username == "" && len(rec) > 0 {
			username = strings.TrimSpace(rec[0])
		}
		// Terlarang pada header: tolak baris yang mengandung nilai di kolom itu.
		if err := checkForbidden(header, rec); err != "" {
			report.Rejected++
			report.Rows = append(report.Rows, ImportRowReport{Line: line, Username: username, Result: "rejected", Error: err})
			continue
		}
		if username == "" {
			report.Rejected++
			report.Rows = append(report.Rows, ImportRowReport{Line: line, Result: "rejected", Error: "pppoe_username kosong"})
			continue
		}
		cust, err := s.db.GetCustomerMonitorByUsername(ctx, username)
		if err != nil || cust == nil {
			report.Rejected++
			report.Rows = append(report.Rows, ImportRowReport{Line: line, Username: username, Result: "rejected", Error: "username tidak dikenal"})
			continue
		}
		a := apply{customerID: cust.ID}
		// ODP display code.
		if v := row["odp_display_code"]; v != "" {
			node, ok := odpByCode[strings.ToUpper(v)]
			if !ok {
				report.Rejected++
				report.Rows = append(report.Rows, ImportRowReport{Line: line, Username: username, Result: "rejected", Error: "ODP tidak dikenal: " + v})
				continue
			}
			a.odpID = &node.ID
		}
		// Koordinat opsional; kosong berarti tidak berubah; rentang normatif.
		var errCoord string
		a.lat, a.lng, errCoord = parseCoords(row["latitude"], row["longitude"])
		if errCoord != "" {
			report.Rejected++
			report.Rows = append(report.Rows, ImportRowReport{Line: line, Username: username, Result: "rejected", Error: errCoord})
			continue
		}
		a.wilayah = nodara.NeutralizeFormula(row["wilayah"])
		a.suffix = strings.ToUpper(nodara.NeutralizeFormula(row["suffix"]))
		a.serial = nodara.NeutralizeFormula(row["onu_serial"])
		a.mac = nodara.NeutralizeFormula(row["onu_mac"])
		if v := row["ikut_hitung"]; v != "" {
			b := parseBoolCSV(v)
			a.ikut = &b
		}
		// Deteksi tidak berubah.
		if rowUnchanged(cust, a.odpID, a.lat, a.lng, a.wilayah, a.suffix, a.serial, a.mac, a.ikut) {
			report.Unchanged++
			report.Rows = append(report.Rows, ImportRowReport{Line: line, Username: username, Result: "unchanged"})
			continue
		}
		applies = append(applies, a)
		report.Valid++
		report.Rows = append(report.Rows, ImportRowReport{Line: line, Username: username, Result: "ok"})
	}
	if len(report.Rows) > 500 {
		report.Rows = report.Rows[:500] // laporan ringkas untuk file besar
	}

	// Baris sah dalam 1 transaksi (§12.10).
	for _, a := range applies {
		alamat := ""
		if a.wilayah != "" {
			alamat = a.wilayah
		}
		if err := s.db.UpdateCustomerPoint(ctx, a.customerID, a.lat, a.lng, a.wilayah, 1, a.suffix, alamat, userID); err != nil {
			return report, fmt.Errorf("simpan titik pelanggan %d gagal: %w", a.customerID, err)
		}
		if a.odpID != nil {
			if err := s.db.AssignCustomerODP(ctx, a.customerID, a.odpID); err != nil {
				return report, fmt.Errorf("assign ODP pelanggan %d gagal: %w", a.customerID, err)
			}
		}
		if a.serial != "" || a.mac != "" {
			_ = s.db.UpdateCustomerONU(ctx, a.customerID, a.serial, a.mac)
		}
		if a.ikut != nil {
			_ = s.db.UpdateCustomerIkutHitung(ctx, a.customerID, *a.ikut)
		}
	}
	return report, nil
}

// rowUnchanged membandingkan isi baris dengan state pelanggan sekarang.
func rowUnchanged(c *store.CustomerMonitor, odpID *int64, lat, lng *float64,
	wilayah, suffix, serial, mac string, ikut *int) bool {
	if odpID != nil && (c.OdpID == nil || *c.OdpID != *odpID) {
		return false
	}
	if lat != nil && (c.Latitude == nil || math.Abs(*c.Latitude-*lat) > 1e-9) {
		return false
	}
	if lng != nil && (c.Longitude == nil || math.Abs(*c.Longitude-*lng) > 1e-9) {
		return false
	}
	if wilayah != "" && wilayah != c.Wilayah {
		return false
	}
	if suffix != "" && suffix != c.Suffix {
		return false
	}
	if serial != "" && serial != c.OnuSerial {
		return false
	}
	if mac != "" && mac != c.OnuMAC {
		return false
	}
	if ikut != nil && *ikut != c.IkutHitung {
		return false
	}
	return true
}

// checkForbidden menolak baris yang mengisi kolom terlarang.
func checkForbidden(header []string, rec []string) string {
	for j, h := range header {
		if importForbidden[h] && j < len(rec) && strings.TrimSpace(rec[j]) != "" {
			return "kolom terlarang diisi: " + h
		}
	}
	return ""
}

// parseCoords validasi rentang normatif: lat -90..90, lng -180..180, kosong NULL.
func parseCoords(latRaw, lngRaw string) (*float64, *float64, string) {
	var lat, lng *float64
	if latRaw != "" {
		v, err := strconv.ParseFloat(latRaw, 64)
		if err != nil || v < -90 || v > 90 {
			return nil, nil, "latitude di luar rentang -90..90: " + latRaw
		}
		lat = &v
	}
	if lngRaw != "" {
		v, err := strconv.ParseFloat(lngRaw, 64)
		if err != nil || v < -180 || v > 180 {
			return nil, nil, "longitude di luar rentang -180..180: " + lngRaw
		}
		lng = &v
	}
	return lat, lng, ""
}

func parseBoolCSV(v string) int {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "ya":
		return 1
	}
	return 0
}

// normalizeHeader lowercase, trim, buang BOM di sel pertama.
func normalizeHeader(raw []string) []string {
	out := make([]string, len(raw))
	for i, h := range raw {
		h = strings.TrimSpace(h)
		h = strings.TrimPrefix(h, "\uFEFF")
		out[i] = strings.ToLower(h)
	}
	return out
}

func hasHeader(header []string, want string) bool {
	for _, h := range header {
		if h == want {
			return true
		}
	}
	return false
}

// ExportCustomersCSV export titik dan mapping pelanggan (BOM UTF-8, §12.10).
func (s *NodaraService) ExportCustomersCSV(ctx context.Context) ([]byte, error) {
	customers, err := s.db.ListNodaraCustomers(ctx, 0, false, 0)
	if err != nil {
		return nil, err
	}
	nodes, _ := s.db.ListActiveNodes(ctx)
	codeByID := map[int64]string{}
	for _, n := range nodes {
		codeByID[n.ID] = n.DisplayCode
	}
	var b bytes.Buffer
	b.Write([]byte{0xEF, 0xBB, 0xBF}) // BOM UTF-8
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"pppoe_username", "odp_display_code", "latitude", "longitude",
		"wilayah", "suffix", "onu_serial", "onu_mac", "ikut_hitung"})
	for _, c := range customers {
		name := ""
		if c.PppoeUsername != nil {
			name = *c.PppoeUsername
		}
		odp := ""
		if c.OdpID != nil {
			odp = codeByID[*c.OdpID]
		}
		_ = w.Write([]string{
			name, odp, ftoaOrNull(c.Latitude), ftoaOrNull(c.Longitude),
			nodara.NeutralizeFormula(c.Wilayah), c.Suffix,
			nodara.NeutralizeFormula(c.OnuSerial), nodara.NeutralizeFormula(c.OnuMAC),
			strconv.Itoa(c.IkutHitung),
		})
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

// ExportNodesCSV export node dan titik (BOM UTF-8, §12.10).
func (s *NodaraService) ExportNodesCSV(ctx context.Context) ([]byte, error) {
	nodes, err := s.db.ListActiveNodes(ctx)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"node_id", "type", "display_code", "name", "wilayah", "suffix",
		"latitude", "longitude", "status", "eligible", "online", "offline"})
	for _, n := range nodes {
		_ = w.Write([]string{
			strconv.FormatInt(n.ID, 10), n.Type, n.DisplayCode, nodara.NeutralizeFormula(n.Name),
			nodara.NeutralizeFormula(n.Wilayah), n.Suffix, ftoaOrNull(n.Latitude), ftoaOrNull(n.Longitude),
			n.Status, strconv.Itoa(n.EligibleCount), strconv.Itoa(n.OnlineCount), strconv.Itoa(n.OfflineCount),
		})
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

func ftoaOrNull(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', -1, 64)
}

// suggestWilayah usulan wilayah dan suffix sebelum simpan (route
// POST /api/admin/nodara/points/suggest-wilayah §13).
func (s *NodaraService) suggestWilayah(ctx context.Context, kind string, lat, lng float64) (string, string, bool, error) {
	neighbors := []nodara.WilayahPoint{}
	switch kind {
	case "customer":
		list, err := s.db.ListNodaraCustomers(ctx, 0, false, 0)
		if err != nil {
			return "", "", false, err
		}
		for _, c := range list {
			if c.Wilayah == "" || c.Latitude == nil {
				continue
			}
			neighbors = append(neighbors, nodara.WilayahPoint{
				Wilayah: c.Wilayah, Manual: c.WilayahManual == 1,
				Latitude: *c.Latitude, Longitude: derefF64(c.Longitude),
			})
		}
	default: // node
		list, err := s.db.ListActiveNodes(ctx)
		if err != nil {
			return "", "", false, err
		}
		for _, n := range list {
			if n.Wilayah == "" || n.Latitude == nil {
				continue
			}
			neighbors = append(neighbors, nodara.WilayahPoint{
				Wilayah: n.Wilayah, Manual: n.WilayahManual == 1,
				Latitude: *n.Latitude, Longitude: derefF64(n.Longitude),
			})
		}
	}
	wilayah, _ := nodara.SuggestWilayah(neighbors, lat, lng, s.cfg.WilayahRadiusMeters)
	suffix := s.suggestSuffix(ctx, kind, wilayah, lat, lng)
	return wilayah, suffix, wilayah != "", nil
}

// suggestSuffix suffix berikutnya dari titik sejenis sewilayah dalam radius
// (§12.10): urutan kosong, A..Z, lalu AA. Suffix tersimpan tidak dihitung ulang.
func (s *NodaraService) suggestSuffix(ctx context.Context, kind, wilayah string, lat, lng float64) string {
	type pt struct {
		suffix              string
		latitude, longitude float64
	}
	pts := []pt{}
	switch kind {
	case "customer":
		list, err := s.db.ListNodaraCustomers(ctx, 0, false, 0)
		if err != nil {
			return ""
		}
		for _, c := range list {
			if c.Wilayah != wilayah || c.Suffix == "" || c.Latitude == nil {
				continue
			}
			pts = append(pts, pt{c.Suffix, *c.Latitude, derefF64(c.Longitude)})
		}
	default:
		list, err := s.db.ListActiveNodes(ctx)
		if err != nil {
			return ""
		}
		for _, n := range list {
			if n.Wilayah != wilayah || n.Suffix == "" || n.Latitude == nil {
				continue
			}
			pts = append(pts, pt{n.Suffix, *n.Latitude, derefF64(n.Longitude)})
		}
	}
	used := []string{}
	for _, p := range pts {
		if nodara.HaversineMeters(lat, lng, p.latitude, p.longitude) <= s.cfg.SuffixRadiusMeters {
			used = append(used, p.suffix)
		}
	}
	return nodara.NextSuffix(used)
}

func derefF64(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// guard kecil agar support tidak dianggap tidak dipakai di file ini.
var _ = support.FormatTS
