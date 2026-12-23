// Data tampil poster QRIS (§12.7): hanya menyiapkan data, tidak mengubah QR,
// tidak membawa payload penuh ke template, tidak hardcode NMID atau merchant.
package qris

import (
        "fmt"
        "strconv"
)

// PosterData satu sumber untuk partial poster (dipakai invoice PPPoE, QR tetap
// pelanggan, order hotspot, dan captive portal).
type PosterData struct {
        Brand      string // R.NET WIFI
        LogoPath   string // /assets/rnet.png, kosong = teks saja
        Merchant   string // dari payload per transaksi
        NMIDMasked string // sesuai flag tampil
        ShowNMID   bool
        BaseAmount int64
        ShowBase   bool
        UniqueCode int64
        ShowUnique bool
        Payable    int64
        QRDataURI  string // data:image/png;base64,...
}

// NewPosterData menyiapkan data poster dari payload terkonversi.
// Flag OFF berarti QR polos tampil sebagai fallback (§15.3).
func NewPosterData(brand, logoPath, payload string, base, unique, payable int64, showNMID, showBase, showUnique bool) (*PosterData, error) {
        d := &PosterData{Brand: brand, LogoPath: logoPath, BaseAmount: base, UniqueCode: unique,
                Payable: payable, ShowNMID: showNMID, ShowBase: showBase, ShowUnique: showUnique}
        if merchant, err := DecodeMerchant(payload); err == nil {
                d.Merchant = merchant
        }
        if nmid, err := DecodeNMID(payload); err == nil {
                d.NMIDMasked = MaskNMID(nmid)
        }
        return d, nil
}

// FormatRupiah: 150015 -> Rp150.015 (§15.1).
func FormatRupiah(n int64) string {
        s := strconv.FormatInt(n, 10)
        if n < 0 {
                return "-" + groupIDR(s[1:])
        }
        return groupIDR(s)
}

func groupIDR(s string) string {
        out := ""
        for i, c := range s {
                if i > 0 && (len(s)-i)%3 == 0 {
                        out += "."
                }
                out += string(c)
        }
        return "Rp" + out
}

// Instruksi satu baris poster.
const PosterInstruction = "Scan dan bayar sesuai nominal, jangan diubah."

var _ = fmt.Sprintf // reserved for template helpers
