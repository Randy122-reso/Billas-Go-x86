// channels_test.go — kanal Telegram/webhook/email/WhatsApp/ntfy melawan
// httptest.Server, redirect ditolak, skema divalidasi, dan secret tidak
// pernah muncul di pesan error.
package nodara

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var testMsg = CanonicalMessage{Title: "HJB-ODP-03 diduga down", Body: "Offline: 7 dari 10"}

// echoErrorHandler server yang menaruh path URL dan isi body ke respons
// error — kalau implementasi ikut memuat body respons di error, secret
// bocor dan test ini gagal.
func echoErrorHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write(append([]byte(r.URL.Path+"\n"), body...))
}

func TestTelegramChannelSend(t *testing.T) {
	const token = "TELEGRAMTESTTOKEN123"
	var (
		gotPath string
		gotChat string
		gotText string
		gotDWPP bool
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var payload struct {
			ChatID                any    `json:"chat_id"`
			Text                  string `json:"text"`
			DisableWebPagePreview bool   `json:"disable_web_page_preview"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if s, ok := payload.ChatID.(string); ok {
			gotChat = s
		}
		gotText = payload.Text
		gotDWPP = payload.DisableWebPagePreview
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	ch := TelegramChannel{ChatID: "12345", BaseURL: srv.URL}
	if err := ch.Send(context.Background(), testMsg, token); err != nil {
		t.Fatalf("telegram send harus sukses: %v", err)
	}
	if gotPath != "/bot"+token+"/sendMessage" {
		t.Fatalf("path endpoint salah: %q", gotPath)
	}
	if gotChat != "12345" {
		t.Fatalf("chat_id salah: %q", gotChat)
	}
	if !strings.Contains(gotText, "HJB-ODP-03") || !strings.Contains(gotText, "Offline: 7") {
		t.Fatalf("text salah: %q", gotText)
	}
	if !gotDWPP {
		t.Fatal("disable_web_page_preview harus true")
	}

	// chat_id kosong ditolak sebelum request.
	if err := (TelegramChannel{BaseURL: srv.URL}).Send(context.Background(), testMsg, token); err == nil {
		t.Fatal("chat_id kosong harus error")
	}
}

func TestTelegramEndpointDefault(t *testing.T) {
	url, err := telegramEndpoint("", "tok")
	if err != nil {
		t.Fatalf("endpoint default harus sukses: %v", err)
	}
	if url != "https://api.telegram.org/bottok/sendMessage" {
		t.Fatalf("endpoint default salah: %q", url)
	}
	if _, err := telegramEndpoint("ftp://contoh.id", "tok"); err == nil ||
		strings.Contains(err.Error(), "tok") {
		t.Fatalf("skema invalid harus error tanpa menyebut token: %v", err)
	}
}

func TestChannelStatus500Gagal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	if err := (TelegramChannel{ChatID: "1", BaseURL: srv.URL}).Send(context.Background(), testMsg, "tok"); err == nil ||
		!strings.Contains(err.Error(), "500") {
		t.Fatalf("telegram 500 harus error berisi status: %v", err)
	}
	if err := (WebhookChannel{URL: srv.URL}).Send(context.Background(), testMsg, "k"); err == nil ||
		!strings.Contains(err.Error(), "500") {
		t.Fatalf("webhook 500 harus error berisi status: %v", err)
	}
	if err := (WhatsAppChannel{URL: srv.URL}).Send(context.Background(), testMsg, "k"); err == nil ||
		!strings.Contains(err.Error(), "500") {
		t.Fatalf("whatsapp 500 harus error berisi status: %v", err)
	}
	if err := (NtfyChannel{URL: srv.URL}).Send(context.Background(), testMsg, "k"); err == nil ||
		!strings.Contains(err.Error(), "500") {
		t.Fatalf("ntfy 500 harus error berisi status: %v", err)
	}
}

func TestChannelErrorTidakBocorkanSecret(t *testing.T) {
	const token = "TOKENRAHASIAJANGANDIBOCORKAN"
	srv := httptest.NewServer(http.HandlerFunc(echoErrorHandler))
	defer srv.Close()

	// Telegram: token ada di path URL (echo ke respons error oleh server).
	err := (TelegramChannel{ChatID: "1", BaseURL: srv.URL}).Send(context.Background(), testMsg, token)
	if err == nil {
		t.Fatal("harus error")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("error membocorkan token bot: %q", err.Error())
	}
	// Webhook: secret di header — server echo header ke respons error.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(r.Header.Get("X-Billas-Signature")))
	}))
	defer srv2.Close()
	err = (WebhookChannel{URL: srv2.URL}).Send(context.Background(), testMsg, "HMACSECRET123")
	if err == nil || strings.Contains(err.Error(), "HMACSECRET123") {
		t.Fatalf("error webhook membocorkan secret: %v", err)
	}
}

func TestWebhookChannelSignatureHMAC(t *testing.T) {
	const secret = "webhook-secret"
	var gotSig string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-Billas-Signature")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	wh := WebhookChannel{URL: srv.URL}
	if err := wh.Send(context.Background(), testMsg, secret); err != nil {
		t.Fatalf("webhook send harus sukses: %v", err)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(gotBody)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if gotSig != want {
		t.Fatalf("signature salah:\n dapat %q\n want %q", gotSig, want)
	}
	var p map[string]string
	if err := json.Unmarshal(gotBody, &p); err != nil {
		t.Fatalf("body bukan JSON: %v", err)
	}
	if p["title"] != testMsg.Title || p["body"] != testMsg.Body {
		t.Fatalf("payload kanonik salah: %v", p)
	}
}

func TestNtfyChannelSend(t *testing.T) {
	var gotTitle, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTitle = r.Header.Get("Title")
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ch := NtfyChannel{URL: srv.URL + "/topic-billing"}
	if err := ch.Send(context.Background(), testMsg, "ntfy-token"); err != nil {
		t.Fatalf("ntfy send harus sukses: %v", err)
	}
	if gotTitle != testMsg.Title {
		t.Fatalf("header Title salah: %q", gotTitle)
	}
	if gotAuth != "Bearer ntfy-token" {
		t.Fatalf("Authorization salah: %q", gotAuth)
	}
	if gotBody != testMsg.Body {
		t.Fatalf("body ntfy harus isi pesan: %q", gotBody)
	}

	// Tanpa secret: tanpa header Authorization.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv2.Close()
	if err := (NtfyChannel{URL: srv2.URL}).Send(context.Background(), testMsg, ""); err != nil {
		t.Fatalf("ntfy tanpa token harus sukses: %v", err)
	}
	if gotAuth != "" {
		t.Fatalf("tanpa token Authorization harus kosong: %q", gotAuth)
	}
}

func TestWhatsAppChannelSend(t *testing.T) {
	const secret = "WA-GATEWAY-TOKEN"
	var gotToken, gotMessage string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Message string `json:"message"`
			Token   string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		gotMessage = payload.Message
		gotToken = payload.Token
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if err := (WhatsAppChannel{URL: srv.URL}).Send(context.Background(), testMsg, secret); err != nil {
		t.Fatalf("whatsapp send harus sukses: %v", err)
	}
	if gotToken != secret {
		t.Fatalf("token gateway salah: %q", gotToken)
	}
	if !strings.Contains(gotMessage, testMsg.Title) || !strings.Contains(gotMessage, testMsg.Body) {
		t.Fatalf("message salah: %q", gotMessage)
	}
}

func TestKanalRedirectDitolak(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/tujuan", http.StatusFound)
	}))
	defer srv.Close()

	for _, ch := range []ChannelSender{
		TelegramChannel{ChatID: "1", BaseURL: srv.URL},
		WebhookChannel{URL: srv.URL},
		WhatsAppChannel{URL: srv.URL},
		NtfyChannel{URL: srv.URL},
	} {
		err := ch.Send(context.Background(), testMsg, "k")
		if err == nil || !strings.Contains(err.Error(), "redirect") {
			t.Fatalf("%s: redirect harus ditolak, dapat: %v", ch.Name(), err)
		}
	}
}

func TestKanalSkemaURLDitolak(t *testing.T) {
	for _, ch := range []ChannelSender{
		WebhookChannel{URL: "ftp://contoh.id/x"},
		WhatsAppChannel{URL: "javascript:alert(1)"},
		NtfyChannel{URL: "file:///etc/passwd"},
	} {
		err := ch.Send(context.Background(), testMsg, "k")
		if err == nil || !strings.Contains(err.Error(), "http/https") {
			t.Fatalf("%s: skema invalid harus ditolak, dapat: %v", ch.Name(), err)
		}
	}
}

func TestParseSMTPSecret(t *testing.T) {
	host, port, user, pass, err := ParseSMTPSecret("smtp.contoh.id:587:billing@contoh.id:rahasia:lagi")
	if err != nil {
		t.Fatalf("parse gagal: %v", err)
	}
	if host != "smtp.contoh.id" || port != 587 || user != "billing@contoh.id" || pass != "rahasia:lagi" {
		t.Fatalf("hasil parse salah: %q %d %q %q", host, port, user, pass)
	}
	for _, bad := range []string{
		"",
		"host:587",
		"host:587:user",
		"host:abc:user:pass",
		":587:user:pass",
		"host:587::pass",
		"host:70000:user:pass",
	} {
		if _, _, _, _, err := ParseSMTPSecret(bad); err == nil {
			t.Fatalf("secret %q harus ditolak", bad)
		}
	}
}

func TestEmailChannelBuildMessage(t *testing.T) {
	c := EmailChannel{
		Host: "smtp.contoh.id", Port: 587,
		Username: "billing@contoh.id", From: "billing@contoh.id", To: "admin@contoh.id",
	}
	data := c.buildMessage(CanonicalMessage{Title: "ODP diduga down", Body: "baris1\nbaris2"})
	s := string(data)
	for _, want := range []string{
		"From: billing@contoh.id\r\n",
		"To: admin@contoh.id\r\n",
		"Subject: ",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"baris1\r\nbaris2",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("pesan email harus memuat %q:\n%s", want, s)
		}
	}

	// Validasi field tanpa menyentuh SMTP nyata (dial tidak pernah terjadi).
	noTo := EmailChannel{Host: c.Host, Port: c.Port, Username: c.Username, From: c.From}
	if err := noTo.Send(context.Background(), CanonicalMessage{}, "pass"); err == nil ||
		!strings.Contains(err.Error(), "penerima") {
		t.Fatalf("tanpa To harus error: %v", err)
	}
	if err := (EmailChannel{Port: 587, From: "f@x.id", To: "t@x.id"}).
		Send(context.Background(), CanonicalMessage{}, "pass"); err == nil ||
		!strings.Contains(err.Error(), "host SMTP") {
		t.Fatalf("tanpa host harus error: %v", err)
	}
	if err := (EmailChannel{Host: "smtp.x.id", Port: 0, From: "f@x.id", To: "t@x.id"}).
		Send(context.Background(), CanonicalMessage{}, "pass"); err == nil ||
		!strings.Contains(err.Error(), "port SMTP") {
		t.Fatalf("port 0 harus error: %v", err)
	}
}
