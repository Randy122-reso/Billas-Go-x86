// notify.go — pesan kanonik dan helper notifikasi Modul 11 Nodara
// (§12 Notifikasi). Inti hanya membuat pesan kanonik; kanal adalah pelanggan
// outbox. Dedup key, cooldown, dan deteksi gangguan massal di sini murni
// (tanpa I/O) supaya mudah dites. Semua teks untuk pengguna Bahasa Indonesia.
package nodara

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// notifTimeLayout format timestamp TEXT database (§11.1).
const notifTimeLayout = "2006-01-02 15:04:05"

// CanonicalMessage pesan kanonik yang dikirim ke semua kanal aktif.
// Judul dan body sudah memuat node, wilayah, angka, sejak, penyebab, tautan.
type CanonicalMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// ChannelSender diimplementasi tiap kanal notifikasi (§12 Notifikasi).
// secret selalu berasal dari env yang dirujuk secret_ref (NODARA_SECRET_*),
// tidak pernah dari config_json. Implementasi wajib tidak membocorkan
// secret di pesan error dan menolak redirect (SSRF-safe, §16).
type ChannelSender interface {
	Name() string
	Send(ctx context.Context, msg CanonicalMessage, secret string) error
}

// BuildCanonicalMessage menyusun pesan kanonik: judul berisi node + wilayah,
// body memuat eligible/online/offline, sejak kapan, dugaan penyebab, dan
// tautan APP_URL/admin/nodara/map?node=<id> (tautan relatif bila appURL
// kosong). kind: node_down | node_up | router_down | router_mass_outage.
func BuildCanonicalMessage(kind, nodeName, wilayah string, eligible, online, offline int, since, cause, appURL string, nodeID int64) CanonicalMessage {
	lokasi := nodeName
	if wilayah != "" {
		lokasi = fmt.Sprintf("%s (%s)", nodeName, wilayah)
	}
	var title string
	switch kind {
	case "node_up":
		title = lokasi + " pulih online"
	case "router_down":
		title = "Router " + lokasi + " sync putus"
	case "router_mass_outage":
		title = "Gangguan massal di router " + lokasi
	default: // node_down
		title = lokasi + " diduga down"
	}

	link := "/admin/nodara/map?node=" + strconv.FormatInt(nodeID, 10)
	if appURL != "" {
		link = strings.TrimRight(appURL, "/") + link
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Node: %s\n", nodeName)
	fmt.Fprintf(&b, "Wilayah: %s\n", wilayah)
	fmt.Fprintf(&b, "Pelanggan eligible: %d\n", eligible)
	fmt.Fprintf(&b, "Online: %d\n", online)
	fmt.Fprintf(&b, "Offline: %d\n", offline)
	if since != "" {
		fmt.Fprintf(&b, "Sejak: %s\n", since)
	}
	if cause != "" {
		fmt.Fprintf(&b, "Dugaan penyebab: %s\n", cause)
	}
	fmt.Fprintf(&b, "Lihat peta: %s", link)
	return CanonicalMessage{Title: title, Body: b.String()}
}

// DedupKeyNodeDown membentuk dedup key "node-down:<node_id>:<status_since>".
func DedupKeyNodeDown(nodeID int64, statusSince string) string {
	return fmt.Sprintf("node-down:%d:%s", nodeID, statusSince)
}

// DedupKeyNodeUp membentuk dedup key "node-up:<node_id>:<status_since>".
func DedupKeyNodeUp(nodeID int64, statusSince string) string {
	return fmt.Sprintf("node-up:%d:%s", nodeID, statusSince)
}

// DedupKeyRouterDown membentuk dedup key "router-down:<router_id>:<sejak>".
func DedupKeyRouterDown(routerID int64, since string) string {
	return fmt.Sprintf("router-down:%d:%s", routerID, since)
}

// CooldownElapsed true bila sejak kirim terakhir sudah >= cooldownSeconds.
// Timestamp format "2006-01-02 15:04:05". Format salah dianggap belum lewat
// cooldown (aman dari spam: tidak pernah mengirim lebih cepat karena data
// rusak).
func CooldownElapsed(lastSentAt string, cooldownSeconds int, now string) bool {
	last, errLast := time.ParseInLocation(notifTimeLayout, lastSentAt, time.UTC)
	ref, errNow := time.ParseInLocation(notifTimeLayout, now, time.UTC)
	if errLast != nil || errNow != nil {
		return false
	}
	return ref.Sub(last) >= time.Duration(cooldownSeconds)*time.Second
}

// IsMassOutage true bila offline mencapai percent dari eligible (§4.11:
// gangguan massal jadi 1 notifikasi router, bukan puluhan notifikasi ODP).
// Eligible 0 tidak pernah dianggap massal.
func IsMassOutage(eligible, offline, percent int) bool {
	return eligible > 0 && offline*100 >= percent*eligible
}
