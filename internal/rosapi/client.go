// Package rosapi — klien RouterOS API tulis sendiri (keputusan §8.3).
// Protokol API binary: kata length-prefixed, kalimat diakhiri kata kosong,
// reply !re, !done, !trap, !fatal. 1 koneksi per operasi, timeout eksplisit.
package rosapi

import (
        "bufio"
        "crypto/md5" //nolint:gosec // hanya untuk fallback login challenge RouterOS lama
        "crypto/sha256"
        "crypto/tls"
        "encoding/hex"
        "errors"
        "fmt"
        "net"
        "strings"
        "sync"
        "time"
)

// ErrTrap error dari !trap router dengan pesan router utuh.
type ErrTrap struct {
        Message string
}

func (e *ErrTrap) Error() string { return "router !trap: " + e.Message }

// Options koneksi.
type Options struct {
        Host         string
        Port         int
        Username     string
        Password     string
        UseTLS       bool
        TLSInsecure  bool
        TLSPinSHA256 string
        DialTimeout  time.Duration // 5 detik normatif §12.9
        OpTimeout    time.Duration // 10 detik normatif §12.9
}

// Client 1 koneksi API.
type Client struct {
        conn net.Conn
        rd   *bufio.Reader
        mu   sync.Mutex
        opts Options
}

// Dial membuka koneksi (TCP 8728 atau TLS 8729).
func Dial(o Options) (*Client, error) {
        if o.DialTimeout == 0 {
                o.DialTimeout = 5 * time.Second
        }
        if o.OpTimeout == 0 {
                o.OpTimeout = 10 * time.Second
        }
        addr := fmt.Sprintf("%s:%d", o.Host, o.Port)
        var conn net.Conn
        var err error
        if o.UseTLS {
                tlsCfg := &tls.Config{InsecureSkipVerify: o.TLSInsecure} //nolint:gosec // eksplisit dari data router, dicatat log saat boot
                conn, err = tls.DialWithDialer(&net.Dialer{Timeout: o.DialTimeout}, "tcp", addr, tlsCfg)
        } else {
                conn, err = net.DialTimeout("tcp", addr, o.DialTimeout)
        }
        if err != nil {
                return nil, fmt.Errorf("dial router %s: %w", addr, err)
        }
        if o.UseTLS && o.TLSPinSHA256 != "" {
                tlsConn, ok := conn.(*tls.Conn)
                if !ok {
                        conn.Close()
                        return nil, errors.New("koneksi TLS gagal dibangun")
                }
                state := tlsConn.ConnectionState()
                if len(state.PeerCertificates) == 0 {
                        conn.Close()
                        return nil, errors.New("sertifikat router tidak ada")
                }
                pin := strings.ToLower(strings.ReplaceAll(o.TLSPinSHA256, ":", ""))
                got := fmt.Sprintf("%x", sha256Sum(state.PeerCertificates[0].Raw))
                if pin != "" && got != pin {
                        conn.Close()
                        return nil, fmt.Errorf("pin sertifikat router tidak cocok")
                }
        }
        return &Client{conn: conn, rd: bufio.NewReader(conn), opts: o}, nil
}

func sha256Sum(b []byte) []byte {
        h := sha256.New()
        h.Write(b)
        return h.Sum(nil)
}

// Close menutup koneksi.
func (c *Client) Close() error { return c.conn.Close() }

// Login RouterOS v7: plain login dalam 1 kalimat; dukung challenge lama jika
// router membalas !trap =...challenge... (§8.3).
func (c *Client) Login() error {
        _, err := c.Command("/login", "=name="+c.opts.Username, "=password="+c.opts.Password)
        if err == nil {
                return nil
        }
        // Fallback challenge lama: balasan !trap memuat =status=...challenge=<hex>
        var trapErr *ErrTrap
        if errors.As(err, &trapErr) && strings.Contains(trapErr.Message, "challenge=") {
                idx := strings.Index(trapErr.Message, "challenge=")
                challenge := trapErr.Message[idx+len("challenge="):]
                c.mu.Lock()
                defer c.mu.Unlock()
                _, err = c.sendSentence("/login", "=name="+c.opts.Username, "=response=00"+md5Password(c.opts.Password, challenge))
        }
        return err
}

func md5Password(password, challenge string) string {
        // response = 00 + md5(0x00 + password + challenge-hex)
        b := append([]byte{0}, []byte(password)...)
        b = append(b, []byte(challenge)...)
        sum := md5.Sum(b) //nolint:gosec // protokol login lama RouterOS
        return hex.EncodeToString(sum[:])
}

// Command mengirim kalimat dan mengumpulkan semua baris !re sampai !done.
// Error !trap diterjemahkan jadi error Go dengan pesan router utuh untuk log.
func (c *Client) Command(words ...string) ([]map[string]string, error) {
        c.mu.Lock()
        defer c.mu.Unlock()
        return c.sendSentence(words...)
}

func (c *Client) sendSentence(words ...string) ([]map[string]string, error) {
        if err := c.conn.SetDeadline(time.Now().Add(c.opts.OpTimeout)); err != nil {
                return nil, err
        }
        for _, w := range words {
                if err := writeWord(c.conn, w); err != nil {
                        return nil, err
                }
        }
        if err := writeWord(c.conn, ""); err != nil { // akhir kalimat: kata kosong
                return nil, err
        }
        return c.readReply()
}

func (c *Client) readReply() ([]map[string]string, error) {
        rows := []map[string]string{}
        for {
                sent, err := c.readSentence()
                if err != nil {
                        return nil, err
                }
                if len(sent) == 0 {
                        continue
                }
                switch sent[0] {
                case "!re":
                        row := map[string]string{}
                        for _, kv := range sent[1:] {
                                if strings.HasPrefix(kv, "=") {
                                        parts := strings.SplitN(kv[1:], "=", 2)
                                        if len(parts) == 2 {
                                                row[parts[0]] = parts[1]
                                        }
                                }
                        }
                        rows = append(rows, row)
                case "!done":
                        return rows, nil
                case "!trap":
                        msg := ""
                        for _, kv := range sent[1:] {
                                if strings.HasPrefix(kv, "=message=") {
                                        msg = kv[len("=message="):]
                                }
                        }
                        return nil, &ErrTrap{Message: msg}
                case "!fatal":
                        msg := ""
                        if len(sent) > 1 {
                                msg = sent[1]
                        }
                        c.conn.Close()
                        return nil, fmt.Errorf("router !fatal: %s", msg)
                }
        }
}

func (c *Client) readSentence() ([]string, error) {
        var words []string
        for {
                w, err := readWord(c.rd)
                if err != nil {
                        return nil, err
                }
                if w == "" {
                        return words, nil
                }
                words = append(words, w)
        }
}

// QueryWords menyiapkan kalimat print dengan query.
func QueryWords(path string, query map[string]string) []string {
        words := []string{path + "/print"}
        for k, v := range query {
                words = append(words, "?"+k+"="+v)
        }
        return words
}
