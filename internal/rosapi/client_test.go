package rosapi

import (
        "net"
        "strings"
        "testing"
        "time"
)

// fakeRouter server TCP yang meniru protokol API RouterOS: menjawab !done pada
// login, !re rows + !done pada print, !trap saat query kosong.
type fakeRouter struct {
        ln      net.Listener
        loginOk bool
        lastCmd []string
        replies [][]string // kalimat balasan kustom (opsional per test)
}

func startFakeRouter(t *testing.T) *fakeRouter {
        t.Helper()
        ln, err := net.Listen("tcp", "127.0.0.1:0")
        if err != nil {
                t.Fatalf("listen: %v", err)
        }
        f := &fakeRouter{ln: ln, loginOk: true}
        go f.serve(t)
        t.Cleanup(func() { ln.Close() })
        return f
}

func (f *fakeRouter) serve(t *testing.T) {
        for {
                conn, err := f.ln.Accept()
                if err != nil {
                        return
                }
                go f.handle(t, conn)
        }
}

func (f *fakeRouter) handle(t *testing.T, conn net.Conn) {
        defer conn.Close()
        rd := bufioReader(conn)
        for {
                words, err := readSentenceFrom(rd)
                if err != nil {
                        return
                }
                f.lastCmd = words
                if len(words) == 0 {
                        continue
                }
                switch {
                case words[0] == "/login":
                        if f.loginOk {
                                writeSentence(conn, "!done")
                        } else {
                                writeSentence(conn, "!trap", "=status=fail", "=message=challenge=deadbeef")
                        }
                case strings.HasSuffix(words[0], "/print"):
                        if len(f.replies) > 0 {
                                for _, sent := range f.replies {
                                        writeSentence(conn, sent...)
                                }
                        } else {
                                writeSentence(conn, "!re", "=.id=*1", "=name=DUMMY-BURST", "=rate-limit=1M/1M")
                                writeSentence(conn, "!done")
                        }
                case strings.HasSuffix(words[0], "/set"):
                        writeSentence(conn, "!done")
                case strings.HasSuffix(words[0], "/remove"):
                        writeSentence(conn, "!done")
                default:
                        writeSentence(conn, "!done")
                }
        }
}

func TestDialLoginPrintSet(t *testing.T) {
        f := startFakeRouter(t)
        addr := f.ln.Addr().(*net.TCPAddr)
        c, err := Dial(Options{Host: "127.0.0.1", Port: addr.Port, Username: "billing-api",
                Password: "ganti-kuat", DialTimeout: time.Second, OpTimeout: 2 * time.Second})
        if err != nil {
                t.Fatalf("dial: %v", err)
        }
        defer c.Close()

        if err := c.Login(); err != nil {
                t.Fatalf("login: %v", err)
        }

        rows, err := c.Command(QueryWords("/ppp/profile", map[string]string{"name": "DUMMY-BURST"})...)
        if err != nil {
                t.Fatalf("print: %v", err)
        }
        if len(rows) != 1 || rows[0]["name"] != "DUMMY-BURST" {
                t.Fatalf("rows salah: %v", rows)
        }

        _, err = c.Command("/ppp/profile/set", "=.id=*1", `=rate-limit=5M/10M 10M/20M 7680k/15M 8/8 8 2560k/5M`)
        if err != nil {
                t.Fatalf("set: %v", err)
        }
}

func TestTrapDiterjemahkan(t *testing.T) {
        f := startFakeRouter(t)
        f.replies = [][]string{{"!trap", "=message=no such item"}}
        addr := f.ln.Addr().(*net.TCPAddr)
        c, err := Dial(Options{Host: "127.0.0.1", Port: addr.Port, Username: "u", Password: "p",
                DialTimeout: time.Second, OpTimeout: 2 * time.Second})
        if err != nil {
                t.Fatalf("dial: %v", err)
        }
        defer c.Close()
        _, err = c.Command(QueryWords("/queue/simple", nil)...)
        var trap *ErrTrap
        if err == nil || !asTrap(err, &trap) || !strings.Contains(err.Error(), "no such item") {
                t.Fatalf("!trap harus jadi error Go dengan pesan router utuh: %v", err)
        }
}

func asTrap(err error, target **ErrTrap) bool {
        if e, ok := err.(*ErrTrap); ok {
                *target = e
                return true
        }
        return false
}
