// Package config memuat loader environment variable dan aturan validasi §10.
// Env tidak dikenal diabaikan. Env dikenal tapi nilai invalid adalah error boot
// dengan pesan menyebut nama env, bukan panic tanpa konteks.
package config

import (
        "crypto/rand"
        "encoding/base64"
        "encoding/hex"
        "fmt"
        "os"
        "strconv"
        "strings"
        "time"

        "github.com/Randy122-reso/Billas-Go-x86/internal/qris"
)

// Version identitas build. Diisi via -ldflags saat rilis.
var (
        Version = "v1.1.0"
        Commit  = "dev"
)

// AppEnv konstan.
const (
        EnvProduction  = "production"
        EnvStaging     = "staging"
        EnvDevelopment = "development"
)

// Config menyimpan seluruh env yang dikenal (§10). Nilai kontrak tidak boleh diganti diam-diam.
type Config struct {
        // Core
        AppEnv        string
        AppDebug      bool
        AppURL        string
        TZ            string
        LogLevel      string
        LogFormat     string
        DBPath        string
        ListenPort    int
        ReadTimeout   time.Duration
        WriteTimeout  time.Duration
        IdleTimeout   time.Duration
        AutoMigrate   bool
        WorkerEnabled bool

        // Mode produk
        HotspotEnabled bool
        PPPoEEnabled   bool

        // Modul 2
        FeaturePersistentAccount bool

        // Modul 4
        FeaturePPPoEQrisUnique    bool
        PPPoEQrisUniqueAutoCreate bool
        PPPoEQrisUniqueProviders  []string
        PPPoEServiceGuaranteeDays int

        // Modul 5
        FeatureWifiCaptivePortal bool
        WifiSSID                 string
        WifiAllowedSSIDs         []string
        WifiBrandName            string
        WifiLogoURL              string
        WifiTermsURL             string
        WifiSessionTokenTTL      int
        WifiPasswordLength       int
        WifiMaxPendingPerMAC     int
        WifiRateLimitPerIP       int
        WifiRateLimitPerMAC      int

        // Modul 6 (default OFF)
        FeatureWebhookSimulator   bool
        WebhookSimulatorMode      string
        WebhookSimulatorAllowProd bool

        // Modul 7 (default OFF)
        FeatureAPITester        bool
        APITesterMode           string
        APITesterAllowProd      bool
        APITesterTimeoutSec     int
        APITesterMaxBodyBytes   int64
        APITesterRatePerMin     int
        APITesterAllowedMethods []string

        // Modul 9 BurstCalc
        FeatureBurstCalc       bool
        FeatureBurstApply      bool
        BurstApplyTrustedCIDRs []string
        BurstMaxBodyBytes      int64
        BurstTargetCacheSec    int
        BurstRateCalcPerMin    int
        BurstRateApplyPerMin   int

        // Modul 10
        FeatureZerotierRemoteTest bool
        AdminLANURL               string
        AdminWireguardURL         string
        AdminZerotierURL          string

        // Cron
        CronEnabled                 bool
        CronToken                   string
        CronHMACEnabled             bool
        CronTickerEnabled           bool
        CronIntervalInvoices        int
        CronIntervalIsolir          int
        CronIntervalVouchers        int
        CronIntervalOrderExpire     int
        CronIntervalInvoiceExpire   int
        CronIntervalBackup          int
        CronIntervalLogs            int
        CronIntervalCaptiveSessions int
        CronGraceIsolirDays         int

        // Retry
        RetryInterval    int
        RetryMaxAttempts int
        RetryBackoffBase int

        // MikroTik bootstrap default
        MikrotikHost string
        MikrotikPort int
        MikrotikUser string
        MikrotikPass string
        MikrotikTLS  bool

        // Routing gateway
        PaymentDefaultGateway      string
        PaymentFallbackChain       []string
        PaymentPersistentProviders []string

        // Provider
        TripayMode              string
        TripayAPIKey            string
        TripayPrivateKey        string
        TripayMerchantCode      string
        MidtransMode            string
        MidtransServerKey       string
        MidtransClientKey       string
        MidtransSignatureSecret string
        XenditMode              string
        XenditSecretKey         string
        XenditWebhookToken      string
        DuitkuMode              string
        DuitkuMerchantCode      string
        DuitkuAPIKey            string

        // QRIS statis + Modul 8
        QrisStaticEnabled           bool
        QrisStaticPayload           string
        QrisStaticUniqueCode        bool
        FeatureQrisDynamicPoster    bool
        QrisPosterBrand             string
        QrisPosterShowNMID          bool
        QrisPosterShowBase          bool
        QrisPosterShowUnique        bool
        QrisPosterLogo              string
        QrisRequirePayloadProd      bool
        QrisFixedCodeEnabled        bool
        QrisFixedCodeMin            int
        QrisFixedCodeMax            int
        QrisFixedCodeQuarantineDays int
        QrisClaimEnabled            bool
        FeatureQrisListener         bool
        QrisNotificationHMACSecret  string

        // Security
        EncryptionKey string // base64 32 byte
        SessionSecret string

        // Ingress / sidecar (tidak dibaca app, hanya diturunkan ke compose)
        CloudflareTunnelToken string
        TailscaleAuthKey      string
        ZTNetworkID           string
        ZTAllowedMemberIP     string
        ZTForwardWinbox       bool
}

func str(key string) string { return strings.TrimSpace(os.Getenv(key)) }

func strDef(key, def string) string {
        v := str(key)
        if v == "" {
                return def
        }
        return v
}

func boolean(key string, def bool) bool {
        v := str(key)
        if v == "" {
                return def
        }
        b, err := strconv.ParseBool(v)
        if err != nil {
                return def
        }
        return b
}

func integer(key string, def int) int {
        v := str(key)
        if v == "" {
                return def
        }
        n, err := strconv.Atoi(v)
        if err != nil {
                return def
        }
        return n
}

func seconds(key string, def time.Duration) time.Duration {
        v := str(key)
        if v == "" {
                return def
        }
        d, err := time.ParseDuration(v)
        if err != nil {
                return def
        }
        return d
}

func splitList(v string) []string {
        parts := strings.Split(v, ",")
        out := make([]string, 0, len(parts))
        for _, p := range parts {
                p = strings.TrimSpace(p)
                if p != "" {
                        out = append(out, p)
                }
        }
        return out
}

// Load membaca semua env §10.
func Load() *Config {
        c := &Config{}
        // Core
        c.AppEnv = strDef("APP_ENV", EnvDevelopment)
        c.AppDebug = boolean("APP_DEBUG", false)
        c.AppURL = strDef("APP_URL", "http://localhost:8080")
        c.TZ = strDef("TZ", "Asia/Jakarta")
        c.LogLevel = strDef("LOG_LEVEL", "info")
        c.LogFormat = strDef("LOG_FORMAT", "text")
        c.DBPath = strDef("DB_PATH", "/data/billas.db")
        c.ListenPort = integer("APP_LISTEN_PORT", 8080)
        c.ReadTimeout = seconds("HTTP_READ_TIMEOUT", 15*time.Second)
        c.WriteTimeout = seconds("HTTP_WRITE_TIMEOUT", 30*time.Second)
        c.IdleTimeout = seconds("HTTP_IDLE_TIMEOUT", 60*time.Second)
        c.AutoMigrate = boolean("AUTO_MIGRATE", false)
        c.WorkerEnabled = boolean("WORKER_ENABLED", true)

        // Mode produk
        c.HotspotEnabled = boolean("HOTSPOT_ENABLED", true)
        c.PPPoEEnabled = boolean("PPPOE_ENABLED", true)

        // Modul 2
        c.FeaturePersistentAccount = boolean("FEATURE_PERSISTENT_ACCOUNT", false)

        // Modul 4
        c.FeaturePPPoEQrisUnique = boolean("FEATURE_PPPOE_QRIS_UNIQUE", true)
        c.PPPoEQrisUniqueAutoCreate = boolean("PPPOE_QRIS_UNIQUE_AUTO_CREATE", true)
        c.PPPoEQrisUniqueProviders = splitList(str("PPPOE_QRIS_UNIQUE_PROVIDERS"))
        c.PPPoEServiceGuaranteeDays = integer("PPPOE_SERVICE_GUARANTEE_DAYS", 0)

        // Modul 5
        c.FeatureWifiCaptivePortal = boolean("FEATURE_WIFI_CAPTIVE_PORTAL", true)
        c.WifiSSID = str("WIFI_SSID")
        c.WifiAllowedSSIDs = splitList(str("WIFI_ALLOWED_SSIDS"))
        c.WifiBrandName = strDef("WIFI_BRAND_NAME", "RTRWNET")
        c.WifiLogoURL = str("WIFI_LOGO_URL")
        c.WifiTermsURL = str("WIFI_TERMS_URL")
        c.WifiSessionTokenTTL = integer("WIFI_SESSION_TOKEN_TTL", 1800)
        c.WifiPasswordLength = integer("WIFI_PASSWORD_LENGTH", 8)
        c.WifiMaxPendingPerMAC = integer("WIFI_MAX_PENDING_ORDERS_PER_MAC", 2)
        c.WifiRateLimitPerIP = integer("WIFI_RATE_LIMIT_CREATE_PER_IP", 5)
        c.WifiRateLimitPerMAC = integer("WIFI_RATE_LIMIT_CREATE_PER_MAC", 3)

        // Modul 6
        c.FeatureWebhookSimulator = boolean("FEATURE_WEBHOOK_SIMULATOR", false)
        c.WebhookSimulatorMode = strDef("WEBHOOK_SIMULATOR_MODE", "sign")
        c.WebhookSimulatorAllowProd = boolean("WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION", false)

        // Modul 7
        c.FeatureAPITester = boolean("FEATURE_API_TESTER", false)
        c.APITesterMode = strDef("API_TESTER_MODE", "sandbox")
        c.APITesterAllowProd = boolean("API_TESTER_ALLOW_PRODUCTION_REQUESTS", false)
        c.APITesterTimeoutSec = integer("API_TESTER_TIMEOUT_SECONDS", 10)
        c.APITesterMaxBodyBytes = int64(integer("API_TESTER_MAX_BODY_BYTES", 65536))
        c.APITesterRatePerMin = integer("API_TESTER_RATE_LIMIT_PER_MIN", 20)
        c.APITesterAllowedMethods = splitList(strDef("API_TESTER_ALLOWED_METHODS", "GET,POST,DELETE"))

        // Modul 9
        c.FeatureBurstCalc = boolean("FEATURE_BURSTCALC", true)
        c.FeatureBurstApply = boolean("FEATURE_BURST_APPLY", false)
        c.BurstApplyTrustedCIDRs = splitList(str("BURST_APPLY_TRUSTED_CIDRS"))
        c.BurstMaxBodyBytes = int64(integer("BURST_MAX_BODY_BYTES", 16384))
        c.BurstTargetCacheSec = integer("BURST_TARGET_CACHE_SECONDS", 30)
        c.BurstRateCalcPerMin = integer("BURST_RATE_LIMIT_CALC_PER_MIN", 120)
        c.BurstRateApplyPerMin = integer("BURST_RATE_LIMIT_APPLY_PER_MIN", 10)

        // Modul 10
        c.FeatureZerotierRemoteTest = boolean("FEATURE_ZEROTIER_REMOTE_TEST", false)
        c.AdminLANURL = str("ADMIN_LAN_URL")
        c.AdminWireguardURL = str("ADMIN_WIREGUARD_URL")
        c.AdminZerotierURL = str("ADMIN_ZEROTIER_URL")

        // Cron
        c.CronEnabled = boolean("CRON_ENABLED", true)
        c.CronToken = str("CRON_TOKEN")
        c.CronHMACEnabled = boolean("CRON_HMAC_ENABLED", false)
        c.CronTickerEnabled = boolean("CRON_TICKER_ENABLED", false)
        c.CronIntervalInvoices = integer("CRON_INTERVAL_INVOICES", 86400)
        c.CronIntervalIsolir = integer("CRON_INTERVAL_ISOLIR", 86400)
        c.CronIntervalVouchers = integer("CRON_INTERVAL_VOUCHERS", 300)
        c.CronIntervalOrderExpire = integer("CRON_INTERVAL_ORDER_EXPIRE", 900)
        c.CronIntervalInvoiceExpire = integer("CRON_INTERVAL_INVOICE_EXPIRE", 900)
        c.CronIntervalBackup = integer("CRON_INTERVAL_BACKUP", 86400)
        c.CronIntervalLogs = integer("CRON_INTERVAL_LOGS", 86400)
        c.CronIntervalCaptiveSessions = integer("CRON_INTERVAL_CAPTIVE_SESSIONS", 900)
        c.CronGraceIsolirDays = integer("CRON_GRACE_ISOLIR_DAYS", 3)

        // Retry
        c.RetryInterval = integer("RETRY_INTERVAL", 60)
        c.RetryMaxAttempts = integer("RETRY_MAX_ATTEMPTS", 10)
        c.RetryBackoffBase = integer("RETRY_BACKOFF_BASE", 60)

        // MikroTik default
        c.MikrotikHost = strDef("MIKROTIK_HOST", "172.29.18.1")
        c.MikrotikPort = integer("MIKROTIK_PORT", 8728)
        c.MikrotikUser = strDef("MIKROTIK_USER", "billing-api")
        c.MikrotikPass = str("MIKROTIK_PASS")
        c.MikrotikTLS = boolean("MIKROTIK_TLS", false)

        // Routing gateway
        c.PaymentDefaultGateway = strDef("PAYMENT_DEFAULT_GATEWAY", "tripay")
        c.PaymentFallbackChain = splitList(strDef("PAYMENT_FALLBACK_CHAIN", "tripay,midtrans,xendit,duitku,qris_static"))
        c.PaymentPersistentProviders = splitList(str("PAYMENT_PERSISTENT_PROVIDERS"))

        // Provider
        c.TripayMode = strDef("TRIPAY_MODE", "sandbox")
        c.TripayAPIKey = str("TRIPAY_API_KEY")
        c.TripayPrivateKey = str("TRIPAY_PRIVATE_KEY")
        c.TripayMerchantCode = str("TRIPAY_MERCHANT_CODE")
        c.MidtransMode = strDef("MIDTRANS_MODE", "sandbox")
        c.MidtransServerKey = str("MIDTRANS_SERVER_KEY")
        c.MidtransClientKey = str("MIDTRANS_CLIENT_KEY")
        c.MidtransSignatureSecret = str("MIDTRANS_SIGNATURE_SECRET_KEY")
        c.XenditMode = strDef("XENDIT_MODE", "sandbox")
        c.XenditSecretKey = str("XENDIT_SECRET_KEY")
        c.XenditWebhookToken = str("XENDIT_WEBHOOK_TOKEN")
        c.DuitkuMode = strDef("DUITKU_MODE", "sandbox")
        c.DuitkuMerchantCode = str("DUITKU_MERCHANT_CODE")
        c.DuitkuAPIKey = str("DUITKU_API_KEY")

        // QRIS statis + Modul 8
        c.QrisStaticEnabled = boolean("QRIS_STATIC_ENABLED", true)
        c.QrisStaticPayload = str("QRIS_STATIC_PAYLOAD")
        c.QrisStaticUniqueCode = boolean("QRIS_STATIC_UNIQUE_CODE", true)
        c.FeatureQrisDynamicPoster = boolean("FEATURE_QRIS_DYNAMIC_POSTER", true)
        c.QrisPosterBrand = strDef("QRIS_DYNAMIC_POSTER_BRAND", "R.NET WIFI")
        c.QrisPosterShowNMID = boolean("QRIS_DYNAMIC_POSTER_SHOW_NMID", true)
        c.QrisPosterShowBase = boolean("QRIS_DYNAMIC_POSTER_SHOW_BASE", true)
        c.QrisPosterShowUnique = boolean("QRIS_DYNAMIC_POSTER_SHOW_UNIQUE", true)
        c.QrisPosterLogo = strDef("QRIS_DYNAMIC_POSTER_LOGO", "/assets/rnet.png")
        c.QrisRequirePayloadProd = boolean("QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION", true)
        c.QrisFixedCodeEnabled = boolean("QRIS_FIXED_CODE_ENABLED", true)
        c.QrisFixedCodeMin = integer("QRIS_FIXED_CODE_MIN", 1)
        c.QrisFixedCodeMax = integer("QRIS_FIXED_CODE_MAX", 999)
        c.QrisFixedCodeQuarantineDays = integer("QRIS_FIXED_CODE_QUARANTINE_DAYS", 90)
        c.QrisClaimEnabled = boolean("QRIS_CLAIM_ENABLED", true)
        c.FeatureQrisListener = boolean("FEATURE_QRIS_NOTIFICATION_LISTENER", false)
        c.QrisNotificationHMACSecret = str("QRIS_NOTIFICATION_HMAC_SECRET")

        // Security
        c.EncryptionKey = str("ENCRYPTION_KEY")
        c.SessionSecret = str("SESSION_SECRET")

        // Ingress sidecar (tidak dibaca logika app)
        c.CloudflareTunnelToken = str("CLOUDFLARE_TUNNEL_TOKEN")
        c.TailscaleAuthKey = str("TS_AUTHKEY")
        c.ZTNetworkID = str("ZT_NETWORK_ID")
        c.ZTAllowedMemberIP = str("ZT_ALLOWED_MEMBER_IP")
        c.ZTForwardWinbox = boolean("ZT_FORWARD_WINBOX", false)

        return c
}

func validDurationStr(v string) bool {
        _, err := time.ParseDuration(v)
        return err == nil
}

// Validate menjalankan seluruh aturan §10. Mengembalikan error boot dengan nama env.
func (c *Config) Validate() error {
        switch c.AppEnv {
        case EnvProduction, EnvStaging, EnvDevelopment:
        default:
                return fmt.Errorf("APP_ENV harus production|staging|development, dapat %q", c.AppEnv)
        }
        if c.AppDebug && c.AppEnv == EnvProduction {
                return fmt.Errorf("APP_DEBUG=true di production membuat boot gagal")
        }
        switch c.LogLevel {
        case "debug", "info", "warn", "error":
        default:
                return fmt.Errorf("LOG_LEVEL hanya debug|info|warn|error, dapat %q", c.LogLevel)
        }
        switch c.LogFormat {
        case "text", "json":
        default:
                return fmt.Errorf("LOG_FORMAT hanya text|json, dapat %q", c.LogFormat)
        }
        for k, v := range map[string]time.Duration{
                "HTTP_READ_TIMEOUT":  c.ReadTimeout,
                "HTTP_WRITE_TIMEOUT": c.WriteTimeout,
                "HTTP_IDLE_TIMEOUT":  c.IdleTimeout,
        } {
                if v <= 0 {
                        return fmt.Errorf("%s invalid: harus durasi positif", k)
                }
        }
        if c.ListenPort < 1 || c.ListenPort > 65535 {
                return fmt.Errorf("APP_LISTEN_PORT invalid: %d", c.ListenPort)
        }

        // Security keys
        if c.EncryptionKey != "" {
                raw, err := base64.StdEncoding.DecodeString(c.EncryptionKey)
                if err != nil || len(raw) != 32 {
                        return fmt.Errorf("ENCRYPTION_KEY wajib base64 yang ter-decode tepat 32 byte")
                }
        } else if c.AppEnv == EnvProduction {
                return fmt.Errorf("ENCRYPTION_KEY wajib terisi di production")
        }
        if len(c.SessionSecret) < 32 {
                if c.AppEnv == EnvProduction {
                        return fmt.Errorf("SESSION_SECRET wajib minimal 32 karakter di production")
                }
                if c.SessionSecret == "" {
                        // Development: generate ephemeral agar fitur captive token tetap jalan.
                        s, _ := randomHex(32)
                        c.SessionSecret = s
                }
        }
        if len(c.CronToken) < 32 && c.AppEnv == EnvProduction {
                return fmt.Errorf("CRON_TOKEN wajib minimal 32 karakter di production")
        }

        // Mode produk
        if !c.HotspotEnabled && !c.PPPoEEnabled {
                return fmt.Errorf("HOTSPOT_ENABLED dan PPPOE_ENABLED minimal 1 wajib true")
        }

        // Modul 5
        if c.FeatureWifiCaptivePortal {
                if c.WifiSSID == "" {
                        return fmt.Errorf("Modul 5 ON mewajibkan WIFI_SSID tidak kosong")
                }
                ok := false
                for _, s := range c.WifiAllowedSSIDs {
                        if s == c.WifiSSID {
                                ok = true
                        }
                }
                if !ok {
                        return fmt.Errorf("Modul 5 ON mewajibkan WIFI_ALLOWED_SSIDS memuat WIFI_SSID")
                }
                if c.WifiPasswordLength < 8 || c.WifiPasswordLength > 16 {
                        return fmt.Errorf("WIFI_PASSWORD_LENGTH wajib 8-16, dapat %d", c.WifiPasswordLength)
                }
                for _, u := range []string{c.WifiLogoURL, c.WifiTermsURL} {
                        if u != "" && !strings.HasPrefix(u, "https://") {
                                return fmt.Errorf("WIFI_LOGO_URL/WIFI_TERMS_URL wajib https jika terisi")
                        }
                }
        }

        // Modul 4
        if c.FeaturePPPoEQrisUnique && len(c.PPPoEQrisUniqueProviders) == 0 {
                return fmt.Errorf("Modul 4 ON mewajibkan minimal 1 provider di PPPOE_QRIS_UNIQUE_PROVIDERS terkonfigurasi")
        }

        // Modul 2
        if c.FeaturePersistentAccount && len(c.PaymentPersistentProviders) == 0 {
                return fmt.Errorf("FEATURE_PERSISTENT_ACCOUNT=true mewajibkan minimal 1 provider di PAYMENT_PERSISTENT_PROVIDERS")
        }

        // Modul 6: production guard
        if c.FeatureWebhookSimulator {
                if c.WebhookSimulatorMode != "sign" && c.WebhookSimulatorMode != "bypass" {
                        return fmt.Errorf("WEBHOOK_SIMULATOR_MODE harus sign atau bypass")
                }
                if c.AppEnv == EnvProduction && !c.WebhookSimulatorAllowProd {
                        return fmt.Errorf("FEATURE_WEBHOOK_SIMULATOR=true di production tanpa WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION=true membuat boot gagal")
                }
                if c.WebhookSimulatorMode == "sign" && !c.hasAnyGatewaySecret() {
                        return fmt.Errorf("WEBHOOK_SIMULATOR_MODE=sign mewajibkan minimal 1 secret gateway")
                }
        }

        // Modul 7: production guard + rentang
        if c.FeatureAPITester {
                if c.APITesterMode != "sandbox" && c.APITesterMode != "production" {
                        return fmt.Errorf("API_TESTER_MODE harus sandbox atau production")
                }
                if c.AppEnv == EnvProduction && !c.APITesterAllowProd {
                        return fmt.Errorf("FEATURE_API_TESTER=true di production tanpa API_TESTER_ALLOW_PRODUCTION_REQUESTS=true membuat boot gagal")
                }
                for _, m := range c.APITesterAllowedMethods {
                        if m != "GET" && m != "POST" && m != "DELETE" {
                                return fmt.Errorf("API_TESTER_ALLOWED_METHODS hanya subset GET,POST,DELETE, dapat %q", m)
                        }
                }
                if c.APITesterTimeoutSec < 1 || c.APITesterTimeoutSec > 60 {
                        return fmt.Errorf("API_TESTER_TIMEOUT_SECONDS wajib 1-60, dapat %d", c.APITesterTimeoutSec)
                }
                if c.APITesterMaxBodyBytes < 1 || c.APITesterMaxBodyBytes > 1048576 {
                        return fmt.Errorf("API_TESTER_MAX_BODY_BYTES wajib 1-1048576, dapat %d", c.APITesterMaxBodyBytes)
                }
        }

        // Modul 9 apply guard
        if c.FeatureBurstApply {
                if !c.FeatureBurstCalc {
                        return fmt.Errorf("FEATURE_BURST_APPLY=true mewajibkan FEATURE_BURSTCALC=true")
                }
                if len(c.BurstApplyTrustedCIDRs) == 0 {
                        return fmt.Errorf("FEATURE_BURST_APPLY=true mewajibkan BURST_APPLY_TRUSTED_CIDRS tidak kosong")
                }
                for _, cidr := range c.BurstApplyTrustedCIDRs {
                        if err := checkCIDR(cidr); err != nil {
                                return fmt.Errorf("BURST_APPLY_TRUSTED_CIDRS invalid: %v", err)
                        }
                        if cidr == "0.0.0.0/0" || cidr == "::/0" {
                                return fmt.Errorf("CIDR %q di daftar tepercaya membuat boot gagal: sama dengan mematikan pagar apply", cidr)
                        }
                }
        }

        // QRIS statis: fail-safe, bukan fail-boot
        if c.QrisStaticPayload != "" && qris.ValidatePayload(c.QrisStaticPayload) != nil {
                return fmt.Errorf("QRIS_STATIC_PAYLOAD invalid: payload CRC rusak atau NMID kosong (diperlakukan seperti payload kosong)")
        }

        // Notification listener
        if c.FeatureQrisListener && len(c.QrisNotificationHMACSecret) < 32 {
                return fmt.Errorf("FEATURE_QRIS_NOTIFICATION_LISTENER=true mewajibkan QRIS_NOTIFICATION_HMAC_SECRET minimal 32 karakter")
        }

        // Fallback chain
        if !contains(c.PaymentFallbackChain, c.PaymentDefaultGateway) {
                return fmt.Errorf("PAYMENT_DEFAULT_GATEWAY %q wajib ada di PAYMENT_FALLBACK_CHAIN", c.PaymentDefaultGateway)
        }
        known := map[string]bool{"tripay": true, "midtrans": true, "xendit": true, "duitku": true, "qris_static": true}
        for _, p := range append(append([]string{}, c.PaymentFallbackChain...), c.PaymentPersistentProviders...) {
                if !known[p] {
                        return fmt.Errorf("Provider tidak dikenal di konfigurasi gateway: %q", p)
                }
        }

        // Mode provider
        for k, v := range map[string]string{
                "TRIPAY_MODE":   c.TripayMode,
                "MIDTRANS_MODE": c.MidtransMode,
                "XENDIT_MODE":   c.XenditMode,
                "DUITKU_MODE":   c.DuitkuMode,
        } {
                if v != "sandbox" && v != "production" {
                        return fmt.Errorf("%s hanya sandbox|production, dapat %q", k, v)
                }
        }
        return nil
}

func (c *Config) hasAnyGatewaySecret() bool {
        return c.TripayPrivateKey != "" || c.MidtransServerKey != "" ||
                c.XenditSecretKey != "" || c.DuitkuAPIKey != ""
}

// GatewayConfigured mengembalikan true jika provider punya secret.
func (c *Config) GatewayConfigured(name string) bool {
        switch name {
        case "tripay":
                return c.TripayAPIKey != "" && c.TripayPrivateKey != "" && c.TripayMerchantCode != ""
        case "midtrans":
                return c.MidtransServerKey != ""
        case "xendit":
                return c.XenditSecretKey != ""
        case "duitku":
                return c.DuitkuMerchantCode != "" && c.DuitkuAPIKey != ""
        case "qris_static":
                return c.QrisStaticEnabled && c.QrisStaticPayload != ""
        }
        return false
}

func checkCIDR(cidr string) error {
        if !strings.Contains(cidr, "/") {
                return fmt.Errorf("%q bukan CIDR", cidr)
        }
        // validasi ringan tanpa import net di sini: bentuk a.b.c.d/len
        parts := strings.SplitN(cidr, "/", 2)
        oct := strings.Split(parts[0], ".")
        if len(oct) == 4 {
                for _, o := range oct {
                        n, err := strconv.Atoi(o)
                        if err != nil || n < 0 || n > 255 {
                                return fmt.Errorf("%q invalid", cidr)
                        }
                }
                n, err := strconv.Atoi(parts[1])
                if err != nil || n < 0 || n > 32 {
                        return fmt.Errorf("%q prefix invalid", cidr)
                }
                return nil
        }
        // IPv6: hanya cek prefix
        n, err := strconv.Atoi(parts[1])
        if err != nil || n < 0 || n > 128 || parts[0] == "" {
                return fmt.Errorf("%q invalid", cidr)
        }
        return nil
}

func contains(list []string, v string) bool {
        for _, s := range list {
                if s == v {
                        return true
                }
        }
        return false
}

func randomHex(n int) (string, error) {
        b := make([]byte, n)
        if _, err := rand.Read(b); err != nil {
                return "", err
        }
        return hex.EncodeToString(b), nil
}
