// olt_snmp.go — provider OLT SNMP via gosnmp (satu-satunya dependensi baru
// v1.2, §8.4: SNMPv2c walk tabel ONU protokol biner yang salah jika ditulis
// sendiri). Profil vendor adalah DATA OID di kode. OID di sini adalah fixture
// yang DIDOKUMENTASIKAN perlu verifikasi perangkat nyata sebelum produksi
// (gerbang §21.5) — bukan kontrak perangkat.
//
// Provider SNMP sengaja tipis: hasil walk dikumpulkan jadi
// map[index]map[oid]nilai lalu diparse oleh ParseSNMPRows yang murni dan
// diuji tanpa jaringan.
package nodara

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

// VendorProfile definisi OID satu vendor. StatusOIDs memetakan nama kolom
// status → OID; kunci "status" wajib: OID status utama berupa int
// (1=online, 2=offline, 3=los, 4=dying_gasp). Kunci opsional "last_change"
// berisi waktu perubahan terakhir (string apa adanya dari perangkat).
type VendorProfile struct {
	Name       string
	StatusOIDs map[string]string
	SerialOID  string
	MACOID     string
	RxOID      string
	TxOID      string
	RxWarnDbm  float64 // ambang peringatan daya optik Rx (dBm)
}

// mapVendorProfiles profil vendor v1.2.
//
// PERLU VERIFIKASI PERANGKAT NYATA SEBELUM PRODUKSI (gerbang §21.5):
//   - "generic": OID enterprise privat 1.3.6.1.4.1.99999 sengaja dipilih
//     sebagai kerangka test/fixture, bukan OID perangkat sungguhan.
//   - "huawei": contoh OID umum keluarga MA5600 yang ditandai komentar
//     butuh verifikasi; jangan dipakai produksi tanpa cek walk asli.
//
// Satuan daya optik (dBm mentah vs dBm×0.01) juga harus dicek per perangkat.
func mapVendorProfiles() map[string]VendorProfile {
	return map[string]VendorProfile{
		"generic": {
			Name: "generic",
			StatusOIDs: map[string]string{
				"status":      "1.3.6.1.4.1.99999.1.1.2.1.1", // fixture test
				"last_change": "1.3.6.1.4.1.99999.1.1.2.1.2", // fixture test
			},
			SerialOID: "1.3.6.1.4.1.99999.1.1.3.1.1", // fixture test
			MACOID:    "1.3.6.1.4.1.99999.1.1.4.1.1", // fixture test
			RxOID:     "1.3.6.1.4.1.99999.1.1.5.1.1", // fixture test
			TxOID:     "1.3.6.1.4.1.99999.1.1.6.1.1", // fixture test
			RxWarnDbm: -25,
		},
		"huawei": {
			Name: "huawei",
			StatusOIDs: map[string]string{
				"status":      "1.3.6.1.4.1.2011.5.14.1.4.1.9",  // butuh verifikasi
				"last_change": "1.3.6.1.4.1.2011.5.14.1.4.1.15", // butuh verifikasi
			},
			SerialOID: "1.3.6.1.4.1.2011.5.14.1.4.1.11", // butuh verifikasi
			MACOID:    "1.3.6.1.4.1.2011.5.14.1.4.1.13", // butuh verifikasi
			RxOID:     "1.3.6.1.4.1.2011.5.14.1.4.1.31", // butuh verifikasi
			TxOID:     "1.3.6.1.4.1.2011.5.14.1.4.1.33", // butuh verifikasi
			RxWarnDbm: -27,
		},
	}
}

// GetVendorProfile mengambil profil vendor berdasar nama (case-insensitive).
func GetVendorProfile(name string) (VendorProfile, bool) {
	if name == "" {
		return VendorProfile{}, false
	}
	p, ok := mapVendorProfiles()[strings.ToLower(strings.TrimSpace(name))]
	return p, ok
}

// snmpStatusFromInt mapping nilai int status → ONUStatus
// (1=online, 2=offline, 3=los, 4=dying_gasp; selain itu unknown).
func snmpStatusFromInt(v int64) ONUStatus {
	switch v {
	case 1:
		return ONUOnline
	case 2:
		return ONUOffline
	case 3:
		return ONULOS
	case 4:
		return ONUDyingGasp
	}
	return ONUUnknown
}

// ParseSNMPRows mengubah hasil walk SNMP (index → oid → nilai string) menjadi
// daftar ONU sesuai profil vendor. Fungsi murni agar testable tanpa jaringan:
// kolom tidak ada atau nilai tidak valid → ONUUnknown/nil, bukan error.
// Hasil diurutkan berdasar index agar deterministik.
func ParseSNMPRows(profile VendorProfile, rows map[string]map[string]string) ([]ONU, error) {
	statusOID := profile.StatusOIDs["status"]
	if statusOID == "" {
		return nil, fmt.Errorf("profil vendor %q tidak memiliki OID status utama", profile.Name)
	}
	lastChangeOID := profile.StatusOIDs["last_change"]

	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	onus := make([]ONU, 0, len(keys))
	for _, idx := range keys {
		vals := rows[idx]
		onu := ONU{Key: idx, Status: ONUUnknown}
		// Index SNMP biasanya "<pon>:<onu>" — bagian sebelum ':' jadi label PON.
		if pon, _, found := strings.Cut(idx, ":"); found && pon != "" {
			onu.PonLabel = pon
		}
		if profile.SerialOID != "" {
			onu.Serial = strings.TrimSpace(vals[profile.SerialOID])
		}
		if profile.MACOID != "" {
			onu.MAC = strings.TrimSpace(vals[profile.MACOID])
		}
		if raw, ok := vals[statusOID]; ok && strings.TrimSpace(raw) != "" {
			if n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil {
				onu.Status = snmpStatusFromInt(n)
			}
		}
		if profile.RxOID != "" {
			onu.RxDbm = snmpParseDbm(vals[profile.RxOID])
		}
		if profile.TxOID != "" {
			onu.TxDbm = snmpParseDbm(vals[profile.TxOID])
		}
		if lastChangeOID != "" {
			if raw := strings.TrimSpace(vals[lastChangeOID]); raw != "" {
				v := raw
				onu.LastChangeAt = &v
			}
		}
		onus = append(onus, onu)
	}
	return onus, nil
}

// snmpParseDbm parse nilai optik SNMP ke *float64 dBm. Nilai kosong atau
// bukan angka → nil (data tidak tersedia), bukan error.
func snmpParseDbm(raw string) *float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return &f
}

// profileOIDList daftar unik OID kolom yang perlu di-walk untuk satu profil.
func profileOIDList(p VendorProfile) []string {
	oids := make([]string, 0, len(p.StatusOIDs)+4)
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimPrefix(strings.TrimSpace(s), ".")
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		oids = append(oids, s)
	}
	for _, s := range p.StatusOIDs {
		add(s)
	}
	add(p.SerialOID)
	add(p.MACOID)
	add(p.RxOID)
	add(p.TxOID)
	return oids
}

// oidSuffix mengambil bagian index dari OID hasil walk (full = base + ".idx").
func oidSuffix(fullOID, baseOID string) string {
	full := strings.TrimPrefix(fullOID, ".")
	base := strings.TrimPrefix(baseOID, ".")
	return strings.TrimPrefix(strings.TrimPrefix(full, base), ".")
}

// pduValueString mengubah nilai PDU SNMP menjadi string untuk parser murni.
// OctetString (serial/MAC) jadi string; angka (Integer, Gauge, Counter,
// TimeTicks, Counter64) diformat desimal.
func pduValueString(pdu gosnmp.SnmpPDU) string {
	if b, ok := pdu.Value.([]byte); ok {
		return string(b)
	}
	if pdu.Value == nil {
		return ""
	}
	return fmt.Sprintf("%v", pdu.Value)
}

// SNMPONUProvider implementasi OLTProvider berbasis SNMPv2c community
// (secret = community dari env NODARA_SECRET_OLT_SNMP). Read-only: hanya
// GetBulk/walk, tidak pernah Set.
type SNMPONUProvider struct {
	Timeout time.Duration // timeout 1 request SNMP; 0 → default 45 detik (§4.11 walk optik lambat)
}

// Fetch menghubungi OLT, walk kolom profil vendor, dan mengembalikan daftar
// ONU. Gagal jaringan → error (pemanggil menutup circuit breaker).
func (p SNMPONUProvider) Fetch(ctx context.Context, cfg SourceConfig, secret string) ([]ONU, error) {
	profile, ok := GetVendorProfile(cfg.VendorProfile)
	if !ok {
		return nil, fmt.Errorf("profil vendor OLT %q tidak dikenal", cfg.VendorProfile)
	}
	if strings.TrimSpace(secret) == "" {
		return nil, fmt.Errorf("community SNMP kosong (secret_ref NODARA_SECRET_OLT_SNMP)")
	}
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, fmt.Errorf("host OLT kosong")
	}
	port := cfg.Port
	if port <= 0 {
		port = 161
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}

	g := &gosnmp.GoSNMP{
		Target:    cfg.Host,
		Port:      uint16(port),
		Community: secret,
		Version:   gosnmp.Version2c,
		Timeout:   timeout,
		Retries:   1,
		Context:   ctx,
	}
	if err := g.Connect(); err != nil {
		return nil, fmt.Errorf("SNMP connect gagal: %v", err)
	}
	defer g.Conn.Close()

	// Kumpulkan hasil walk: index → oid kolom → nilai string.
	rows := map[string]map[string]string{}
	for _, oid := range profileOIDList(profile) {
		err := g.BulkWalk(oid, func(pdu gosnmp.SnmpPDU) error {
			idx := oidSuffix(pdu.Name, oid)
			if idx == "" {
				return nil
			}
			if rows[idx] == nil {
				rows[idx] = map[string]string{}
			}
			rows[idx][oid] = pduValueString(pdu)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("SNMP walk %s gagal: %v", oid, err)
		}
	}
	return ParseSNMPRows(profile, rows)
}

// RxWarning true bila daya optik Rx ONU di bawah ambang profil vendor —
// tampil sebagai peringatan di UI, tidak mengubah warna node (§12 OLT).
func RxWarning(onu ONU, profile VendorProfile) bool {
	return onu.RxDbm != nil && *onu.RxDbm < profile.RxWarnDbm
}
