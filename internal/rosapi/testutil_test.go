// helper test: server fake + parser kalimat.
package rosapi

import (
        "bufio"
        "net"
)

func bufioReader(conn net.Conn) *bufio.Reader { return bufio.NewReader(conn) }

func readSentenceFrom(rd *bufio.Reader) ([]string, error) {
        var words []string
        for {
                w, err := readWord(rd)
                if err != nil {
                        return nil, err
                }
                if w == "" {
                        return words, nil
                }
                words = append(words, w)
        }
}

func writeSentence(conn net.Conn, words ...string) {
        for _, w := range words {
                _ = writeWord(conn, w)
        }
        _ = writeWord(conn, "")
}
