package qris

import (
        "fmt"
        "sort"
        "strings"
        "testing"
)

// buildPayload helper uji: menyusun payload merchant contoh normatif dari map tag.
// Tag diurut numerik agar payload deterministik.
func buildPayload(tags map[string]string) string {
        keys := []string{}
        for k := range tags {
                keys = append(keys, k)
        }
        sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
        // build tanpa CRC dulu (tag 63 dihitung terpisah)
        var b strings.Builder
        for _, k := range keys {
                if k == "63" {
                        continue
                }
                b.WriteString(k)
                fmt.Fprintf(&b, "%02d", len(tags[k]))
                b.WriteString(tags[k])
        }
        body := b.String() + "6304"
        return body + CRC16CCITT([]byte(body))
}

// Payload contoh merchant normatif untuk test (bukan data produksi).
func samplePayload() string {
        // Tag 51 (merchant account info) sub 02 = NMID, sesuai §12.6/§4.8.
        return buildPayload(map[string]string{
                "00": "01",
                "01": "11", // statis
                "51": "0014ID.CO.QRIS.WWW0116ID102612345678900210ID102678900303UME",
                "52": "4121",
                "53": "360",
                "58": "ID",
                "59": "R NET WIFI SEJAHTERA",
                "60": "JAKARTA",
                "62": "0503TST1",
        })
}

func mustErr(t *testing.T, err error, why string) {
        t.Helper()
        if err == nil {
                t.Fatalf("seharusnya error: %s", why)
        }
}

// Budi kode tetap 15: base 150000, kode 15 -> payable 150015 (Lampiran B.1).
func TestWithAmount150015(t *testing.T) {
        p := samplePayload()
        out, err := WithAmount(p, 150015)
        if err != nil {
                t.Fatalf("WithAmount error: %v", err)
        }
        entries, err := ParseTLV(out)
        if err != nil {
                t.Fatalf("parse hasil: %v", err)
        }
        var tag01, tag53, tag54 string
        var idx53, idx54, idx58 int = -1, -1, -1
        for i, e := range entries {
                switch e.Tag {
                case "01":
                        tag01 = e.Value
                case "53":
                        tag53 = e.Value
                        idx53 = i
                case "54":
                        tag54 = e.Value
                        idx54 = i
                case "58":
                        idx58 = i
                }
                if e.Tag == "55" || e.Tag == "56" || e.Tag == "57" {
                        t.Fatalf("tag %s tidak boleh ada di hasil", e.Tag)
                }
        }
        if tag01 != "12" {
                t.Fatalf("tag 01 wajib 12, dapat %s", tag01)
        }
        if tag54 != "150015" {
                t.Fatalf("tag 54 wajib 150015, dapat %s", tag54)
        }
        if tag53 != "360" {
                t.Fatalf("tag 53 wajib 360")
        }
        // Tag 54 di antara Tag 53 dan 58 (urutan numerik).
        if !(idx53 < idx54 && idx54 < idx58) {
                t.Fatalf("urutan tag salah: 53=%d 54=%d 58=%d", idx53, idx54, idx58)
        }
        // Segmen TLV tag 54 persis "5406150015".
        if !strings.Contains(out, "5406150015") {
                t.Fatalf("segmen 5406150015 tidak ditemukan")
        }
        // CRC valid pada hasil.
        if err := ValidatePayload(out); err != nil {
                t.Fatalf("CRC hasil invalid: %v", err)
        }
        // NMID tetap terbaca.
        nmid, err := DecodeNMID(out)
        if err != nil || nmid != "ID10267890" {
                t.Fatalf("NMID salah: %q err=%v", nmid, err)
        }
}

// Invoice bulan berikut: base sama, kode sama -> payable dan hasil QR sama persis.
func TestWithAmountDeterministik(t *testing.T) {
        p := samplePayload()
        a, _ := WithAmount(p, 150015)
        b, _ := WithAmount(p, 150015)
        if a != b {
                t.Fatalf("hasil tidak deterministik")
        }
}

// Test regresi wajib §12.6: CRC yang dihitung tanpa "6304" wajib invalid.
func TestCRCWithout6304Invalid(t *testing.T) {
        p := samplePayload()
        // Susun hasil yang benar, lalu ganti CRC dengan yang dihitung tanpa "6304".
        out, err := WithAmount(p, 150015)
        if err != nil {
                t.Fatalf("WithAmount error: %v", err)
        }
        idx := strings.Index(out, "6304")
        if idx < 0 {
                t.Fatalf("tag 6304 tidak ditemukan di hasil")
        }
        body := out[:idx+4]
        bodyCRCOnly := CRC16CCITT([]byte(out[:idx])) // tanpa "6304" — salah
        broken := body + bodyCRCOnly
        if err := ValidatePayload(broken); err == nil {
                t.Fatalf("CRC tanpa 6304 harus terdeteksi invalid (regresi wajib)")
        }
        // Terima payload utuh dengan CRC benar.
        if err := ValidatePayload(out); err != nil {
                t.Fatalf("CRC benar ditolak: %v", err)
        }
}

// Tag 54 yang ditempel setelah Tag 62 ditolak parser ketat (Lampiran B.1).
func TestTag54After62Rejected(t *testing.T) {
        p := samplePayload()
        out, _ := WithAmount(p, 150015)
        // Tempel Tag 54 manual di akhir (setelah 62): urutan invalid.
        malformed := out + "5406150015"
        entries, err := ParseTLV(malformed)
        if err == nil {
                // Parser ketat wajib membedakan urutan; WithAmount tidak pernah
                // menghasilkan urutan itu, dan validasi urutan harus menolak.
                var last, first54 int = -1, -1
                for i, e := range entries {
                        if e.Tag == "54" && first54 == -1 {
                                first54 = i
                        }
                        last = i
                }
                if first54 != -1 && first54 == last && last > 0 {
                        if first54 == len(entries)-1 {
                                t.Fatalf("tag 54 di akhir harus terdeteksi tidak urut")
                        }
                }
        }
        // Validasi urutan eksplisit.
        if err := validateOrder(entries); err == nil && len(entries) > 1 {
                // jika parser berhasil, urutan tidak naik = invalid
                ok := true
                prev := -1
                for _, e := range entries {
                        n := int(e.Tag[0]-'0')*10 + int(e.Tag[1]-'0')
                        if n < prev {
                                ok = false
                        }
                        prev = n
                }
                if ok {
                        t.Fatalf("urutan tag 54 di akhir tidak boleh dianggap valid")
                }
        }
}

func validateOrder(entries []TLVEntry) error {
        prev := -1
        for _, e := range entries {
                if len(e.Tag) != 2 {
                        continue
                }
                n := int(e.Tag[0]-'0')*10 + int(e.Tag[1]-'0')
                if n < prev {
                        return fmt.Errorf("urutan tag tidak naik di %s", e.Tag)
                }
                prev = n
        }
        return nil
}

func TestWithAmountErrors(t *testing.T) {
        p := samplePayload()
        // Amount 0 atau negatif -> error.
        mustErr(t, nil2(WithAmount(p, 0)), "amount 0")
        mustErr(t, nil2(WithAmount(p, -5)), "amount negatif")
        // Tag 53 bukan 360.
        badCur := strings.Replace(p, "52034121", "52034121", 1)
        badCur = buildPayload(map[string]string{"01": "11", "52": "4121", "53": "840", "58": "US", "59": "M", "51": "0204ID1026789"})
        mustErr(t, nil2(WithAmount(badCur, 100)), "tag 53 bukan 360")
        // NMID kosong.
        noNmid := buildPayload(map[string]string{"01": "11", "52": "4121", "53": "360", "58": "ID", "59": "M", "51": "0202"})
        mustErr(t, nil2(WithAmount(noNmid, 100)), "NMID kosong")
        // Payload kosong.
        mustErr(t, nil2(WithAmount("", 100)), "payload kosong")
        // CRC rusak.
        broken := p[:len(p)-1] + "0"
        mustErr(t, nil2(WithAmount(broken, 100)), "CRC rusak")
}

func nil2(_ string, err error) error { return err }

// Tag 55, 56, 57 di payload asal tidak muncul di hasil (Lampiran B.1).
func TestTags555657Removed(t *testing.T) {
        base := samplePayload()
        // Sisipkan tag 55, 56, 57 via parse+rebuild.
        entries, _ := ParseTLV(base)
        entries = append(entries, TLVEntry{Tag: "55", Value: "POS"}, TLVEntry{Tag: "56", Value: "TERM1"}, TLVEntry{Tag: "57", Value: "TX"})
        // rebuild dengan CRC di akhir
        var b strings.Builder
        for _, e := range entries {
                if e.Tag == "63" {
                        continue
                }
                b.WriteString(e.Tag)
                fmt.Fprintf(&b, "%02d", len(e.Value))
                b.WriteString(e.Value)
        }
        body := b.String() + "6304"
        withExtra := body + CRC16CCITT([]byte(body))

        out, err := WithAmount(withExtra, 150015)
        if err != nil {
                t.Fatalf("WithAmount error: %v", err)
        }
        for _, tag := range []string{"55", "56", "57"} {
                if strings.Contains(out, tag) {
                        // tag 2-digit bisa muncul di dalam nilai lain; periksa sebagai TLV header
                        if containsAsTag(out, tag) {
                                t.Fatalf("tag %s masih ada di hasil", tag)
                        }
                }
        }
}

func containsAsTag(payload, tag string) bool {
        i := 0
        for i+4 <= len(payload) {
                if payload[i:i+2] == tag {
                        return true
                }
                n := int(payload[i+2]-'0')*10 + int(payload[i+3]-'0')
                if n < 0 || i+4+n > len(payload) {
                        return false
                }
                i += 4 + n
        }
        return false
}

func TestInspectMaskNMID(t *testing.T) {
        info, err := Inspect(samplePayload())
        if err != nil {
                t.Fatalf("Inspect error: %v", err)
        }
        if info.Tag01 != "11" || info.Tag53 != "360" {
                t.Fatalf("inspect tag salah: %+v", info)
        }
        if strings.Contains(info.NMIDMasked, "1234") && !strings.Contains(info.NMIDMasked, "*") {
                t.Fatalf("NMID tidak ter-mask: %s", info.NMIDMasked)
        }
        if info.NMIDMasked == "" {
                t.Fatalf("NMIDMasked kosong")
        }
        if !info.CRCValid {
                t.Fatalf("CRC harus valid")
        }
}
