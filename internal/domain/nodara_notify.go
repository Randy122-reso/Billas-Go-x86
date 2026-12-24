// nodara_notify.go — penyusun pengirim kanal notifikasi dari config kanal
// (§12.10 Notifikasi). Secret selalu dari env yang dirujuk secret_ref, tidak
// pernah dari config_json; kegagalan menyusun kanal tidak menghentikan lain.
package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Randy122-reso/Billas-Go-x86/internal/config"
	"github.com/Randy122-reso/Billas-Go-x86/internal/nodara"
	"github.com/Randy122-reso/Billas-Go-x86/internal/store"
)

// notifyClient timeout kirim kanal 10 detik (§12.10 Dispatcher).
func notifyClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Second}
}

// resolveSecretRef membaca env yang dirujuk secret_ref kanal. Format ref:
// nama env utuh (NODARA_SECRET_TELEGRAM) atau pendek (TELEGRAM).
func resolveSecretRef(ref string, cfg config.NodaraConfig) string {
	key := strings.ToUpper(strings.TrimSpace(ref))
	key = strings.TrimPrefix(key, "NODARA_SECRET_")
	switch key {
	case "TELEGRAM":
		return cfg.SecretTelegram
	case "WEBHOOK":
		return cfg.SecretWebhook
	case "SMTP":
		return cfg.SecretSMTP
	case "WHATSAPP":
		return cfg.SecretWhatsApp
	case "NTFY":
		return cfg.SecretNtfy
	case "OLT_SNMP":
		return cfg.SecretOLTSNMP
	}
	return ""
}

// emailSender pembungkus EmailChannel dengan password SMTP hasil parse env
// supaya kontrak Send(ctx, msg, secret) tetap seragam di dispatcher.
type emailSender struct {
	inner    nodara.EmailChannel
	password string
}

func (e emailSender) Name() string { return "email" }

func (e emailSender) Send(ctx context.Context, msg nodara.CanonicalMessage, _ string) error {
	return e.inner.Send(ctx, msg, e.password)
}

// buildSender menyusun ChannelSender dari config_json kanal + secret env.
func buildSender(ch *store.NodaraChannel, secret string) (nodara.ChannelSender, error) {
	cfg := map[string]any{}
	if strings.TrimSpace(ch.ConfigJSON) != "" {
		if err := json.Unmarshal([]byte(ch.ConfigJSON), &cfg); err != nil {
			return nil, fmt.Errorf("config_json kanal %q tidak valid: %v", ch.Name, err)
		}
	}
	str := func(k string) string { s, _ := cfg[k].(string); return strings.TrimSpace(s) }
	boolean := func(k string) bool { v, _ := cfg[k].(bool); return v }

	switch strings.ToLower(ch.Type) {
	case "telegram":
		base := str("base_url")
		if base == "" {
			base = "https://api.telegram.org"
		}
		return nodara.TelegramChannel{
			ChatID: str("chat_id"), ParseMode: str("parse_mode"),
			BaseURL: base, HTTPClient: notifyClient(),
		}, nil
	case "webhook":
		return nodara.WebhookChannel{URL: str("url"), HTTPClient: notifyClient()}, nil
	case "email":
		// Env NODARA_SECRET_SMTP format "host:port:username:password" (§10).
		host, port, username, password, err := nodara.ParseSMTPSecret(secret)
		if err != nil {
			return nil, err
		}
		return emailSender{
			inner: nodara.EmailChannel{
				Host: host, Port: port, Username: username,
				From: str("from"), To: str("to"), UseTLS: boolean("tls"),
			},
			password: password,
		}, nil
	case "whatsapp":
		return nodara.WhatsAppChannel{URL: str("url"), HTTPClient: notifyClient()}, nil
	case "ntfy":
		return nodara.NtfyChannel{URL: str("url"), HTTPClient: notifyClient()}, nil
	}
	return nil, fmt.Errorf("tipe kanal %q tidak dikenal", ch.Type)
}
