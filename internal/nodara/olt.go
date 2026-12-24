// olt.go — kontrak provider OLT, model ONU, pencocokan pelanggan, label
// kepastian, dan circuit breaker (§12 OLT). Modul 11 read-only: tidak ada
// jalur tulis ke RouterOS maupun OLT. Fungsi pencocokan dan label murni
// supaya testable tanpa jaringan.
package nodara

import (
	"context"
	"strings"
	"sync"
	"time"
)

// ONUStatus status ONU dari provider OLT.
type ONUStatus string

const (
	ONUOnline    ONUStatus = "online"
	ONUOffline   ONUStatus = "offline"
	ONULOS       ONUStatus = "los"
	ONUDyingGasp ONUStatus = "dying_gasp"
	ONUUnknown   ONUStatus = "unknown"
)

// ONU satu temuan OLT. Key unik per provider (index SNMP atau onu_key file).
// RxDbm/TxDbm nil berarti data daya optik tidak tersedia.
type ONU struct {
	Key          string
	PonLabel     string
	Serial       string
	MAC          string
	Status       ONUStatus
	RxDbm        *float64
	TxDbm        *float64
	LastChangeAt *string
}

// SourceConfig konfigurasi satu sumber di nodara_olt_sources (non-secret).
// Secret (mis. community SNMP) tidak pernah di sini — hanya secret_ref.
type SourceConfig struct {
	VendorProfile string // profil vendor untuk snmp: generic | huawei | ...
	Host          string
	Port          int
	ConfigJSON    string // payload non-secret untuk provider file-import
}

// OLTProvider sumber status ONU: snmp, file-import, atau none (kosong).
// Implementasi wajib read-only dan tidak membocorkan secret di error.
type OLTProvider interface {
	Fetch(ctx context.Context, cfg SourceConfig, secret string) ([]ONU, error)
}

// CustomerONURef referensi ikatan pelanggan → ONU (customers.onu_serial /
// onu_mac, termasuk ikatan manual admin yang sudah tercatat di situ).
type CustomerONURef struct {
	CustomerID int64
	Serial     string
	MAC        string
}

// ONUMatch hasil pencocokan satu ONU. CustomerID nil berarti temuan OLT
// yang tidak cocok pelanggan mana pun (tetap tersimpan, tidak membuat
// pelanggan baru).
type ONUMatch struct {
	ONU        ONU
	CustomerID *int64
}

// MatchONUs mencocokkan ONU ke pelanggan berurutan (§12 OLT):
//  1. serial sama (non-kosong, dibandingkan case-insensitive setelah trim),
//  2. MAC sama (non-kosong, case-insensitive, dinormalisasi tanpa titik
//     dua/karakter non-hex),
//  3. ikatan manual admin sudah tercermin di Serial/MAC ref.
//
// Satu pelanggan maksimal cocok 1 ONU dan satu ONU maksimal 1 pelanggan;
// ONU tanpa pasangan tetap ada di hasil dengan CustomerID nil.
func MatchONUs(onus []ONU, customers []CustomerONURef) []ONUMatch {
	hasil := make([]ONUMatch, 0, len(onus))
	dipakai := make([]bool, len(customers))
	for _, onu := range onus {
		m := ONUMatch{ONU: onu}

		// 1) Pencocokan serial lebih diprioritaskan daripada MAC.
		if onu.Serial != "" {
			for i, ref := range customers {
				if dipakai[i] || ref.Serial == "" {
					continue
				}
				if strings.EqualFold(strings.TrimSpace(onu.Serial), strings.TrimSpace(ref.Serial)) {
					id := ref.CustomerID
					m.CustomerID = &id
					dipakai[i] = true
					break
				}
			}
		}

		// 2) Pencocokan MAC ternormalisasi.
		if m.CustomerID == nil && onu.MAC != "" {
			mac := NormalizeONUMAC(onu.MAC)
			if mac != "" {
				for i, ref := range customers {
					if dipakai[i] || ref.MAC == "" {
						continue
					}
					if mac == NormalizeONUMAC(ref.MAC) {
						id := ref.CustomerID
						m.CustomerID = &id
						dipakai[i] = true
						break
					}
				}
			}
		}

		hasil = append(hasil, m)
	}
	return hasil
}

// NormalizeONUMAC menormalkan MAC untuk pencocokan: lowercase dan hanya
// karakter hex yang tersisa (tanpa titik dua, strip, titik, spasi).
func NormalizeONUMAC(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	var b strings.Builder
	b.Grow(len(v))
	for _, r := range v {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// CertaintyLabel label kepastian di UI (§12 OLT). Persis salah satu dari:
// "Sesuai", "Diduga down dari PPPoE", "ONU LOS serentak, dugaan kuat fiber
// putus", "ONU online, cek router pelanggan", "ONU dying gasp, dugaan
// listrik padam", "ONU offline".
func CertaintyLabel(pppoeOnline bool, onu *ONU) string {
	if pppoeOnline {
		return "Sesuai"
	}
	if onu == nil || onu.Status == ONUUnknown || onu.Status == "" {
		// Tidak ada data ONU / status tidak diketahui: kesimpulan hanya dari PPPoE.
		return "Diduga down dari PPPoE"
	}
	switch onu.Status {
	case ONULOS:
		return "ONU LOS serentak, dugaan kuat fiber putus"
	case ONUOnline:
		return "ONU online, cek router pelanggan"
	case ONUDyingGasp:
		return "ONU dying gasp, dugaan listrik padam"
	default:
		return "ONU offline"
	}
}

// CircuitBreaker pelindung provider OLT: setelah gagal berturut-turut
// mencapai FailureThreshold, breaker terbuka sampai lastFailAt + OpenSeconds
// (default 300 detik, §12 OLT). Status PPPoE dan peta tetap jalan saat
// terbuka. Aman dipakai dari beberapa goroutine.
type CircuitBreaker struct {
	FailureThreshold int // jumlah gagal berturut-turut; <=0 berarti 1
	OpenSeconds      int // durasi terbuka; <=0 berarti 300 detik

	mu               sync.Mutex
	consecutiveFails int
	lastFailAt       time.Time
	open             bool
}

// NewCircuitBreaker konstruktor dengan default normatif (1 gagal membuka,
// 300 detik) bila argumen tidak wajar.
func NewCircuitBreaker(failureThreshold, openSeconds int) *CircuitBreaker {
	if failureThreshold < 1 {
		failureThreshold = 1
	}
	if openSeconds < 1 {
		openSeconds = 300
	}
	return &CircuitBreaker{FailureThreshold: failureThreshold, OpenSeconds: openSeconds}
}

func (b *CircuitBreaker) threshold() int {
	if b.FailureThreshold < 1 {
		return 1
	}
	return b.FailureThreshold
}

func (b *CircuitBreaker) openSeconds() int {
	if b.OpenSeconds < 1 {
		return 300
	}
	return b.OpenSeconds
}

// Allow true bila panggilan provider boleh dicoba. Breaker yang terbuka
// menutup kembali otomatis saat now >= lastFailAt + OpenSeconds.
func (b *CircuitBreaker) Allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.open {
		if now.Sub(b.lastFailAt) >= time.Duration(b.openSeconds())*time.Second {
			b.open = false
			b.consecutiveFails = 0
			return true
		}
		return false
	}
	return b.consecutiveFails < b.threshold()
}

// RecordFailure mencatat 1 kegagalan; gagal berturut-turut >= threshold
// membuka breaker sampai lastFailAt + OpenSeconds.
func (b *CircuitBreaker) RecordFailure(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.consecutiveFails++
	b.lastFailAt = now
	if b.consecutiveFails >= b.threshold() {
		b.open = true
	}
}

// RecordSuccess menutup breaker dan mengreset penghitung gagal berturut-turut.
func (b *CircuitBreaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.consecutiveFails = 0
	b.open = false
}
