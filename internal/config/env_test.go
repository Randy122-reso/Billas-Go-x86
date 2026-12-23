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
