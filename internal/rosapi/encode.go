// encode.go — panjang kata diprefix, nilai panjang menurut protokol RouterOS:
// <128: 1 byte; <16384: 2 byte (first |= 0x80); <2097152: 3 byte (|= 0xC0);
// <268435456: 4 byte (|= 0xE0). Kata kosong menutup kalimat.
package rosapi

import (
        "bufio"
        "errors"
        "fmt"
        "io"
        "net"
)

// writeWord menulis 1 kata length-prefixed.
func writeWord(w io.Writer, word string) error {
        b := []byte(word)
        n := len(b)
        switch {
        case n < 0x80:
                if _, err := w.Write([]byte{byte(n)}); err != nil {
                        return err
                }
        case n < 0x4000:
                out := []byte{byte((n >> 8) | 0x80), byte(n & 0xFF)}
                if _, err := w.Write(out); err != nil {
                        return err
                }
        case n < 0x200000:
                out := []byte{byte((n >> 16) | 0xC0), byte((n >> 8) & 0xFF), byte(n & 0xFF)}
                if _, err := w.Write(out); err != nil {
                        return err
                }
        case n < 0x10000000:
                out := []byte{byte((n >> 24) | 0xE0), byte((n >> 16) & 0xFF), byte((n >> 8) & 0xFF), byte(n & 0xFF)}
                if _, err := w.Write(out); err != nil {
                        return err
                }
        default:
                return errors.New("kata terlalu panjang untuk protokol API RouterOS")
        }
        if n > 0 {
                _, err := w.Write(b)
                return err
        }
        return nil
}

// readWord membaca 1 kata; kata kosong = akhir kalimat.
func readWord(rd *bufio.Reader) (string, error) {
        b, err := rd.ReadByte()
        if err != nil {
                return "", err
        }
        var n int
        switch {
        case b < 0x80:
                n = int(b)
        case (b & 0xC0) == 0x80:
                n = (int(b&0x3F) << 8) | int(readByte(rd))
        case (b & 0xE0) == 0xC0:
                n = (int(b&0x1F) << 16) | (int(readByte(rd)) << 8) | int(readByte(rd))
        case (b & 0xF0) == 0xE0:
                n = (int(b&0x0F) << 24) | (int(readByte(rd)) << 16) | (int(readByte(rd)) << 8) | int(readByte(rd))
        default:
                return "", fmt.Errorf("panjang kata invalid: 0x%02X", b)
        }
        if n == 0 {
                return "", nil
        }
        buf := make([]byte, n)
        if _, err := io.ReadFull(rd, buf); err != nil {
                return "", err
        }
        return string(buf), nil
}

func readByte(rd *bufio.Reader) byte {
        b, err := rd.ReadByte()
        if err != nil {
                return 0
        }
        return b
}

var _ = net.Conn(nil)
