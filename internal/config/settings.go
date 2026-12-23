package config

import (
        "context"
        "database/sql"
        "strings"
)

// SettingsKey resmi §11.6. Nilai settings features.* menang di atas env untuk flag
// yang bisa di-toggle dari Admin Pengaturan, kecuali FEATURE_BURST_APPLY yang hanya
// boleh dimatikan dari settings (menyalakan wajib lewat env + restart).
const (
        SettingsKeyBurstApply = "features.burst_apply"
)

var settingsKeysResmi = map[string]bool{
        "features.persistent_account":         true,
        "features.pppoe_qris_unique":          true,
        "features.wifi_captive_portal":        true,
        "features.webhook_simulator":          true,
        "features.api_tester":                 true,
        "features.qris_dynamic_poster":        true,
        "features.qris_notification_listener": true,
        "features.burstcalc":                  true,
        "features.burst_apply":                true,
        "features.zerotier_remote_test":       true,
        "qris.fixed_code_enabled":             true,
        "qris.claim_enabled":                  true,
        "site.brand_name":                     true,
        "site.wifi_brand_name":                true,
        "remote.zerotier_last_spike":          true,
        "remote.wireguard_last_handshake":     true,
}

// IsResmiSettingsKey memvalidasi key yang diterima POST /admin/settings.
func IsResmiSettingsKey(key string) bool { return settingsKeysResmi[strings.TrimSpace(key)] }

// Resolver menangani urutan env-first, database fallback (§10): nilai settings
// features.* jika ada, jika tidak ada nilai env.
type Resolver struct {
        cfg      *Config
        readDB   *sql.DB
        settings func(key string) (string, bool)
}

// NewResolver membuat resolver; settings getter disediakan store.
func NewResolver(cfg *Config, settingsFn func(key string) (string, bool)) *Resolver {
        return &Resolver{cfg: cfg, settings: settingsFn}
}

// settingBool membaca settings features.<nama>; jika tidak ada, fallback env.
// canTurnOn=false hanya mengizinkan settings mematikan (aturan khusus FEATURE_BURST_APPLY).
func (r *Resolver) settingBool(settingsKey, envValue string, envOn bool, canTurnOn bool) bool {
        if r.settings != nil {
                if v, ok := r.settings(settingsKey); ok && v != "" {
                        if v == "true" {
                                if canTurnOn || envOn {
                                        return true
                                }
                                return false // settings tidak boleh menyalakan apply saat env false
                        }
                        return false // settings boleh mematikan
                }
        }
        return envOn
}

// BurstCalc aktif: env FEATURE_BURSTCALC atau settings features.burstcalc.
func (r *Resolver) BurstCalcEnabled() bool {
        return r.settingBool("features.burstcalc", "FEATURE_BURSTCALC", r.cfg.FeatureBurstCalc, true)
}

// BurstApply aktif: env FEATURE_BURST_APPLY, settings hanya boleh mematikan.
func (r *Resolver) BurstApplyEnabled() bool {
        return r.settingBool(SettingsKeyBurstApply, "FEATURE_BURST_APPLY", r.cfg.FeatureBurstApply, false)
}

// Simulator aktif.
func (r *Resolver) SimulatorEnabled() bool {
        return r.settingBool("features.webhook_simulator", "FEATURE_WEBHOOK_SIMULATOR", r.cfg.FeatureWebhookSimulator, true)
}

// APITester aktif.
func (r *Resolver) APITesterEnabled() bool {
        return r.settingBool("features.api_tester", "FEATURE_API_TESTER", r.cfg.FeatureAPITester, true)
}

// CaptivePortal aktif.
func (r *Resolver) CaptiveEnabled() bool {
        return r.settingBool("features.wifi_captive_portal", "FEATURE_WIFI_CAPTIVE_PORTAL", r.cfg.FeatureWifiCaptivePortal, true)
}

// QrisDynamicPoster aktif.
func (r *Resolver) QrisPosterEnabled() bool {
        return r.settingBool("features.qris_dynamic_poster", "FEATURE_QRIS_DYNAMIC_POSTER", r.cfg.FeatureQrisDynamicPoster, true)
}

// FixedCodeEnabled aktif.
func (r *Resolver) FixedCodeEnabled() bool {
        return r.settingBool("qris.fixed_code_enabled", "QRIS_FIXED_CODE_ENABLED", r.cfg.QrisFixedCodeEnabled, true)
}

// ClaimEnabled aktif.
func (r *Resolver) ClaimEnabled() bool {
        return r.settingBool("qris.claim_enabled", "QRIS_CLAIM_ENABLED", r.cfg.QrisClaimEnabled, true)
}

// ListenerEnabled aktif.
func (r *Resolver) ListenerEnabled() bool {
        return r.settingBool("features.qris_notification_listener", "FEATURE_QRIS_NOTIFICATION_LISTENER", r.cfg.FeatureQrisListener, true)
}

// PersistentAccountEnabled aktif.
func (r *Resolver) PersistentAccountEnabled() bool {
        return r.settingBool("features.persistent_account", "FEATURE_PERSISTENT_ACCOUNT", r.cfg.FeaturePersistentAccount, true)
}

// QRISUniqueEnabled aktif.
func (r *Resolver) QRISUniqueEnabled() bool {
        return r.settingBool("features.pppoe_qris_unique", "FEATURE_PPPOE_QRIS_UNIQUE", r.cfg.FeaturePPPoEQrisUnique, true)
}

// ZerotierTestEnabled aktif: hanya mengendalikan tampilan bagian Remote dan label
// remote test di UI. Boot tidak pernah gagal hanya karena sidecar test mati.
func (r *Resolver) ZerotierTestEnabled() bool {
        return r.settingBool("features.zerotier_remote_test", "FEATURE_ZEROTIER_REMOTE_TEST", r.cfg.FeatureZerotierRemoteTest, true)
}

// StoreSetting menyimpan satu key settings (dipakai handler settings).
type StoreSetting func(ctx context.Context, key, value string, updatedBy int64) error

// EnvSettingDiff mengembalikan peringatan beda nilai env vs settings untuk halaman settings.
func (r *Resolver) EnvSettingDiff(pairs map[string]bool) map[string]string {
        out := map[string]string{}
        keys := map[string]string{
                "features.persistent_account":         "FEATURE_PERSISTENT_ACCOUNT",
                "features.pppoe_qris_unique":          "FEATURE_PPPOE_QRIS_UNIQUE",
                "features.wifi_captive_portal":        "FEATURE_WIFI_CAPTIVE_PORTAL",
                "features.webhook_simulator":          "FEATURE_WEBHOOK_SIMULATOR",
                "features.api_tester":                 "FEATURE_API_TESTER",
                "features.qris_dynamic_poster":        "FEATURE_QRIS_DYNAMIC_POSTER",
                "features.qris_notification_listener": "FEATURE_QRIS_NOTIFICATION_LISTENER",
                "features.burstcalc":                  "FEATURE_BURSTCALC",
                "features.burst_apply":                "FEATURE_BURST_APPLY",
                "features.zerotier_remote_test":       "FEATURE_ZEROTIER_REMOTE_TEST",
                "qris.fixed_code_enabled":             "QRIS_FIXED_CODE_ENABLED",
                "qris.claim_enabled":                  "QRIS_CLAIM_ENABLED",
        }
        for k, envKey := range keys {
                envOn := boolEnv(r.cfg, envKey)
                var settingVal string
                if r.settings != nil {
                        if v, ok := r.settings(k); ok {
                                settingVal = v
                        }
                }
                if settingVal == "" {
                        continue
                }
                settingOn := settingVal == "true"
                if settingOn != envOn {
                        out[k] = "env " + envKey + "=" + boolStr(envOn) + " beda dengan settings " + k + "=" + boolStr(settingOn)
                }
        }
        return out
}

func boolEnv(c *Config, key string) bool {
        switch key {
        case "FEATURE_PERSISTENT_ACCOUNT":
                return c.FeaturePersistentAccount
        case "FEATURE_PPPOE_QRIS_UNIQUE":
                return c.FeaturePPPoEQrisUnique
        case "FEATURE_WIFI_CAPTIVE_PORTAL":
                return c.FeatureWifiCaptivePortal
        case "FEATURE_WEBHOOK_SIMULATOR":
                return c.FeatureWebhookSimulator
        case "FEATURE_API_TESTER":
                return c.FeatureAPITester
        case "FEATURE_QRIS_DYNAMIC_POSTER":
                return c.FeatureQrisDynamicPoster
        case "FEATURE_QRIS_NOTIFICATION_LISTENER":
                return c.FeatureQrisListener
        case "FEATURE_BURSTCALC":
                return c.FeatureBurstCalc
        case "FEATURE_BURST_APPLY":
                return c.FeatureBurstApply
        case "FEATURE_ZEROTIER_REMOTE_TEST":
                return c.FeatureZerotierRemoteTest
        case "QRIS_FIXED_CODE_ENABLED":
                return c.QrisFixedCodeEnabled
        case "QRIS_CLAIM_ENABLED":
                return c.QrisClaimEnabled
        }
        return false
}

func boolStr(b bool) string {
        if b {
                return "true"
        }
        return "false"
}
