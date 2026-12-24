// env_test.go — production guard tertest Modul 6 & 7 (§4.6, §4.7, fase 13):
// flag ON di production tanpa env ALLOW membuat boot gagal, mode/rentang
// invalid ditolak, dan flag OFF default tetap lulus di production.
package config

import (
	"strings"
	"testing"
	"time"
)

// guardBaseline konfigurasi valid minimal untuk uji guard Modul 6/7 tanpa
// terganggu validasi modul lain (semua fitur opsional OFF).
func guardBaseline(env string) *Config {
	c := Load()
	c.AppEnv = env
	c.AppDebug = false
	c.LogLevel = "info"
	c.LogFormat = "text"
	c.ReadTimeout = 15 * time.Second
	c.WriteTimeout = 15 * time.Second
	c.IdleTimeout = 60 * time.Second
	c.ListenPort = 8080
	c.HotspotEnabled = true
	c.PPPoEEnabled = true
	c.FeaturePersistentAccount = false
	c.FeaturePPPoEQrisUnique = false
	c.FeatureWifiCaptivePortal = false
	c.FeatureBurstCalc = false
	c.FeatureBurstApply = false
	c.FeatureWebhookSimulator = false
	c.FeatureAPITester = false
	c.FeatureQrisListener = false
	c.QrisStaticPayload = ""
	c.PaymentDefaultGateway = "tripay"
	c.PaymentFallbackChain = []string{"tripay", "midtrans", "xendit", "duitku", "qris_static"}
	c.PaymentPersistentProviders = nil
	c.TripayMode = "sandbox"
	c.MidtransMode = "sandbox"
	c.XenditMode = "sandbox"
	c.DuitkuMode = "sandbox"
	if env == EnvProduction {
		c.EncryptionKey = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
		c.SessionSecret = "session-secret-production-32-karakter!!"
		c.CronToken = "cron-token-production-32-karakter-minimal!!"
	}
	return c
}

func TestGuardSimulatorProductionBootGagal(t *testing.T) {
	c := guardBaseline(EnvProduction)
	c.FeatureWebhookSimulator = true
	c.WebhookSimulatorMode = "sign"
	c.TripayPrivateKey = "ada-secret"
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION") {
		t.Fatalf("production tanpa ALLOW harus gagal boot, dapat: %v", err)
	}
	// Dengan ALLOW=true boot lulus.
	c.WebhookSimulatorAllowProd = true
	if err := c.Validate(); err != nil {
		t.Fatalf("dengan ALLOW harus lulus: %v", err)
	}
	// Development tidak butuh ALLOW (guard khusus production).
	d := guardBaseline(EnvDevelopment)
	d.FeatureWebhookSimulator = true
	d.WebhookSimulatorMode = "bypass"
	if err := d.Validate(); err != nil {
		t.Fatalf("development tanpa ALLOW harus lulus: %v", err)
	}
}

func TestGuardSimulatorModeDanSecret(t *testing.T) {
	c := guardBaseline(EnvDevelopment)
	c.FeatureWebhookSimulator = true
	c.WebhookSimulatorMode = "wire"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "harus sign atau bypass") {
		t.Fatalf("mode invalid harus ditolak, dapat: %v", err)
	}
	// Mode sign tanpa satu pun secret gateway ditolak.
	c.WebhookSimulatorMode = "sign"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "minimal 1 secret gateway") {
		t.Fatalf("sign tanpa secret harus ditolak, dapat: %v", err)
	}
	// Secret gateway ada: lulus.
	c.TripayPrivateKey = "rahasia"
	if err := c.Validate(); err != nil {
		t.Fatalf("sign dengan secret harus lulus: %v", err)
	}
}

func TestGuardAPITesterProductionBootGagal(t *testing.T) {
	c := guardBaseline(EnvProduction)
	c.FeatureAPITester = true
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "API_TESTER_ALLOW_PRODUCTION_REQUESTS") {
		t.Fatalf("production tanpa ALLOW harus gagal boot, dapat: %v", err)
	}
	c.APITesterAllowProd = true
	if err := c.Validate(); err != nil {
		t.Fatalf("dengan ALLOW harus lulus: %v", err)
	}
	d := guardBaseline(EnvDevelopment)
	d.FeatureAPITester = true
	if err := d.Validate(); err != nil {
		t.Fatalf("development tanpa ALLOW harus lulus: %v", err)
	}
}

func TestGuardAPITesterRentangInvalid(t *testing.T) {
	c := guardBaseline(EnvDevelopment)
	c.FeatureAPITester = true
	c.APITesterMode = "staging"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "sandbox atau production") {
		t.Fatalf("mode invalid harus ditolak, dapat: %v", err)
	}
	c.APITesterMode = "sandbox"
	c.APITesterAllowedMethods = []string{"GET", "PUT"}
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "GET,POST,DELETE") {
		t.Fatalf("method invalid harus ditolak, dapat: %v", err)
	}
	c.APITesterAllowedMethods = []string{"GET", "POST", "DELETE"}
	c.APITesterTimeoutSec = 0
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "API_TESTER_TIMEOUT_SECONDS") {
		t.Fatalf("timeout 0 harus ditolak, dapat: %v", err)
	}
	c.APITesterTimeoutSec = 10
	c.APITesterMaxBodyBytes = 2 << 20
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "API_TESTER_MAX_BODY_BYTES") {
		t.Fatalf("body > 1 MiB harus ditolak, dapat: %v", err)
	}
}

// Flag OFF default: production tetap boot — guard hanya untuk flag ON.
func TestGuardFlagOFFProductionLulus(t *testing.T) {
	c := guardBaseline(EnvProduction)
	if err := c.Validate(); err != nil {
		t.Fatalf("flag OFF default harus lulus di production: %v", err)
	}
}

// ── Modul 11 Nodara ─────────────────────────────────────────────

func TestNodaraLoadDefault(t *testing.T) {
	n := Load().Nodara
	if !n.FeatureEnabled {
		t.Fatal("FEATURE_NODARA default true")
	}
	if n.FeatureNotify || n.FeatureOLT {
		t.Fatal("FEATURE_NODARA_NOTIFY/OLT default false")
	}
	if n.PollActiveSeconds != 5 || n.PollSecretSeconds != 300 || n.PollTimeoutSeconds != 4 {
		t.Fatalf("default polling salah: %+v", n)
	}
	if n.RedMinCustomers != 3 || n.RedOfflinePercent != 75 || n.RedBurstSeconds != 60 || n.RedHoldSeconds != 30 {
		t.Fatalf("default aturan merah salah: %+v", n)
	}
	if n.MassOutagePercent != 80 || n.NotifyCooldownSeconds != 900 {
		t.Fatalf("default notifikasi salah: %+v", n)
	}
	if n.WilayahRadiusMeters != 300 || n.SuffixRadiusMeters != 30 {
		t.Fatalf("default radius salah: %+v", n)
	}
	if n.CenterLat != -5.45 || n.CenterLng != 105.27 || n.CenterZoom != 13 {
		t.Fatalf("default peta salah: %+v", n)
	}
	if n.TileURL != "https://tile.openstreetmap.org/{z}/{x}/{y}.png" {
		t.Fatalf("NODARA_TILE_URL default salah: %q", n.TileURL)
	}
	if !strings.Contains(n.TileAttribution, "OpenStreetMap contributors") {
		t.Fatalf("NODARA_TILE_ATTRIBUTION default salah: %q", n.TileAttribution)
	}
	if !strings.HasPrefix(n.TileSatelliteURL, "https://server.arcgisonline.com/") {
		t.Fatalf("NODARA_TILE_SATELLITE_URL default salah: %q", n.TileSatelliteURL)
	}
	if !strings.Contains(n.TileSatelliteAttribution, "Esri, Maxar") {
		t.Fatalf("NODARA_TILE_SATELLITE_ATTRIBUTION default salah: %q", n.TileSatelliteAttribution)
	}
	if n.Geocoder != "nominatim" || n.GeocoderURL != "https://nominatim.openstreetmap.org" {
		t.Fatalf("default geocoder salah: %+v", n)
	}
	if !strings.Contains(n.GeocoderUserAgent, "Billas-Nodara/1.2") {
		t.Fatalf("NODARA_GEOCODER_USER_AGENT default salah: %q", n.GeocoderUserAgent)
	}
	if n.EventRetentionDays != 180 {
		t.Fatalf("NODARA_EVENT_RETENTION_DAYS default salah: %d", n.EventRetentionDays)
	}
	for _, secret := range []string{n.SecretTelegram, n.SecretWebhook, n.SecretSMTP, n.SecretWhatsApp, n.SecretNtfy, n.SecretOLTSNMP} {
		if secret != "" {
			t.Fatalf("secret NODARA_* default harus kosong")
		}
	}
}

func TestNodaraLoadOverrideEnv(t *testing.T) {
	t.Setenv("FEATURE_NODARA_OLT", "true")
	t.Setenv("NODARA_POLL_ACTIVE_SECONDS", "7")
	t.Setenv("NODARA_CENTER_LAT", "-6.2")
	t.Setenv("NODARA_SUFFIX_RADIUS_METERS", "bukan-angka") // invalid → default
	t.Setenv("NODARA_SECRET_OLT_SNMP", "public")
	t.Setenv("NODARA_SECRET_TELEGRAM", "  tok123  ")
	n := Load().Nodara
	if !n.FeatureOLT {
		t.Fatal("FEATURE_NODARA_OLT=true harus terbaca")
	}
	if n.PollActiveSeconds != 7 {
		t.Fatalf("NODARA_POLL_ACTIVE_SECONDS harus 7, dapat %d", n.PollActiveSeconds)
	}
	if n.CenterLat != -6.2 {
		t.Fatalf("NODARA_CENTER_LAT harus -6.2, dapat %v", n.CenterLat)
	}
	if n.SuffixRadiusMeters != 30 {
		t.Fatalf("float invalid harus kembali ke default 30, dapat %v", n.SuffixRadiusMeters)
	}
	if n.SecretOLTSNMP != "public" {
		t.Fatalf("NODARA_SECRET_OLT_SNMP harus terbaca: %q", n.SecretOLTSNMP)
	}
	if n.SecretTelegram != "tok123" {
		t.Fatalf("secret harus di-trim: %q", n.SecretTelegram)
	}
}

func TestNodaraValidateDefaultLulus(t *testing.T) {
	for _, env := range []string{EnvDevelopment, EnvStaging, EnvProduction} {
		c := guardBaseline(env)
		if err := c.Validate(); err != nil {
			t.Fatalf("default Nodara harus lulus di %s: %v", env, err)
		}
	}
}

func TestNodaraValidateBatasValid(t *testing.T) {
	c := guardBaseline(EnvDevelopment)
	n := &c.Nodara
	n.CenterZoom = 19
	n.CenterLat = -90
	n.CenterLng = 180
	n.RedOfflinePercent = 1
	n.MassOutagePercent = 100
	n.RedHoldSeconds = 0
	n.NotifyCooldownSeconds = 0
	if err := c.Validate(); err != nil {
		t.Fatalf("batas atas/bawah valid harus lulus: %v", err)
	}
}

func TestNodaraValidateRentangInvalid(t *testing.T) {
	kasus := []struct {
		nama string
		ubah func(n *NodaraConfig)
		want string
	}{
		{"poll active", func(n *NodaraConfig) { n.PollActiveSeconds = 0 }, "NODARA_POLL_ACTIVE_SECONDS"},
		{"poll secret", func(n *NodaraConfig) { n.PollSecretSeconds = 0 }, "NODARA_POLL_SECRET_SECONDS"},
		{"poll timeout", func(n *NodaraConfig) { n.PollTimeoutSeconds = 0 }, "NODARA_POLL_TIMEOUT_SECONDS"},
		{"red min customers", func(n *NodaraConfig) { n.RedMinCustomers = 0 }, "NODARA_RED_MIN_CUSTOMERS"},
		{"red offline percent", func(n *NodaraConfig) { n.RedOfflinePercent = 0 }, "NODARA_RED_OFFLINE_PERCENT"},
		{"red offline percent 101", func(n *NodaraConfig) { n.RedOfflinePercent = 101 }, "NODARA_RED_OFFLINE_PERCENT"},
		{"red burst", func(n *NodaraConfig) { n.RedBurstSeconds = 0 }, "NODARA_RED_BURST_SECONDS"},
		{"red hold", func(n *NodaraConfig) { n.RedHoldSeconds = -1 }, "NODARA_RED_HOLD_SECONDS"},
		{"mass outage", func(n *NodaraConfig) { n.MassOutagePercent = 101 }, "NODARA_MASS_OUTAGE_PERCENT"},
		{"cooldown", func(n *NodaraConfig) { n.NotifyCooldownSeconds = -1 }, "NODARA_NOTIFY_COOLDOWN_SECONDS"},
		{"wilayah radius", func(n *NodaraConfig) { n.WilayahRadiusMeters = 0 }, "NODARA_WILAYAH_RADIUS_METERS"},
		{"suffix radius", func(n *NodaraConfig) { n.SuffixRadiusMeters = 0 }, "NODARA_SUFFIX_RADIUS_METERS"},
		{"zoom", func(n *NodaraConfig) { n.CenterZoom = 0 }, "NODARA_CENTER_ZOOM"},
		{"zoom 20", func(n *NodaraConfig) { n.CenterZoom = 20 }, "NODARA_CENTER_ZOOM"},
		{"lat", func(n *NodaraConfig) { n.CenterLat = 91 }, "NODARA_CENTER_LAT"},
		{"lng", func(n *NodaraConfig) { n.CenterLng = -181 }, "NODARA_CENTER_LNG"},
		{"geocoder", func(n *NodaraConfig) { n.Geocoder = "gmaps" }, "NODARA_GEOCODER"},
		{"retensi", func(n *NodaraConfig) { n.EventRetentionDays = 0 }, "NODARA_EVENT_RETENTION_DAYS"},
		{"tile url", func(n *NodaraConfig) { n.TileURL = "javascript:alert(1)" }, "NODARA_TILE_URL"},
		{"satellite url", func(n *NodaraConfig) { n.TileSatelliteURL = "ftp://x" }, "NODARA_TILE_SATELLITE_URL"},
		{"geocoder url", func(n *NodaraConfig) { n.GeocoderURL = "bukan-url" }, "NODARA_GEOCODER_URL"},
	}
	for _, k := range kasus {
		c := guardBaseline(EnvDevelopment)
		k.ubah(&c.Nodara)
		err := c.Validate()
		if err == nil || !strings.Contains(err.Error(), k.want) {
			t.Fatalf("%s: harus ditolak menyebut %q, dapat: %v", k.nama, k.want, err)
		}
	}
}

func TestNodaraSecretByName(t *testing.T) {
	n := &NodaraConfig{
		SecretTelegram: "tok",
		SecretWebhook:  "hmac",
		SecretSMTP:     "h:p:u:w",
		SecretWhatsApp: "wa",
		SecretNtfy:     "nt",
		SecretOLTSNMP:  "public",
	}
	ekspektasi := map[string]string{
		"NODARA_SECRET_TELEGRAM": "tok",
		"NODARA_SECRET_WEBHOOK":  "hmac",
		"NODARA_SECRET_SMTP":     "h:p:u:w",
		"NODARA_SECRET_WHATSAPP": "wa",
		"NODARA_SECRET_NTFY":     "nt",
		"NODARA_SECRET_OLT_SNMP": "public",
	}
	for ref, want := range ekspektasi {
		v, ok := n.SecretByName(ref)
		if !ok || v != want {
			t.Fatalf("ref %q harus %q, dapat (%q, %v)", ref, want, v, ok)
		}
	}
	// Nama env dicocokkan case-insensitive.
	if v, ok := n.SecretByName("nodara_secret_olt_snmp"); !ok || v != "public" {
		t.Fatalf("ref lowercase harus dikenal, dapat (%q, %v)", v, ok)
	}
	// Ref tidak dikenal → false.
	if _, ok := n.SecretByName("NODARA_SECRET_LAIN"); ok {
		t.Fatal("ref tidak dikenal harus false")
	}
	if _, ok := n.SecretByName(""); ok {
		t.Fatal("ref kosong harus false")
	}
}
