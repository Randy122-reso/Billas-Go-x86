// Package qris mengelola payload QRIS statis: parse TLV, konversi nominal terkunci
// (qris.WithAmount normatif §12.6), CRC16, DecodeNMID, dan data poster Modul 8.
package qris

import (
        "errors"
        "fmt"
        "sort"
        "strconv"
        "strings"
)

// Tag EMVCo yang dikenal.
const (
        TagPointOfMethod       = "01" // "11" statis, "12" dinamis (nominal terkunci)
        TagMerchantAccountInfo = "51"
        TagMerchantCity        = "52"
        TagCurrency            = "53" // wajib "360" (IDR)
        TagAmount              = "54"
        TagCountry             = "58"
        TagMerchantName        = "59"
        TagCRC                 = "63" // "6304" + CRC16
        TagAdditional          = "62"
)

// Tag yang dihapus saat konversi nominal terkunci (§12.6).
var tagsRemoved = map[string]bool{"63": true, "55": true, "56": true, "57": true}

// TagCount dua digit: 51, 54, dst.
const tagCount = 2

// TLVEntry satu entri tag-length-value.
type TLVEntry struct {
        Tag    string
        Length int
        Value  string
}

// CRC16CCITT menghitung CRC16-CCITT-FALSE (init 0xFFFF, poly 0x1021).
func CRC16CCITT(data []byte) string {
        crc := uint16(0xFFFF)
        for _, b := range data {
                crc ^= uint16(b) << 8
                for i := 0; i < 8; i++ {
                        if crc&0x8000 != 0 {
                                crc = (crc << 1) ^ 0x1021
                        } else {
                                crc <<= 1
                        }
                }
        }
        return fmt.Sprintf("%04X", crc)
}

// ParseTLV menguraikan payload EMVCo menjadi entri berurutan.
func ParseTLV(payload string) ([]TLVEntry, error) {
        out := []TLVEntry{}
        i := 0
        for i < len(payload) {
                if i+4 > len(payload) {
                        return nil, errors.New("payload terpotong di header tag")
                }
                tag := payload[i : i+tagCount]
                lenStr := payload[i+2 : i+4]
                n, err := strconv.Atoi(lenStr)
                if err != nil || n < 0 {
                        return nil, fmt.Errorf("panjang tag %s invalid", tag)
                }
                start := i + 4
                end := start + n
                if end > len(payload) {
                        return nil, fmt.Errorf("nilai tag %s melebihi panjang payload", tag)
                }
                out = append(out, TLVEntry{Tag: tag, Length: n, Value: payload[start:end]})
                i = end
        }
        if len(out) == 0 {
                return nil, errors.New("payload kosong")
        }
        return out, nil
}

func buildTLV(entries []TLVEntry) string {
        var b strings.Builder
        for _, e := range entries {
                b.WriteString(e.Tag)
                b.WriteString(fmt.Sprintf("%02d", len(e.Value)))
                b.WriteString(e.Value)
        }
        return b.String()
}

// ValidatePayload memeriksa CRC asal, Tag 53 = 360, dan NMID tersedia.
// Payload CRC rusak atau NMID kosong diperlakukan seperti payload kosong (§4.8).
func ValidatePayload(payload string) error {
        if strings.TrimSpace(payload) == "" {
                return errors.New("payload QRIS kosong")
        }
        entries, err := ParseTLV(payload)
        if err != nil {
                return err
        }
        // CRC: tag 63 TLV "63"+"04"+CRC 4 hex, sehingga nilai hasil parse = CRC 4 hex.
        var crcFound bool
        var currency string
        for _, e := range entries {
                if e.Tag == TagCRC {
                        crcFound = true
                        if len(e.Value) != 4 {
                                return errors.New("format CRC tag 63 invalid")
                        }
                        // CRC dihitung dari seluruh payload termasuk "6304" (body + "6304").
                        idx := strings.Index(payload, "6304")
                        if idx < 0 {
                                return errors.New("tag 6304 tidak ditemukan")
                        }
                        want := CRC16CCITT([]byte(payload[:idx+4]))
                        if !strings.EqualFold(want, e.Value) {
                                return errors.New("CRC payload tidak valid")
                        }
                }
                if e.Tag == TagCurrency {
                        currency = e.Value
                }
        }
        if !crcFound {
                return errors.New("tag 63 tidak ada")
        }
        if currency != "360" {
                return fmt.Errorf("tag 53 wajib 360 (IDR), dapat %q", currency)
        }
        nmid, err := DecodeNMID(payload)
        if err != nil {
                return err
        }
        if strings.TrimSpace(nmid) == "" {
                return errors.New("NMID tag 51 sub 02 kosong")
        }
        return nil
}

// DecodeNMID membaca NMID dari Tag 51 sub-tag 02.
func DecodeNMID(payload string) (string, error) {
        entries, err := ParseTLV(payload)
        if err != nil {
                return "", err
        }
        for _, e := range entries {
                if e.Tag == TagMerchantAccountInfo {
                        subs, err := ParseTLV(e.Value)
                        if err != nil {
                                return "", err
                        }
                        for _, s := range subs {
                                if s.Tag == "02" {
                                        return s.Value, nil
                                }
                        }
                }
        }
        return "", errors.New("NMID tag 51 sub 02 tidak ditemukan")
}

// DecodeMerchant membaca nama merchant Tag 59.
func DecodeMerchant(payload string) (string, error) {
        entries, err := ParseTLV(payload)
        if err != nil {
                return "", err
        }
        for _, e := range entries {
                if e.Tag == TagMerchantName {
                        return e.Value, nil
                }
        }
        return "", errors.New("merchant tag 59 tidak ditemukan")
}

// WithAmount mengembalikan payload QRIS nominal terkunci.
// Aturan §12.6: parse TLV, hapus tag 63, 55, 56, 57, set 01="12", set 54=amount,
// urut tag numerik, build, tambah "6304"+CRC16(body+"6304").
// Error jika amount <= 0, CRC payload asal rusak, tag 53 bukan "360",
// atau NMID tag 51 sub 02 kosong.
func WithAmount(payload string, amount int64) (string, error) {
        if amount <= 0 {
                return "", errors.New("amount wajib > 0")
        }
        entries, err := ParseTLV(payload)
        if err != nil {
                return "", err
        }
        // Validasi payload asal sebelum dipakai.
        if err := ValidatePayload(payload); err != nil {
                return "", fmt.Errorf("payload asal invalid: %w", err)
        }
        out := make([]TLVEntry, 0, len(entries))
        for _, e := range entries {
                if tagsRemoved[e.Tag] {
                        continue
                }
                switch e.Tag {
                case TagPointOfMethod:
                        e.Value = "12" // dinamis: nominal terkunci
                case TagAmount:
                        e.Value = strconv.FormatInt(amount, 10)
                }
                out = append(out, e)
        }
        // Tag 54 wajib ada: jika payload asal tidak punya, tambahkan.
        hasAmount := false
        for _, e := range out {
                if e.Tag == TagAmount {
                        hasAmount = true
                }
        }
        if !hasAmount {
                out = append(out, TLVEntry{Tag: TagAmount, Value: strconv.FormatInt(amount, 10)})
        }
        // Urutkan tag numerik: Tag 54 selalu di antara 53 dan 58; parser ketat menolak
        // Tag 54 yang ditempel setelah Tag 62 (test regresi Lampiran B).
        sort.Slice(out, func(i, j int) bool {
                a, _ := strconv.Atoi(out[i].Tag)
                b, _ := strconv.Atoi(out[j].Tag)
                return a < b
        })
        body := buildTLV(out)
        crc := CRC16CCITT([]byte(body + "6304"))
        return body + "6304" + crc, nil
}

// InspectInfo hasil qris-inspect untuk CLI (payload penuh tidak pernah dicetak).
type InspectInfo struct {
        Tag01      string
        Tag53      string
        Merchant   string
        NMIDMasked string
        CRCValid   bool
}

// MaskNMID menyembunyikan bagian tengah NMID: ID1026****789 (§A.1).
func MaskNMID(nmid string) string {
        if len(nmid) <= 8 {
                return strings.Repeat("*", len(nmid))
        }
        return nmid[:6] + "****" + nmid[len(nmid)-3:]
}

// Inspect mengurai payload tanpa mencetak payload penuh.
func Inspect(payload string) (*InspectInfo, error) {
        info := &InspectInfo{}
        entries, err := ParseTLV(payload)
        if err != nil {
                return nil, err
        }
        for _, e := range entries {
                switch e.Tag {
                case TagPointOfMethod:
                        info.Tag01 = e.Value
                case TagCurrency:
                        info.Tag53 = e.Value
                case TagMerchantName:
                        info.Merchant = e.Value
                }
        }
        if nmid, err := DecodeNMID(payload); err == nil {
                info.NMIDMasked = MaskNMID(nmid)
        }
        info.CRCValid = ValidatePayload(payload) == nil
        return info, nil
}
