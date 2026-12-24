// olt_test.go — pencocokan ONU, label kepastian, circuit breaker, parser
// SNMP murni, dan parser file ONU CSV/JSON.
package nodara

import (
	"strings"
	"testing"
	"time"
)

func fptr(f float64) *float64 { return &f }

func sptr(s string) *string { return &s }

func TestMatchONUsSerialMACManual(t *testing.T) {
	onus := []ONU{
		{Key: "1", Serial: "HWTC ABCD", MAC: "AA:BB:CC:DD:EE:01", Status: ONUOnline, RxDbm: fptr(-23.5)},
		{Key: "2", MAC: "AA-BB-CC-DD-EE-02", Status: ONUOffline},
		{Key: "3", Serial: "ZTE-XXX", Status: ONULOS},
		{Key: "4", Status: ONUDyingGasp},
	}
	customers := []CustomerONURef{
		{CustomerID: 101, Serial: "hwtc abcd"}, // cocok serial (case-insensitive)
		{CustomerID: 102, MAC: "aabbccddee02"}, // cocok MAC ternormalisasi
		{CustomerID: 103, Serial: "ZTE-XXX"},   // ikatan manual admin
	}
	ms := MatchONUs(onus, customers)
	if len(ms) != 4 {
		t.Fatalf("jumlah match salah: %d", len(ms))
	}
	if ms[0].CustomerID == nil || *ms[0].CustomerID != 101 {
		t.Fatalf("ONU 1 harus cocok pelanggan 101 lewat serial: %v", ms[0].CustomerID)
	}
	if ms[1].CustomerID == nil || *ms[1].CustomerID != 102 {
		t.Fatalf("ONU 2 harus cocok pelanggan 102 lewat MAC: %v", ms[1].CustomerID)
	}
	if ms[2].CustomerID == nil || *ms[2].CustomerID != 103 {
		t.Fatalf("ONU 3 harus cocok ikatan manual 103: %v", ms[2].CustomerID)
	}
	if ms[3].CustomerID != nil {
		t.Fatalf("ONU 4 tanpa pasangan wajib jadi temuan OLT: %v", *ms[3].CustomerID)
	}
}

func TestMatchONUsSerialDiprioritaskan(t *testing.T) {
	onus := []ONU{{Key: "1", Serial: "S1", MAC: "aa:bb:cc:00:00:02"}}
	customers := []CustomerONURef{
		{CustomerID: 7, MAC: "aabbcc000002"},
		{CustomerID: 8, Serial: "s1"},
	}
	ms := MatchONUs(onus, customers)
	if ms[0].CustomerID == nil || *ms[0].CustomerID != 8 {
		t.Fatalf("serial harus menang meski MAC cocok pelanggan lain: %v", ms[0].CustomerID)
	}
}

func TestMatchONUsSatuPelangganSatuONU(t *testing.T) {
	onus := []ONU{{Key: "1", Serial: "S1"}, {Key: "2", Serial: "S1"}}
	customers := []CustomerONURef{{CustomerID: 5, Serial: "S1"}}
	ms := MatchONUs(onus, customers)
	if ms[0].CustomerID == nil || *ms[0].CustomerID != 5 {
		t.Fatalf("pelanggan 5 harus cocok ONU pertama: %v", ms[0].CustomerID)
	}
	if ms[1].CustomerID != nil {
		t.Fatalf("pelanggan sudah terpakai, ONU kedua jadi temuan: %v", *ms[1].CustomerID)
	}
}

func TestNormalizeONUMAC(t *testing.T) {
	if got := NormalizeONUMAC("AA:BB:CC:DD:EE:FF"); got != "aabbccddeeff" {
		t.Fatalf("normalisasi titik dua salah: %q", got)
	}
	if got := NormalizeONUMAC("AA-BB-CC-DD-EE-FF"); got != "aabbccddeeff" {
		t.Fatalf("normalisasi strip salah: %q", got)
	}
	if got := NormalizeONUMAC("AABB.CCDD.EEFF"); got != "aabbccddeeff" {
		t.Fatalf("normalisasi titik salah: %q", got)
	}
	if NormalizeONUMAC("") != "" {
		t.Fatal("kosong tetap kosong")
	}
}

func TestCertaintyLabelSemuaCabang(t *testing.T) {
	los := ONU{Status: ONULOS}
	online := ONU{Status: ONUOnline}
	dg := ONU{Status: ONUDyingGasp}
	off := ONU{Status: ONUOffline}
	unk := ONU{Status: ONUUnknown}
	kosong := ONU{Status: ""}
	kasus := []struct {
		pppoeOnline bool
		onu         *ONU
		want        string
	}{
		{true, nil, "Sesuai"},
		{true, &los, "Sesuai"},
		{false, nil, "Diduga down dari PPPoE"},
		{false, &unk, "Diduga down dari PPPoE"},
		{false, &kosong, "Diduga down dari PPPoE"},
		{false, &los, "ONU LOS serentak, dugaan kuat fiber putus"},
		{false, &online, "ONU online, cek router pelanggan"},
		{false, &dg, "ONU dying gasp, dugaan listrik padam"},
		{false, &off, "ONU offline"},
	}
	for _, k := range kasus {
		if got := CertaintyLabel(k.pppoeOnline, k.onu); got != k.want {
			t.Fatalf("pppoeOnline=%v status=%q: want %q dapat %q", k.pppoeOnline, statusOf(k.onu), k.want, got)
		}
	}
}

func statusOf(o *ONU) ONUStatus {
	if o == nil {
		return "(nil)"
	}
	return o.Status
}

func TestCircuitBreakerTransisi(t *testing.T) {
	base := time.Date(2025, 1, 2, 15, 0, 0, 0, time.UTC)
	cb := &CircuitBreaker{FailureThreshold: 2, OpenSeconds: 300}

	if !cb.Allow(base) {
		t.Fatal("kondisi awal harus allow")
	}
	cb.RecordFailure(base)
	if !cb.Allow(base) {
		t.Fatal("1 gagal < threshold 2 masih allow")
	}
	cb.RecordFailure(base.Add(time.Second))
	if cb.Allow(base.Add(time.Second)) {
		t.Fatal("threshold tercapai harus terbuka")
	}
	if cb.Allow(base.Add(time.Second + 299*time.Second)) {
		t.Fatal("299 detik setelah gagal terakhir masih terbuka")
	}
	if !cb.Allow(base.Add(time.Second + 300*time.Second)) {
		t.Fatal("300 detik setelah gagal terakhir harus mencoba lagi")
	}
	// Sukses menutup breaker dan reset penghitung.
	cb.RecordFailure(base.Add(time.Hour))
	cb.RecordFailure(base.Add(time.Hour + time.Second)) // terbuka lagi
	cb.RecordSuccess()
	if !cb.Allow(base.Add(time.Hour + time.Second)) {
		t.Fatal("sukses harus menutup breaker")
	}
}

func TestCircuitBreakerDefaultGagalPertama(t *testing.T) {
	// Zero value: threshold default 1 (gagal pertama membuka), open default 300.
	base := time.Date(2025, 1, 2, 15, 0, 0, 0, time.UTC)
	cb := &CircuitBreaker{}
	if !cb.Allow(base) {
		t.Fatal("awal harus allow")
	}
	cb.RecordFailure(base)
	if cb.Allow(base.Add(time.Second)) {
		t.Fatal("gagal pertama harus membuka breaker default")
	}
	if !cb.Allow(base.Add(300 * time.Second)) {
		t.Fatal("default open 300 detik")
	}

	cb2 := NewCircuitBreaker(0, 0)
	if cb2.FailureThreshold != 1 || cb2.OpenSeconds != 300 {
		t.Fatalf("konstruktor default salah: %d/%d", cb2.FailureThreshold, cb2.OpenSeconds)
	}
}

func TestGetVendorProfile(t *testing.T) {
	if _, ok := GetVendorProfile("generic"); !ok {
		t.Fatal("profil generic harus ada")
	}
	if _, ok := GetVendorProfile("HUAWEI"); !ok {
		t.Fatal("pencarian profil case-insensitive")
	}
	if _, ok := GetVendorProfile("cisco"); ok {
		t.Fatal("profil tak dikenal tidak boleh ada")
	}
	if _, ok := GetVendorProfile(""); ok {
		t.Fatal("nama kosong tidak boleh ada")
	}
}

func TestParseSNMPRows(t *testing.T) {
	profile, ok := GetVendorProfile("generic")
	if !ok {
		t.Fatal("profil generic harus ada")
	}
	rows := map[string]map[string]string{
		"0/1:2": {profile.StatusOIDs["status"]: "3"},
		"0/1:1": {
			profile.StatusOIDs["status"]:      "1",
			profile.SerialOID:                 "GPONABC",
			profile.RxOID:                     "-23.5",
			profile.TxOID:                     "2.1",
			profile.StatusOIDs["last_change"]: "2025-01-02 15:04:05",
		},
		"0/1:3": {profile.StatusOIDs["status"]: "4", profile.MACOID: "aa:bb:cc:dd:ee:ff"},
		"0/1:4": {profile.StatusOIDs["status"]: "99"},        // nilai tak dikenal
		"0/1:5": {},                                          // tanpa kolom status
		"0/1:6": {profile.StatusOIDs["status"]: "bukan-int"}, // bukan angka
	}
	onus, err := ParseSNMPRows(profile, rows)
	if err != nil {
		t.Fatalf("parse harus sukses: %v", err)
	}
	if len(onus) != 6 {
		t.Fatalf("jumlah ONU salah: %d", len(onus))
	}
	if onus[0].Key != "0/1:1" {
		t.Fatalf("hasil harus terurut index: %q", onus[0].Key)
	}

	o1 := onus[0]
	if o1.Status != ONUOnline || o1.Serial != "GPONABC" || o1.PonLabel != "0/1" {
		t.Fatalf("ONU 1 salah: %+v", o1)
	}
	if o1.RxDbm == nil || *o1.RxDbm != -23.5 || o1.TxDbm == nil || *o1.TxDbm != 2.1 {
		t.Fatalf("daya optik ONU 1 salah: %+v", o1)
	}
	if o1.LastChangeAt == nil || *o1.LastChangeAt != "2025-01-02 15:04:05" {
		t.Fatalf("last change ONU 1 salah: %v", o1.LastChangeAt)
	}
	if onus[1].Status != ONULOS {
		t.Fatalf("status int 3 harus los: %q", onus[1].Status)
	}
	if onus[2].Status != ONUDyingGasp || onus[2].MAC != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("ONU 3 salah: %+v", onus[2])
	}
	if onus[3].Status != ONUUnknown {
		t.Fatalf("status 99 harus unknown: %q", onus[3].Status)
	}
	if onus[4].Status != ONUUnknown || onus[4].RxDbm != nil {
		t.Fatalf("baris kosong harus unknown tanpa rx: %+v", onus[4])
	}
	if onus[5].Status != ONUUnknown {
		t.Fatalf("status non-int harus unknown: %q", onus[5].Status)
	}
}

func TestParseSNMPRowsProfilTanpaStatusOID(t *testing.T) {
	if _, err := ParseSNMPRows(VendorProfile{Name: "rusak"}, map[string]map[string]string{}); err == nil {
		t.Fatal("profil tanpa OID status utama harus error")
	}
}

func TestRxWarning(t *testing.T) {
	profile, _ := GetVendorProfile("generic")
	if !RxWarning(ONU{RxDbm: fptr(-26)}, profile) {
		t.Fatal("-26 < -25 harus peringatan")
	}
	if RxWarning(ONU{RxDbm: fptr(-24)}, profile) {
		t.Fatal("-24 >= -25 tidak peringatan")
	}
	if RxWarning(ONU{}, profile) {
		t.Fatal("Rx nil tidak peringatan")
	}
}

func TestParseONUFileReportCSV(t *testing.T) {
	data := []byte("\ufeff" + `onu_key,pon_label,serial,mac,status,rx_dbm,tx_dbm,last_change_at
1,0/1,GPON1,aabbccddeeff01,online,-24.5,2.0,2025-01-02 15:04:05
2,0/1,GPON2,aabbccddeeff02,los
,0/2,GPON3,,offline
4,0/2,GPON4,,status aneh,angka
5,0/3,GPON5,,,
6,0/3,GPON6,,"dying gasp"
`)
	onus, errs, err := ParseONUFileReport(data, 0)
	if err != nil {
		t.Fatalf("report harus sukses: %v", err)
	}
	if len(errs) != 2 {
		t.Fatalf("harus 2 baris ditolak, dapat %v", errs)
	}
	if errs[0].Line != 4 || !strings.Contains(errs[0].Message, "onu_key") {
		t.Fatalf("baris 4 (onu_key kosong) harus dilaporkan: %+v", errs[0])
	}
	if errs[1].Line != 5 || !strings.Contains(errs[1].Message, "rx_dbm") {
		t.Fatalf("baris 5 (rx bukan angka) harus dilaporkan: %+v", errs[1])
	}
	if len(onus) != 4 {
		t.Fatalf("harus 4 ONU sah, dapat %d", len(onus))
	}
	if onus[0].Status != ONUOnline || onus[0].RxDbm == nil || *onus[0].RxDbm != -24.5 {
		t.Fatalf("ONU 1 salah: %+v", onus[0])
	}
	if onus[0].LastChangeAt == nil || *onus[0].LastChangeAt != "2025-01-02 15:04:05" {
		t.Fatalf("last change ONU 1 salah: %v", onus[0].LastChangeAt)
	}
	if onus[1].Status != ONULOS {
		t.Fatalf("status los salah: %q", onus[1].Status)
	}
	if onus[2].Status != ONUUnknown {
		t.Fatalf("status tak dikenal harus unknown tanpa error: %q", onus[2].Status)
	}
	if onus[3].Status != ONUDyingGasp {
		t.Fatalf("'dying gasp' harus dikenali: %q", onus[3].Status)
	}
}

func TestParseONUFileFormulaDinetralkan(t *testing.T) {
	data := []byte(`onu_key,serial,mac
1,=cmd|' /C calc'!A1,aabbccddeeff01
2,+HACK,aabbccddeeff02
3,@IMPORT,aabbccddeeff03
`)
	onus, errs, err := ParseONUFileReport(data, 0)
	if err != nil || len(errs) != 0 {
		t.Fatalf("baris formula tetap sah: %v / %v", err, errs)
	}
	if onus[0].Serial != "'=cmd|' /C calc'!A1" {
		t.Fatalf("formula = harus diawali apostrof: %q", onus[0].Serial)
	}
	if onus[1].Serial != "'+HACK" {
		t.Fatalf("formula + harus diawali apostrof: %q", onus[1].Serial)
	}
	if onus[2].Serial != "'@IMPORT" {
		t.Fatalf("formula @ harus diawali apostrof: %q", onus[2].Serial)
	}
	// Angka negatif di kolom angka tidak dinetralkan (nilai sah).
	data2 := []byte("onu_key,rx_dbm\n1,-24.5\n")
	onus2, _, err2 := ParseONUFileReport(data2, 0)
	if err2 != nil || len(onus2) != 1 || onus2[0].RxDbm == nil || *onus2[0].RxDbm != -24.5 {
		t.Fatalf("rx negatif sah: %v", err2)
	}
}

func TestParseONUFileReportJSON(t *testing.T) {
	data := []byte(`[
{"onu_key": "1", "serial": "GPON1", "status": "online", "rx_dbm": -24.5},
{"onu_key": "", "status": "offline"},
{"onu_key": "3", "mac": "AA:BB:CC:DD:EE:03", "status": "dying_gasp"}
]`)
	onus, errs, err := ParseONUFileReport(data, 0)
	if err != nil {
		t.Fatalf("report JSON harus sukses: %v", err)
	}
	if len(errs) != 1 {
		t.Fatalf("harus 1 entri ditolak: %v", errs)
	}
	if errs[0].Line != 3 {
		t.Fatalf("entri kosong ada di baris 3: %+v", errs[0])
	}
	if len(onus) != 2 {
		t.Fatalf("harus 2 ONU sah: %d", len(onus))
	}
	if onus[0].RxDbm == nil || *onus[0].RxDbm != -24.5 || onus[0].Status != ONUOnline {
		t.Fatalf("ONU JSON 1 salah: %+v", onus[0])
	}
	if onus[1].Status != ONUDyingGasp {
		t.Fatalf("ONU JSON 2 salah: %+v", onus[1])
	}
}

func TestParseONUFileHeaderWajibOnuKey(t *testing.T) {
	_, _, err := ParseONUFileReport([]byte("serial,mac\nx,y\n"), 0)
	if err == nil || !strings.Contains(err.Error(), "onu_key") {
		t.Fatalf("header tanpa onu_key harus ditolak: %v", err)
	}
	_, _, err = ParseONUFileReport([]byte(""), 0)
	if err == nil {
		t.Fatal("CSV kosong harus ditolak")
	}
}

func TestParseONUFileBatasUkuran(t *testing.T) {
	data := []byte("onu_key\n1\n")
	if _, _, err := ParseONUFileReport(data, 5); err == nil || !strings.Contains(err.Error(), "batas") {
		t.Fatalf("ukuran > maxBytes harus ditolak: %v", err)
	}
	if _, err := ParseONUFile("onu.csv", data, 5); err == nil || !strings.Contains(err.Error(), "batas") {
		t.Fatalf("ukuran > maxBytes harus ditolak: %v", err)
	}
	if _, _, err := ParseONUFileReport(data, 0); err != nil {
		t.Fatalf("maxBytes 0 memakai default 5 MB: %v", err)
	}
}

func TestParseONUFileFormatDeteksi(t *testing.T) {
	// Ekstensi .json dipercaya.
	j, err := ParseONUFile("onu.json", []byte(`[{"onu_key":"9","status":"los"}]`), 0)
	if err != nil || len(j) != 1 || j[0].Status != ONULOS {
		t.Fatalf("json via ekstensi gagal: %v", err)
	}
	// JSON tanpa ekstensi terdeteksi dari isi.
	j2, _, err2 := ParseONUFileReport([]byte(`[{"onu_key":"9"}]`), 0)
	if err2 != nil || len(j2) != 1 {
		t.Fatalf("json via isi gagal: %v", err2)
	}
	// CSV via ekstensi.
	c, err3 := ParseONUFile("onu.csv", []byte("onu_key\n1\n"), 0)
	if err3 != nil || len(c) != 1 || c[0].Key != "1" {
		t.Fatalf("csv via ekstensi gagal: %v", err3)
	}
}

func TestParseONUFileGagalAdaBarisInvalid(t *testing.T) {
	data := []byte("onu_key,rx_dbm\n1,-24.5\n2,xx\n")
	if _, err := ParseONUFile("onu.csv", data, 0); err == nil {
		t.Fatal("ParseONUFile wajib gagal bila ada baris invalid")
	}
	ok, err := ParseONUFile("onu.csv", []byte("onu_key,rx_dbm\n1,-24.5\n"), 0)
	if err != nil || len(ok) != 1 {
		t.Fatalf("baris sah harus sukses: %v", err)
	}
}

func TestFileOLTProviderFetch(t *testing.T) {
	p := FileOLTProvider{}
	cfg := SourceConfig{VendorProfile: "file-import", ConfigJSON: `{"format":"csv","content":"onu_key,serial\n1,GPON1\n"}`}
	onus, err := p.Fetch(nil, cfg, "")
	if err != nil {
		t.Fatalf("fetch harus sukses: %v", err)
	}
	if len(onus) != 1 || onus[0].Serial != "GPON1" {
		t.Fatalf("hasil fetch salah: %+v", onus)
	}
	if _, err := p.Fetch(nil, SourceConfig{}, ""); err == nil {
		t.Fatal("config_json kosong harus error")
	}
	if _, err := p.Fetch(nil, SourceConfig{ConfigJSON: `{"format":"csv","content":"onu_key\n,GPON1\n"}`}, ""); err == nil {
		t.Fatal("baris invalid harus menggagalkan fetch")
	}
}
