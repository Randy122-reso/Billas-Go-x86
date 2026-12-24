// olt_file.go — provider OLT file-import: import CSV/JSON daftar ONU
// (§12 OLT, §16 upload). Aturan keamanan: batas ukuran 5 MB, parse ketat,
// tidak dieksekusi, formula spreadsheet dinetralkan, dan baris invalid
// dilaporkan per nomor baris.
package nodara

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

// maxONUFileBytes batas upload file ONU (§16: 5 MB).
const maxONUFileBytes int64 = 5 * 1024 * 1024

// RowError laporan satu baris invalid.
type RowError struct {
	Line    int
	Message string
}

// FileOLTProvider implementasi OLTProvider dari ConfigJSON sumber:
// {"format":"csv"|"json","content":"...", "filename":"..."} — caller juga
// boleh membaca file sendiri dan memanggil ParseONUFile langsung.
type FileOLTProvider struct{}

func (FileOLTProvider) Fetch(ctx context.Context, cfg SourceConfig, secret string) ([]ONU, error) {
	if strings.TrimSpace(cfg.ConfigJSON) == "" {
		return nil, fmt.Errorf("config_json sumber OLT file kosong")
	}
	var src struct {
		Format   string `json:"format"`
		Content  string `json:"content"`
		Filename string `json:"filename"`
	}
	if err := json.Unmarshal([]byte(cfg.ConfigJSON), &src); err != nil {
		return nil, fmt.Errorf("config_json sumber OLT file invalid: %v", err)
	}
	if strings.TrimSpace(src.Content) == "" {
		return nil, fmt.Errorf("content file ONU kosong")
	}
	onus, rowErrs, err := parseONUData(src.Filename, src.Format, []byte(src.Content), maxONUFileBytes)
	if err != nil {
		return nil, err
	}
	if len(rowErrs) > 0 {
		return nil, fmt.Errorf("file ONU invalid: %d baris ditolak (baris pertama %d: %s)",
			len(rowErrs), rowErrs[0].Line, rowErrs[0].Message)
	}
	return onus, nil
}

// ParseONUFile mem-parse file ONU (CSV/JSON) dan gagal bila ada baris
// invalid. Format dideteksi dari ekstensi filename, lalu dari isi.
func ParseONUFile(filename string, data []byte, maxBytes int64) ([]ONU, error) {
	onus, rowErrs, err := parseONUData(filename, "", data, maxBytes)
	if err != nil {
		return nil, err
	}
	if len(rowErrs) > 0 {
		return nil, fmt.Errorf("file ONU invalid: %d baris ditolak (baris pertama %d: %s)",
			len(rowErrs), rowErrs[0].Line, rowErrs[0].Message)
	}
	return onus, nil
}

// ParseONUFileReport mem-parse file ONU dan melaporkan baris invalid per
// nomor baris (RowError) tanpa menggagalkan baris sah. Format dideteksi dari
// isi: diawali '[' atau '{' → JSON, selain itu CSV. maxBytes <= 0 memakai
// batas default 5 MB.
func ParseONUFileReport(data []byte, maxBytes int64) ([]ONU, []RowError, error) {
	return parseONUData("", "", data, maxBytes)
}

// parseONUData inti parsing: cek batas ukuran, deteksi format, lalu parse.
func parseONUData(filename, formatHint string, data []byte, maxBytes int64) ([]ONU, []RowError, error) {
	if maxBytes <= 0 {
		maxBytes = maxONUFileBytes
	}
	if int64(len(data)) > maxBytes {
		return nil, nil, fmt.Errorf("file ONU melebihi batas %d byte", maxBytes)
	}

	format := strings.ToLower(strings.TrimSpace(formatHint))
	if format == "" && filename != "" {
		switch strings.ToLower(filepath.Ext(filename)) {
		case ".json":
			format = "json"
		case ".csv", ".txt":
			format = "csv"
		}
	}
	if format == "" {
		// Deteksi isi: buang BOM UTF-8 lalu periksa awalan.
		sniff := bytes.TrimLeft(data, " \t\r\n")
		sniff = bytes.TrimPrefix(sniff, []byte("\ufeff"))
		sniff = bytes.TrimLeft(sniff, " \t\r\n")
		if len(sniff) > 0 && (sniff[0] == '[' || sniff[0] == '{') {
			format = "json"
		} else {
			format = "csv"
		}
	}

	switch format {
	case "json":
		return parseONUJSON(data)
	case "csv":
		return parseONUCSV(data)
	}
	return nil, nil, fmt.Errorf("format file ONU tidak dikenal: %q", formatHint)
}

// parseONUCSV membaca CSV dengan header wajib "onu_key"; kolom lain opsional:
// pon_label, serial, mac, status, rx_dbm, tx_dbm, last_change_at. BOM UTF-8
// di awal di-strip. Baris invalid dilaporkan per nomor baris fisik.
func parseONUCSV(data []byte) ([]ONU, []RowError, error) {
	clean := bytes.TrimPrefix(data, []byte("\ufeff"))
	r := csv.NewReader(bytes.NewReader(clean))
	r.FieldsPerRecord = -1 // jumlah kolom divalidasi manual per baris

	header, err := r.Read()
	if err == io.EOF {
		return nil, nil, fmt.Errorf("file CSV ONU kosong")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("header CSV ONU invalid: %v", err)
	}
	col := map[string]int{}
	for i, name := range header {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))] = i
	}
	if _, ok := col["onu_key"]; !ok {
		return nil, nil, fmt.Errorf("header CSV ONU wajib memuat kolom onu_key")
	}

	var (
		onus []ONU
		errs []RowError
	)
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			// Kerusakan struktur CSV (kutipan liar, dsb): laporkan barisnya
			// dan berhenti — parse ketat, jangan menebak lanjutan berkas.
			line := 0
			var pe *csv.ParseError
			if errors.As(err, &pe) && pe.Line > 0 {
				line = pe.Line
			}
			errs = append(errs, RowError{Line: line, Message: fmt.Sprintf("baris CSV invalid: %v", err)})
			break
		}
		line, _ := r.FieldPos(0)
		if line <= 0 {
			line = len(onus) + len(errs) + 2 // fallback: nomor baris data berikutnya
		}

		get := func(name string) string {
			i, ok := col[name]
			if !ok || i >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[i])
		}

		key := get("onu_key")
		if key == "" {
			errs = append(errs, RowError{Line: line, Message: "kolom onu_key kosong"})
			continue
		}
		rx, rxErr := parseDbmCell(get("rx_dbm"), "rx_dbm")
		if rxErr != nil {
			errs = append(errs, RowError{Line: line, Message: rxErr.Error()})
			continue
		}
		tx, txErr := parseDbmCell(get("tx_dbm"), "tx_dbm")
		if txErr != nil {
			errs = append(errs, RowError{Line: line, Message: txErr.Error()})
			continue
		}

		onu := ONU{
			Key:      NeutralizeFormula(key),
			PonLabel: NeutralizeFormula(get("pon_label")),
			Serial:   NeutralizeFormula(get("serial")),
			MAC:      NeutralizeFormula(get("mac")),
			Status:   parseONUStatusText(get("status")),
			RxDbm:    rx,
			TxDbm:    tx,
		}
		if lc := get("last_change_at"); lc != "" {
			s := NeutralizeFormula(lc)
			onu.LastChangeAt = &s
		}
		onus = append(onus, onu)
	}
	return onus, errs, nil
}

// onuFileJSON bentuk satu entri JSON file ONU; kunci sama dengan kolom CSV.
type onuFileJSON struct {
	Key          string   `json:"onu_key"`
	PonLabel     string   `json:"pon_label"`
	Serial       string   `json:"serial"`
	MAC          string   `json:"mac"`
	Status       string   `json:"status"`
	RxDbm        *float64 `json:"rx_dbm"`
	TxDbm        *float64 `json:"tx_dbm"`
	LastChangeAt string   `json:"last_change_at"`
}

// parseONUJSON membaca array of objects JSON dengan kunci sama seperti CSV.
// Nomor baris dihitung dari offset byte tiap elemen (baris fisik akurat
// untuk JSON yang cukup rapi).
func parseONUJSON(data []byte) ([]ONU, []RowError, error) {
	clean := bytes.TrimPrefix(data, []byte("\ufeff"))
	dec := json.NewDecoder(bytes.NewReader(clean))
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, fmt.Errorf("JSON ONU invalid: %v", err)
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '[' {
		return nil, nil, fmt.Errorf("JSON ONU wajib array of objects")
	}

	var (
		onus []ONU
		errs []RowError
	)
	for dec.More() {
		offAwal := dec.InputOffset()
		var rec onuFileJSON
		decErr := dec.Decode(&rec)
		// Baris dihitung dari akhir elemen ter-decode (elemen sebaris penuh
		// dilaporkan tepat; elemen multi-baris dilaporkan di baris penutupnya).
		line := jsonLine(clean, dec.InputOffset())
		if decErr != nil {
			// Bila decode gagal, pakai offset yang dilaporkan error bila ada,
			// selain itu awal elemen.
			off := offAwal
			var se *json.SyntaxError
			var te *json.UnmarshalTypeError
			if errors.As(decErr, &se) && se.Offset > 0 {
				off = se.Offset
			} else if errors.As(decErr, &te) && te.Offset > 0 {
				off = te.Offset
			}
			errs = append(errs, RowError{Line: jsonLine(clean, off), Message: fmt.Sprintf("entri JSON invalid: %v", decErr)})
			continue
		}
		key := NeutralizeFormula(strings.TrimSpace(rec.Key))
		if key == "" {
			errs = append(errs, RowError{Line: line, Message: "kolom onu_key kosong"})
			continue
		}
		onu := ONU{
			Key:      key,
			PonLabel: NeutralizeFormula(strings.TrimSpace(rec.PonLabel)),
			Serial:   NeutralizeFormula(strings.TrimSpace(rec.Serial)),
			MAC:      NeutralizeFormula(strings.TrimSpace(rec.MAC)),
			Status:   parseONUStatusText(rec.Status),
			RxDbm:    rec.RxDbm,
			TxDbm:    rec.TxDbm,
		}
		if lc := strings.TrimSpace(rec.LastChangeAt); lc != "" {
			s := NeutralizeFormula(lc)
			onu.LastChangeAt = &s
		}
		onus = append(onus, onu)
	}
	return onus, errs, nil
}

// jsonLine perkiraan nomor baris fisik dari offset byte dalam data JSON.
func jsonLine(data []byte, offset int64) int {
	if offset > int64(len(data)) {
		offset = int64(len(data))
	}
	return 1 + bytes.Count(data[:offset], []byte("\n"))
}

// parseDbmCell parse sel angka dBm. Sel kosong → (nil, nil). Apostrof awalan
// (hasil netralisasi saat export) diabaikan bila parse mentah gagal.
func parseDbmCell(raw, column string) (*float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil && strings.HasPrefix(raw, "'") {
		f, err = strconv.ParseFloat(strings.TrimPrefix(raw, "'"), 64)
	}
	if err != nil {
		return nil, fmt.Errorf("kolom %s bukan angka: %q", column, raw)
	}
	return &f, nil
}

// parseONUStatusText memetakan teks status file → ONUStatus. Tak dikenal →
// unknown tanpa error (§12 import; baris tetap sah).
func parseONUStatusText(v string) ONUStatus {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "online":
		return ONUOnline
	case "offline":
		return ONUOffline
	case "los":
		return ONULOS
	case "dying_gasp", "dying gasp":
		return ONUDyingGasp
	}
	return ONUUnknown
}

// NeutralizeFormula menetralkan formula spreadsheet (netralisasi sama dengan
// §12.8): nilai yang diawali '=', '+', '-', atau '@' diawali apostrof agar
// tidak dieksekusi aplikasi spreadsheet saat data diekspor kembali. Nilai
// normal kembali apa adanya. Kolom angka (rx_dbm/tx_dbm) tidak dinetralkan —
// angka negatif sah dan divalidasi ketat.
func NeutralizeFormula(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@':
		return "'" + s
	}
	return s
}
