package support

import (
        "errors"
        "io"
        "net"
        "net/http"
        "strings"
)

// ClientInfo hasil resolusi alamat sumber dan skema request (§16.4).
type ClientInfo struct {
        SourceIP string // alamat sumber hasil aturan §16.4 (dipakai CIDR tepercaya, rate limit, log)
        HTTPS    bool   // true hanya jika request dianggap HTTPS
}

// TunnelSumber mengidentifikasi sumber ingress tepercaya untuk header forwarded.
type TunnelSumber struct {
        CloudflaredCIDRs []string // contoh: 172.29.18.3/32
        TailscaleCIDRs   []string
}

// ResolveClient menerapkan §16.4:
//   - Alamat sumber request diambil dari koneksi TCP.
//   - CF-Connecting-IP hanya dipercaya jika request datang dari IP container cloudflared.
//   - X-Forwarded-For hanya dipercaya dari container/host Tailscale.
//   - Header forwarded dari sumber lain tidak dipercaya.
//   - HTTPS hanya jika dari cloudflared dengan header proto https, atau dari Tailscale Funnel.
func ResolveClient(r *http.Request, ts TunnelSumber) ClientInfo {
        host, _, err := net.SplitHostPort(r.RemoteAddr)
        if err != nil {
                host = strings.TrimSpace(r.RemoteAddr)
        }
        ip := net.ParseIP(host)

        inCloudflared := ip != nil && inAny(ip, ts.CloudflaredCIDRs)
        inTailscale := ip != nil && inAny(ip, ts.TailscaleCIDRs)

        switch {
        case inCloudflared:
                if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" &&
                        strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
                        if pip := net.ParseIP(cf); pip != nil {
                                return ClientInfo{SourceIP: cf, HTTPS: true}
                        }
                }
                if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
                        if pip := net.ParseIP(cf); pip != nil {
                                return ClientInfo{SourceIP: cf, HTTPS: strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")}
                        }
                }
                return ClientInfo{SourceIP: host, HTTPS: strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")}
        case inTailscale:
                if xff := firstXFF(r.Header.Get("X-Forwarded-For")); xff != "" {
                        if pip := net.ParseIP(xff); pip != nil {
                                return ClientInfo{SourceIP: xff, HTTPS: true}
                        }
                }
                return ClientInfo{SourceIP: host, HTTPS: true}
        }
        // DNAT LAN/WireGuard tiba dengan alamat sumber asli; header forwarded dari
        // sumber lain tidak pernah dipercaya.
        return ClientInfo{SourceIP: host, HTTPS: false}
}

func firstXFF(v string) string {
        for _, p := range strings.Split(v, ",") {
                p = strings.TrimSpace(p)
                if p != "" {
                        return p
                }
        }
        return ""
}

func inAny(ip net.IP, cidrs []string) bool {
        for _, c := range cidrs {
                _, network, err := net.ParseCIDR(c)
                if err != nil {
                        continue
                }
                if network.Contains(ip) {
                        return true
                }
        }
        return false
}

// IPTrustedCIDRs memeriksa alamat sumber terhadap daftar CIDR tepercaya (apply burst).
func IPTrustedCIDRs(sourceIP string, cidrs []string) bool {
        ip := net.ParseIP(sourceIP)
        if ip == nil {
                return false
        }
        return inAny(ip, cidrs)
}

// RawBody membaca body dengan batas maksimum. Lebih besar menghasilkan error
// yang diterjemahkan handler menjadi 413 (§14.5).
func RawBody(r *http.Request, maxBytes int64) ([]byte, error) {
        if r.Body == nil {
                return []byte{}, nil
        }
        buf := make([]byte, 0, 1024)
        chunk := make([]byte, 8192)
        total := int64(0)
        for {
                n, err := r.Body.Read(chunk)
                if n > 0 {
                        total += int64(n)
                        if total > maxBytes {
                                return nil, ErrBodyTooLarge
                        }
                        buf = append(buf, chunk[:n]...)
                }
                if err != nil {
                        if errors.Is(err, io.EOF) {
                                return buf, nil
                        }
                        return nil, err
                }
        }
}

var ErrBodyTooLarge = errors.New("body melebihi batas")

// NormalizeMAC membersihkan dan menormalkan MAC address klien captive.
func NormalizeMAC(v string) string {
        v = strings.TrimSpace(v)
        if v == "" {
                return ""
        }
        v = strings.ToUpper(strings.ReplaceAll(v, "-", ":"))
        if hw, err := net.ParseMAC(v); err == nil && hw != nil {
                return v
        }
        return ""
}
