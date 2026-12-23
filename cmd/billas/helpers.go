// helper main.go: dekripsi kunci env dan worker.NewWorker.
package main

import (
        "encoding/base64"
        "fmt"
)

func supportDecodeKey(b64 string) ([]byte, error) {
        raw, err := base64.StdEncoding.DecodeString(b64)
        if err != nil {
                return nil, fmt.Errorf("ENCRYPTION_KEY base64 invalid: %w", err)
        }
        if len(raw) != 32 {
                return nil, fmt.Errorf("ENCRYPTION_KEY wajib 32 byte setelah decode, dapat %d", len(raw))
        }
        return raw, nil
}
