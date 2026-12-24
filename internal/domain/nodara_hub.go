// nodara_hub.go — hub SSE Modul 11 (Lampiran A.3b): delta status ke browser,
// heartbeat 25 detik di handler, maksimal 5 koneksi per sesi §13.
package domain

import (
	"sync"
)

// NodaraHub daftar pelanggan SSE aktif, dikelompokkan per sesi admin.
type NodaraHub struct {
	mu         sync.Mutex
	bySess     map[string]map[chan sseEvent]struct{}
	maxPerSess int
}

type sseEvent struct {
	Event string
	Data  string
}

// NewNodaraHub hub baru.
func NewNodaraHub() *NodaraHub {
	return &NodaraHub{bySess: map[string]map[chan sseEvent]struct{}{}, maxPerSess: 5}
}

// Subscribe mendaftarkan koneksi baru untuk sesi; false bila melebihi batas
// 5 koneksi per sesi (koneksi ke-6 ditolak 429 di handler).
func (h *NodaraHub) Subscribe(sessionKey string) (chan sseEvent, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.bySess == nil {
		h.bySess = map[string]map[chan sseEvent]struct{}{}
	}
	set := h.bySess[sessionKey]
	if set == nil {
		set = map[chan sseEvent]struct{}{}
		h.bySess[sessionKey] = set
	}
	if len(set) >= h.maxPerSess {
		return nil, false
	}
	ch := make(chan sseEvent, 64)
	set[ch] = struct{}{}
	return ch, true
}

// Unsubscribe melepas koneksi saat handler selesai.
func (h *NodaraHub) Unsubscribe(sessionKey string, ch chan sseEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set, ok := h.bySess[sessionKey]; ok {
		delete(set, ch)
		if len(set) == 0 {
			delete(h.bySess, sessionKey)
		}
	}
	close(ch)
}

// Subscribers jumlah koneksi sesi (untuk penjaga 429).
func (h *NodaraHub) Subscribers(sessionKey string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.bySess[sessionKey])
}

// TotalSubscribers jumlah seluruh koneksi aktif.
func (h *NodaraHub) TotalSubscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, set := range h.bySess {
		n += len(set)
	}
	return n
}

// Broadcast kirim delta ke semua pelanggan; antrian penuh dibuang (slow client
// tidak boleh menahan poller §13).
func (h *NodaraHub) Broadcast(event string, payload any) {
	data := JsonObj(payload)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, set := range h.bySess {
		for ch := range set {
			select {
			case ch <- sseEvent{Event: event, Data: data}:
			default: // antrian penuh: buang, client akan menerima snapshot berikutnya
			}
		}
	}
}
