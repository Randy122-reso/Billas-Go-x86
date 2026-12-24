// channels.go — implementasi ChannelSender untuk Telegram, webhook HMAC,
// email SMTP, WhatsApp gateway, dan ntfy (§12 Notifikasi, §16 SSRF Nodara).
// Aturan bersama semua kanal:
//   - URL hanya dari config admin/env, skema http/https saja.
//   - http.Client timeout 10 detik dan redirect ditolak (SSRF-safe).
//   - Status respons bukan 2xx dianggap gagal (status code disebut di error).
//   - Secret tidak pernah tampil di pesan error (termasuk echo dari server,
//     karena body respons tidak pernah ikut di error).
package nodara

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// notifyHTTPTimeout timeout kirim per kanal (§12: dispatcher timeout 10 detik).
const notifyHTTPTimeout = 10 * time.Second

var (
	notifyClientOnce sync.Once
	notifyClient     *http.Client
)

// defaultNotifyClient satu http.Client bersama untuk semua kanal yang tidak
// membawa HTTPClient sendiri: timeout 10 detik, redirect ditolak.
func defaultNotifyClient() *http.Client {
	notifyClientOnce.Do(func() {
		notifyClient = &http.Client{
			Timeout: notifyHTTPTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return errors.New("redirect ditolak untuk kanal notifikasi")
			},
		}
	})
	return notifyClient
}

// channelClient pakai client kanal bila diisi, selain itu client bersama.
func channelClient(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return defaultNotifyClient()
}

// checkChannelURL memvalidasi URL kanal: skema wajib http/https (SSRF §16).
func checkChannelURL(channel, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("%s: URL wajib skema http/https", channel)
	}
	return nil
}

// requestError merapikan error http.Client: url.Error memuat URL lengkap
// (untuk Telegram, path URL berisi token bot) — URL dibuang, hanya sebabnya.
func requestError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err
	}
	return err
}

// fullMessageText gabungan judul + body untuk kanal tanpa header terpisah.
func fullMessageText(msg CanonicalMessage) string {
	return msg.Title + "\n" + msg.Body
}

// sendJSONRequest helper POST JSON umum untuk kanal berbasis HTTP.
func sendJSONRequest(ctx context.Context, cl *http.Client, channel, endpoint string, extra http.Header, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("%s: menyusun payload gagal: %v", channel, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		// Error konstruksi bisa memuat endpoint (token bot di path) — buang.
		return fmt.Errorf("%s: menyusun request gagal", channel)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, vals := range extra {
		for _, v := range vals {
			req.Header.Add(key, v)
		}
	}
	resp, err := cl.Do(req)
	if err != nil {
		return fmt.Errorf("%s: kirim gagal: %v", channel, requestError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		// Body respons tidak ikut di error: bisa berisi echo dari server
		// yang meniru secret — cukup status code.
		return fmt.Errorf("%s: status %d", channel, resp.StatusCode)
	}
	return nil
}

// ChannelConfigTelegram bentuk config_json kanal Telegram (non-secret);
// token bot diambil dari env yang dirujuk secret_ref, bukan dari sini.
type ChannelConfigTelegram struct {
	ChatID    string `json:"chat_id"`
	ParseMode string `json:"parse_mode,omitempty"`
}

// TelegramChannel kanal Bot API sendMessage (§12 Notifikasi).
type TelegramChannel struct {
	ChatID     string
	ParseMode  string // HTML atau Markdown sesuai config kanal
	BaseURL    string // default https://api.telegram.org
	HTTPClient *http.Client
}

// telegramEndpoint menyusun URL endpoint sendMessage dengan validasi skema
// dasar dulu, supaya token tidak pernah menyusup ke pesan error validasi.
func telegramEndpoint(baseURL, secret string) (string, error) {
	base := strings.TrimSpace(baseURL)
	if base == "" {
		base = "https://api.telegram.org"
	}
	if err := checkChannelURL("telegram", base); err != nil {
		return "", err
	}
	return strings.TrimRight(base, "/") + "/bot" + secret + "/sendMessage", nil
}

func (c TelegramChannel) Name() string { return "telegram" }

func (c TelegramChannel) Send(ctx context.Context, msg CanonicalMessage, secret string) error {
	if strings.TrimSpace(secret) == "" {
		return fmt.Errorf("telegram: secret kosong")
	}
	if strings.TrimSpace(c.ChatID) == "" {
		return fmt.Errorf("telegram: chat_id kosong")
	}
	endpoint, err := telegramEndpoint(c.BaseURL, secret)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"chat_id":                  c.ChatID,
		"text":                     fullMessageText(msg),
		"disable_web_page_preview": true,
	}
	if c.ParseMode != "" {
		payload["parse_mode"] = c.ParseMode
	}
	return sendJSONRequest(ctx, channelClient(c.HTTPClient), "telegram", endpoint, nil, payload)
}

// WebhookChannel POST JSON pesan kanonik {title, body} dengan header
// X-Billas-Signature: sha256=<hex HMAC-SHA256(body, secret)>.
type WebhookChannel struct {
	URL        string
	HTTPClient *http.Client
}

func (c WebhookChannel) Name() string { return "webhook" }

func (c WebhookChannel) Send(ctx context.Context, msg CanonicalMessage, secret string) error {
	if err := checkChannelURL("webhook", c.URL); err != nil {
		return err
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("webhook: menyusun payload gagal: %v", err)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("webhook: menyusun request gagal")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Billas-Signature", signature)
	resp, err := channelClient(c.HTTPClient).Do(req)
	if err != nil {
		return fmt.Errorf("webhook: kirim gagal: %v", requestError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webhook: status %d", resp.StatusCode)
	}
	return nil
}

// EmailChannel kirim email via SMTP: STARTTLS bila ditawarkan server, atau
// TLS implisit saat UseTLS=true (port 465). Send menerima password SMTP
// sebagai secret; nilai env NODARA_SECRET_SMTP "host:port:username:password"
// diparse ParseSMTPSecret oleh pemanggil untuk menyusun struct ini.
type EmailChannel struct {
	Host       string
	Port       int
	Username   string
	From       string
	To         string
	UseTLS     bool
	HTTPClient *http.Client // tidak dipakai SMTP; konsistensi struktur saja
}

func (c EmailChannel) Name() string { return "email" }

func (c EmailChannel) Send(ctx context.Context, msg CanonicalMessage, secret string) error {
	host := strings.TrimSpace(c.Host)
	if host == "" {
		return fmt.Errorf("email: host SMTP kosong")
	}
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("email: port SMTP invalid")
	}
	from := strings.TrimSpace(c.From)
	if from == "" {
		from = strings.TrimSpace(c.Username)
	}
	if from == "" {
		return fmt.Errorf("email: pengirim (from) kosong")
	}
	to := strings.TrimSpace(c.To)
	if to == "" {
		return fmt.Errorf("email: penerima (to) kosong")
	}
	data := c.buildMessage(msg)
	var auth smtp.Auth
	if c.Username != "" && secret != "" {
		auth = smtp.PlainAuth("", c.Username, secret, host)
	}
	if err := sendSMTP(ctx, host, c.Port, auth, from, to, data, c.UseTLS); err != nil {
		return fmt.Errorf("email: %v", err)
	}
	return nil
}

// buildMessage menyusun MIME sederhana: To, From, Subject (RFC 2047 agar
// aman non-ASCII), MIME-Version, dan Content-Type UTF-8. Akhir baris body
// dinormalisasi ke CRLF sesuai konvensi SMTP.
func (c EmailChannel) buildMessage(msg CanonicalMessage) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", c.From)
	fmt.Fprintf(&b, "To: %s\r\n", c.To)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", msg.Title))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	body := strings.ReplaceAll(strings.ReplaceAll(msg.Body, "\r\n", "\n"), "\n", "\r\n")
	b.WriteString(body)
	b.WriteString("\r\n")
	return b.Bytes()
}

// sendSMTP dial SMTP dengan deadline 10 detik, STARTTLS bila ditawarkan
// (atau TLS implisit saat useTLS), lalu Mail/Rcpt/Data/Quit.
func sendSMTP(ctx context.Context, host string, port int, auth smtp.Auth, from, to string, data []byte, useTLS bool) error {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := &net.Dialer{Timeout: notifyHTTPTimeout}
	var conn net.Conn
	var err error
	if useTLS {
		td := &tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}
		conn, err = td.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("dial gagal: %v", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(notifyHTTPTimeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	cl, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("handshake gagal: %v", err)
	}
	defer cl.Close()

	if !useTLS {
		if ok, _ := cl.Extension("STARTTLS"); ok {
			if err = cl.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("STARTTLS gagal: %v", err)
			}
		}
	}
	if auth != nil {
		if err = cl.Auth(auth); err != nil {
			return fmt.Errorf("autentikasi gagal: %v", err)
		}
	}
	if err = cl.Mail(from); err != nil {
		return fmt.Errorf("MAIL FROM gagal: %v", err)
	}
	if err = cl.Rcpt(to); err != nil {
		return fmt.Errorf("RCPT TO gagal: %v", err)
	}
	w, err := cl.Data()
	if err != nil {
		return fmt.Errorf("DATA gagal: %v", err)
	}
	if _, err = w.Write(data); err != nil {
		_ = w.Close()
		return fmt.Errorf("menulis isi gagal: %v", err)
	}
	if err = w.Close(); err != nil {
		return fmt.Errorf("menutup DATA gagal: %v", err)
	}
	return cl.Quit()
}

// ParseSMTPSecret mem-parse nilai env NODARA_SECRET_SMTP berformat
// "host:port:username:password". Password boleh memuat ':' (SplitN 4).
func ParseSMTPSecret(secret string) (host string, port int, username, password string, err error) {
	parts := strings.SplitN(strings.TrimSpace(secret), ":", 4)
	if len(parts) != 4 {
		return "", 0, "", "", fmt.Errorf("secret SMTP wajib format host:port:username:password")
	}
	port, perr := strconv.Atoi(strings.TrimSpace(parts[1]))
	if perr != nil || port <= 0 || port > 65535 {
		return "", 0, "", "", fmt.Errorf("port SMTP invalid di secret SMTP")
	}
	host = strings.TrimSpace(parts[0])
	username = parts[2]
	password = parts[3]
	if host == "" || username == "" {
		return "", 0, "", "", fmt.Errorf("host dan username SMTP wajib terisi")
	}
	return host, port, username, password, nil
}

// WhatsAppChannel POST ke gateway pilihan operator dengan template pesan
// yang sama (§12 Notifikasi). Secret gateway dikirim sebagai field token
// sesuai kontrak gateway operator.
type WhatsAppChannel struct {
	URL        string
	HTTPClient *http.Client
}

func (c WhatsAppChannel) Name() string { return "whatsapp" }

func (c WhatsAppChannel) Send(ctx context.Context, msg CanonicalMessage, secret string) error {
	if err := checkChannelURL("whatsapp", c.URL); err != nil {
		return err
	}
	payload := map[string]any{
		"message": fullMessageText(msg),
		"token":   secret,
	}
	return sendJSONRequest(ctx, channelClient(c.HTTPClient), "whatsapp", c.URL, nil, payload)
}

// NtfyChannel POST ke topic ntfy: body = isi pesan, judul di header Title,
// Authorization Bearer hanya bila secret tidak kosong (token opsional).
type NtfyChannel struct {
	URL        string
	HTTPClient *http.Client
}

func (c NtfyChannel) Name() string { return "ntfy" }

func (c NtfyChannel) Send(ctx context.Context, msg CanonicalMessage, secret string) error {
	if err := checkChannelURL("ntfy", c.URL); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, strings.NewReader(msg.Body))
	if err != nil {
		return fmt.Errorf("ntfy: menyusun request gagal")
	}
	req.Header.Set("Title", msg.Title)
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := channelClient(c.HTTPClient).Do(req)
	if err != nil {
		return fmt.Errorf("ntfy: kirim gagal: %v", requestError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("ntfy: status %d", resp.StatusCode)
	}
	return nil
}
