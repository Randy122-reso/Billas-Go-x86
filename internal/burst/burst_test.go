package burst

import (
        "strings"
        "testing"
)

// Contoh normatif §12.9/Lampiran B.2: upload 5120, download 10240, burst 200,
// threshold 75, limit-at 50, burst-time 8, priority 8.
// Rumus normatif: burst=max*200/100=10240/20480 -> 10M/20M;
// threshold=burst*75/100=7680/15360 -> 7680k/15M; limit-at=max*50/100=2560/5120 -> 2560k/5M.
// (String 3750k/7500k di contoh dokumen tidak konsisten dengan rumusnya sendiri;
// Lihat catatan di burst.go dan Changelog v1.1.0.)
func TestCalcContohNormatif(t *testing.T) {
        in := Input{UploadKbps: 5120, DownloadKbps: 10240, BurstPercent: 200,
                ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8, ProfileName: "PPPoE-20M"}
        res, err := Calc(in)
        if err != nil {
                t.Fatalf("Calc error: %v", err)
        }
        want := "5M/10M 10M/20M 7680k/15M 8/8 8 2560k/5M"
        if res.RateLimit != want {
                t.Fatalf("rate-limit:\n  dapat: %s\n  ingin: %s", res.RateLimit, want)
        }
        if len(res.Warnings) != 0 {
                t.Fatalf("tidak boleh ada peringatan untuk input normatif: %v", res.Warnings)
        }
}

// Lampiran B.2 asimetris: Up 2048, down 20480, burst 150, threshold 50, limit-at 25, time 16, priority 1.
func TestCalcAsimetris(t *testing.T) {
        in := Input{UploadKbps: 2048, DownloadKbps: 20480, BurstPercent: 150,
                ThresholdPct: 50, LimitAtPct: 25, BurstTimeSec: 16, Priority: 1, ProfileName: "P"}
        res, err := Calc(in)
        if err != nil {
                t.Fatalf("Calc error: %v", err)
        }
        want := "2M/20M 3M/30M 1536k/15M 16/16 1 512k/5M"
        if res.RateLimit != want {
                t.Fatalf("rate-limit:\n  dapat: %s\n  ingin: %s", res.RateLimit, want)
        }
}

func TestCalcBatasBawah(t *testing.T) {
        in := Input{UploadKbps: 64, DownloadKbps: 64, BurstPercent: 100,
                ThresholdPct: 1, LimitAtPct: 1, BurstTimeSec: 1, Priority: 1, ProfileName: "MIN"}
        res, err := Calc(in)
        if err != nil {
                t.Fatalf("Calc error: %v", err)
        }
        if !strings.HasPrefix(res.RateLimit, "64k/64k") {
                t.Fatalf("batas bawah salah: %s", res.RateLimit)
        }
        // Burst 100 persen: peringatan wajib tampil, bukan penolakan (§12.9).
        found := false
        for _, w := range res.Warnings {
                if strings.Contains(w, "100 persen") {
                        found = true
                }
        }
        if !found {
                t.Fatalf("peringatan burst 100 persen wajib ada: %v", res.Warnings)
        }
}

func TestCalcDiLuarRentang(t *testing.T) {
        cases := []Input{
                {UploadKbps: 63, DownloadKbps: 10240, BurstPercent: 200, ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8, ProfileName: "P"},
                {UploadKbps: 5120, DownloadKbps: 0, BurstPercent: 200, ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8, ProfileName: "P"},
                {UploadKbps: 5120, DownloadKbps: 10240, BurstPercent: 99, ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8, ProfileName: "P"},
                {UploadKbps: 5120, DownloadKbps: 10240, BurstPercent: 200, ThresholdPct: 101, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8, ProfileName: "P"},
                {UploadKbps: 5120, DownloadKbps: 10240, BurstPercent: 200, ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 0, Priority: 8, ProfileName: "P"},
                {UploadKbps: 5120, DownloadKbps: 10240, BurstPercent: 200, ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 9, ProfileName: "P"},
                {UploadKbps: 5120, DownloadKbps: 10240, BurstPercent: 200, ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8, ProfileName: "ada spasi"},
                {UploadKbps: 5120, DownloadKbps: 10240, BurstPercent: 200, ThresholdPct: 75, LimitAtPct: 50, BurstTimeSec: 8, Priority: 8, ProfileName: `kutip"`},
        }
        for i, in := range cases {
                if _, err := Calc(in); err == nil {
                        t.Fatalf("case %d seharusnya ditolak (HTTP 422)", i)
                }
        }
}

func TestFormatNilai(t *testing.T) {
        cases := map[int64]string{
                5120:  "5M", // kelipatan 1024 -> M (§12.9)
                10240: "10M",
                15360: "15M",
                3750:  "3750k", // selain itu -> k
                2560:  "2560k",
                1024:  "1M",
                64:    "64k", // di bawah 1024 ditulis k juga
        }
        for in, want := range cases {
                if got := format(in); got != want {
                        t.Fatalf("format(%d) = %s, ingin %s", in, got, want)
                }
        }
}

func TestSnippetEnamJenisSatuSumber(t *testing.T) {
        in := Input{UploadKbps: 2048, DownloadKbps: 20480, BurstPercent: 150,
                ThresholdPct: 50, LimitAtPct: 25, BurstTimeSec: 16, Priority: 1, ProfileName: "DUMMY-BURST"}
        rl, snippets, _, err := CalcFull(in)
        if err != nil {
                t.Fatalf("CalcFull error: %v", err)
        }
        if len(snippets) != 5 {
                t.Fatalf("harus 5 snippet, dapat %d", len(snippets))
        }
        for k, s := range snippets {
                // Semua snippet berasal dari 1 rate-limit yang sama.
                if !strings.Contains(s, rl) && k != KindQueue && k != KindStaticIP {
                        t.Fatalf("snippet %s tidak memuat rate-limit yang sama", k)
                }
                if strings.ContainsAny(s, "$") {
                        t.Fatalf("snippet %s memuat karakter mencurigakan", k)
                }
        }
        if strings.Contains(snippets[KindPPP], "password") || strings.Contains(snippets[KindHotspot], "password") {
                t.Fatalf("snippet tidak boleh memuat password")
        }
        // Struktur queue: burst-time berakhiran s per arah, priority per arah.
        if !strings.Contains(snippets[KindQueue], "burst-time=16s/16s") {
                t.Fatalf("burst-time queue salah: %s", snippets[KindQueue])
        }
        if !strings.Contains(snippets[KindQueue], "priority=1/1") {
                t.Fatalf("priority queue salah: %s", snippets[KindQueue])
        }
}
