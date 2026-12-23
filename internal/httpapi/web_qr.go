// web_qr.go — PNG QR data URI (terpisah agar tidak mengimpor qrcode di semua handler).
package httpapi

import (
	"bytes"
	"encoding/base64"

	qrcode "github.com/skip2/go-qrcode"
)

func webQRDataURI(payload string) (string, error) {
	png, err := qrcode.Encode(payload, qrcode.Medium, 512)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	buf.WriteString("data:image/png;base64,")
	buf.WriteString(base64.StdEncoding.EncodeToString(png))
	return buf.String(), nil
}
