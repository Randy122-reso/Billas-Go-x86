// factory.go — peta nama ke provider §12.1 dan pemilihan gateway dari fallback
// chain (§10): default gateway pertama dicoba; provider tanpa secret dilewati
// dan dicatat di /ready sebagai tidak terkonfigurasi.
package gateway

import (
        "fmt"
)

// Deps kredensial semua provider (dari config).
type Deps struct {
        TripayAPIKey       string
        TripayPrivateKey   string
        TripayMerchantCode string
        TripayMode         string

        MidtransServerKey       string
        MidtransClientKey       string
        MidtransSignatureSecret string
        MidtransMode            string

        XenditSecretKey    string
        XenditWebhookToken string
        XenditMode         string

        DuitkuMerchantCode string
        DuitkuAPIKey       string
        DuitkuMode         string
}

// Build memetakan nama ke provider. Hanya 5 nama yang dikenal (Bab 21).
func Build(d Deps) (map[string]Provider, error) {
        out := map[string]Provider{
                "tripay":   &Tripay{APIKey: d.TripayAPIKey, PrivateKey: d.TripayPrivateKey, MerchantCode: d.TripayMerchantCode, Mode: d.TripayMode},
                "midtrans": &Midtrans{ServerKey: d.MidtransServerKey, ClientKey: d.MidtransClientKey, SignatureSecret: d.MidtransSignatureSecret, Mode: d.MidtransMode},
                "xendit":   &Xendit{SecretKey: d.XenditSecretKey, WebhookToken: d.XenditWebhookToken, Mode: d.XenditMode},
                "duitku":   &Duitku{MerchantCode: d.DuitkuMerchantCode, APIKey: d.DuitkuAPIKey, Mode: d.DuitkuMode},
        }
        return out, nil
}

// KnownProvider memvalidasi nama provider (error boot bila tidak dikenal).
func KnownProvider(name string) error {
        switch name {
        case "tripay", "midtrans", "xendit", "duitku", "qris_static":
                return nil
        }
        return fmt.Errorf("provider tidak dikenal: %q", name)
}

// ConfiguredProvider menilai secret provider terisi dari Deps (untuk /ready).
func (d Deps) ConfiguredProvider(name string) bool {
        switch name {
        case "tripay":
                return d.TripayAPIKey != "" && d.TripayPrivateKey != "" && d.TripayMerchantCode != ""
        case "midtrans":
                return d.MidtransServerKey != ""
        case "xendit":
                return d.XenditSecretKey != ""
        case "duitku":
                return d.DuitkuMerchantCode != "" && d.DuitkuAPIKey != ""
        }
        return false
}
