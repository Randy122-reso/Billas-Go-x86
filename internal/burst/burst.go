// Package burst adalah BurstCalc terpadu Modul 9: fungsi murni hitung rasio burst
// RouterOS, tanpa HTTP dan tanpa database (§12.9 normatif).
//
// Catatan analisis dokumen: contoh string 5M/10M ... 3750k/7500k di §4.9 tidak dapat
// direproduksi oleh rumus normatif §12.9 (threshold = burst * thresholdPercent / 100)
// dan bertentangan dengan contoh asimetris Lampiran B.2 yang konsisten dengan rumus.
// Mengikuti protokol §24 (dokumen diperbaiki lebih dulu, kode mengikuti), implementasi
// memakai rumus normatif §12.9 dengan format kelipatan 1024 -> M, selebihnya k.
package burst

import (
        "errors"
        "fmt"
        "strings"
)

// Input burst per kalkulasi. UI memakai Mbps, API memakai kbps integer.
type Input struct {
        UploadKbps   int64  `json:"uploadKbps"`
        DownloadKbps int64  `json:"downloadKbps"`
        BurstPercent int    `json:"burstPercent"`
        ThresholdPct int    `json:"thresholdPercent"`
        LimitAtPct   int    `json:"limitAtPercent"`
        BurstTimeSec int    `json:"burstTimeSeconds"`
        Priority     int    `json:"priority"`
        ProfileName  string `json:"profileName"`
}

// CalcResult hasil hitung 1 sumber untuk semua snippet (§4.9).
type CalcResult struct {
        RateLimit string
        Warnings  []string
}

// Rentang input normatif §12.9 — dilanggar = ditolak HTTP 422.
const (
        MinKbps           = 64
        MaxKbps           = 10000000
        MinBurstPercent   = 100
        MaxBurstPercent   = 1000
        MinThresholdPct   = 1
        MaxThresholdPct   = 100
        MinLimitAtPct     = 1
        MaxLimitAtPct     = 100
        MinBurstTimeSec   = 1
        MaxBurstTimeSec   = 3600
        MinPriority       = 1
        MaxPriority       = 8
        MaxProfileNameLen = 64
)

// DefaultInput nilai default §12.9.
func DefaultInput() Input {
        return Input{
                UploadKbps:   5120,
                DownloadKbps: 10240,
                BurstPercent: 200,
                ThresholdPct: 75,
                LimitAtPct:   50,
                BurstTimeSec: 8,
                Priority:     8,
                ProfileName:  "PROFILE",
        }
}

// Validate memeriksa rentang dan nama profil.
func (in Input) Validate() error {
        if in.UploadKbps < MinKbps || in.UploadKbps > MaxKbps {
                return fmt.Errorf("uploadKbps di luar rentang %d-%d: %d", MinKbps, MaxKbps, in.UploadKbps)
        }
        if in.DownloadKbps < MinKbps || in.DownloadKbps > MaxKbps {
                return fmt.Errorf("downloadKbps di luar rentang %d-%d: %d", MinKbps, MaxKbps, in.DownloadKbps)
        }
        if in.BurstPercent < MinBurstPercent || in.BurstPercent > MaxBurstPercent {
                return fmt.Errorf("burstPercent di luar rentang %d-%d: %d", MinBurstPercent, MaxBurstPercent, in.BurstPercent)
        }
        if in.ThresholdPct < MinThresholdPct || in.ThresholdPct > MaxThresholdPct {
                return fmt.Errorf("thresholdPercent di luar rentang %d-%d: %d", MinThresholdPct, MaxThresholdPct, in.ThresholdPct)
        }
        if in.LimitAtPct < MinLimitAtPct || in.LimitAtPct > MaxLimitAtPct {
                return fmt.Errorf("limitAtPercent di luar rentang %d-%d: %d", MinLimitAtPct, MaxLimitAtPct, in.LimitAtPct)
        }
        if in.BurstTimeSec < MinBurstTimeSec || in.BurstTimeSec > MaxBurstTimeSec {
                return fmt.Errorf("burstTimeSeconds di luar rentang %d-%d: %d", MinBurstTimeSec, MaxBurstTimeSec, in.BurstTimeSec)
        }
        if in.Priority < MinPriority || in.Priority > MaxPriority {
                return fmt.Errorf("priority di luar rentang %d-%d: %d", MinPriority, MaxPriority, in.Priority)
        }
        if err := validateProfileName(in.ProfileName); err != nil {
                return err
        }
        return nil
}

// validateProfileName: 1-64 karakter, tanpa spasi dan tanpa kutip (§12.9).
func validateProfileName(name string) error {
        if len(name) < 1 || len(name) > MaxProfileNameLen {
                return fmt.Errorf("profileName wajib 1-%d karakter", MaxProfileNameLen)
        }
        if strings.ContainsAny(name, " \t\n\r\"'`") {
                return errors.New("profileName tidak boleh memuat spasi atau kutip")
        }
        return nil
}

// perArah hasil hitung satu arah.
type perArah struct {
        max       int64
        burst     int64
        threshold int64
        limitAt   int64
}

// Calc menghitung rumus normatif per arah, integer, pembulatan ke bawah:
//
//      burst     = max * burstPercent / 100
//      threshold = burst * thresholdPercent / 100
//      limitAt   = max * limitAtPercent / 100
func Calc(in Input) (CalcResult, error) {
        if err := in.Validate(); err != nil {
                return CalcResult{}, err
        }
        up := hitungArah(in.UploadKbps, in.BurstPercent, in.ThresholdPct, in.LimitAtPct)
        down := hitungArah(in.DownloadKbps, in.BurstPercent, in.ThresholdPct, in.LimitAtPct)

        rl := fmt.Sprintf("%s/%s %s/%s %s/%s %d/%d %d %s/%s",
                format(up.max), format(down.max),
                format(up.burst), format(down.burst),
                format(up.threshold), format(down.threshold),
                in.BurstTimeSec, in.BurstTimeSec,
                in.Priority,
                format(up.limitAt), format(down.limitAt),
        )

        var warnings []string
        if in.BurstPercent == 100 {
                warnings = append(warnings, "Rasio burst 100 persen: burst sama dengan max, burst tidak memberi efek.")
        }
        if up.threshold >= up.burst || down.threshold >= down.burst {
                warnings = append(warnings, "Threshold hasil hitung tidak di bawah burst: periksa kembali persentase threshold.")
        }
        if up.limitAt >= up.max || down.limitAt >= down.max {
                warnings = append(warnings, "Limit-at hasil hitung sama dengan max: tidak ada ruang burst yang dijamin.")
        }
        if in.BurstTimeSec > 60 {
                warnings = append(warnings, "Burst-time di atas 60 detik: burst terasa seperti paket yang lebih besar permanen.")
        }
        return CalcResult{RateLimit: rl, Warnings: warnings}, nil
}

func hitungArah(maxKbps int64, burstPct, thrPct, latPct int) perArah {
        burst := maxKbps * int64(burstPct) / 100
        threshold := burst * int64(thrPct) / 100
        limitAt := maxKbps * int64(latPct) / 100
        return perArah{max: maxKbps, burst: burst, threshold: threshold, limitAt: limitAt}
}

// format nilai: kelipatan 1024 kbps ditulis M, selain itu k (§12.9).
func format(kbps int64) string {
        if kbps > 0 && kbps%1024 == 0 {
                return fmt.Sprintf("%dM", kbps/1024)
        }
        return fmt.Sprintf("%dk", kbps)
}
