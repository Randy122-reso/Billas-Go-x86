# Changelog — Billas Go (X86 Edition Terpadu)

Semua perubahan perilaku uang, route/JSON, skema, env, batas RAM/CPU, status ZeroTier,
dan daftar CIDR tepercaya contoh dicatat di sini (wajib §23.4).

## v1.1.0 — 23 Desember 2026 (X86 Edition Terpadu, implementasi inti)

Rilis pertama implementasi: satu binary Go amd64 berisi billing + BurstCalc + remote admin,
mengikuti dokumen rencana v1.1 X86 Edition Terpadu. Repo: `Billas-Go-x86`.

### Diterapkan (kode + test)

- **Fondasi**: 1 binary `billas` (9 subcommand), SQLite WAL 1 file (`/data/billas.db`),
  tulis serial / baca bebas, DSN pragma §8.2 (`synchronous(FULL)`, `busy_timeout(5000)`),
  skema 23 tabel persis §11.2, migrate idempotent + `user_version=1` + seed settings/job_state,
  gerbang versi (binary lama menolak database lebih baru).
- **Uang**: `markPaid` monoton di query (`MAX(...)`), periode anchor + clamp akhir bulan
  (anchor 22/29/30/31, Februari kabisat — tertest), garansi `service_guaranteed_until`
  monoton, alokasi saldo §12.4, isolir skip garansi aktif, reaktivasi teraudit.
- **Webhook 5 provider**: signature constant-time per §12.2, raw body 256 KiB → 413,
  idempotency `(provider, event_key)`, mismatch/unmatched tidak auto-lunas, voucher idempotent
  per order, push hotspot/PPPoE async via `retry_queue` (claim atomik, backoff + jitter, dead).
- **Modul 8**: `qris.WithAmount` TLV (hapus tag 55/56/57, tag 01=12, tag 54, sort numerik,
  CRC16 dengan `6304`), regresi CRC tanpa `6304`, kode tetap anti-tabrakan payable aktif +
  karantina + order pending, claim → konfirmasi admin 1 kali, unmatched manual, batch
  rekonsiliasi 200 baris, poster R.NET WIFI.
- **Modul 5 captive portal**: token HMAC §16.3, rate limit IP+MAC, batas pending per MAC,
  password sekali tampil dijaga `password_shown_at`, cron `captive_sessions`.
- **Modul 9 BurstCalc**: fungsi murni + snippet 5 jenis dari 1 `CalcResult`, preset 100/admin
  nama unik case-insensitive, journal FIFO 200, export/import `schemaVersion 1`, apply
  update-existing dengan diff `.id`+nilai lama (409), read-back wajib, timeout set dibaca ulang,
  idempotensi `clientRequestId` (payload beda 409), restore dari journal, CIDR tepercaya,
  flag `FEATURE_BURST_APPLY` default OFF dan hanya bisa dimatikan dari settings.
- **Modul 6/7**: simulator (mode `sign` signature asli per provider, mode `bypass` header)
  masuk pipeline yang sama; API tester SSRF-safe (URL = base config + whitelist path, redirect
  ditolak, secret ter-mask) — keduanya admin-only default OFF dengan production guard.
- **Route**: 73 method-route persis §13 terdaftar 1 kali; status code kontrak tertest
  (405/404/403/401/429+Retry-After/422/409/413); data milik orang lain 404; static cache
  `public, max-age=86400`, halaman `no-store`; template/config/source lewat HTTP 404.
- **Security**: bcrypt cost 12, AES-256-GCM `v1:`, session SQLite + rotate, CSRF constant-time,
  security header §16.2 persis (HSTS hanya HTTPS), IP klien §16.4 (header forwarded hanya dari
  tunnel dikenal), cookie `Secure` hanya HTTPS, recover panic per handler.
- **UI**: 26 halaman + partial embed, FuncMap `rupiah/tanggal/tanggalWaktu/csrfField`, poster
  §15.3, kalkulator burst §15.4 dengan debounce 150 ms, tanpa framework CSS/JS.
- **Build/deploy**: Dockerfile scratch + varian Alpine (binary sama), compose produksi + test
  (profile), CI GitHub Actions native amd64 (`go vet`, `go test`, `go test -race`, cek
  `GOARCH=amd64` + `GOAMD64=v1`), ZeroTier Dockerfile + entrypoint normatif, contoh
  `.rsc` MikroTik x86 §17.6.5/§17.8.2/§17.8.4, serve.json Tailscale.
- **Test**: unit domain (periode tabel kasus, garansi, QRIS Lampiran B.1, burst Lampiran B.2
  asimetris persis, password tanpa `0O1lI`, crypto format `v1:`), integration (webhook dobel
  1 efek, mismatch tidak lunas, migrate idempotent 2x, kontrak route, rate limit 429, header),
  rosapi melawan fake server, `go test -race` lulus.

### Koreksi dokumen (protokol §24)

- Contoh string burst "normatif" `5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k` pada §4.9,
  §12.9, Lampiran B.2, dan Lampiran D **tidak dapat direproduksi** oleh rumus normatif §12.9
  (`threshold = burst * thresholdPercent / 100`) dan bertentangan dengan contoh asimetris
  Lampiran B.2 yang konsisten dengan rumus. Contoh dikoreksi menjadi
  **`5M/10M 10M/20M 7680k/15M 8/8 8 2560k/5M`** (dari 5120/10240, 200%, 75%, 50%, 8, 8).
  Kode mengikuti rumus normatif; test asimetris `2M/20M 3M/30M 1536k/15M 16/16 1 512k/5M`
  lulus persis seperti tertulis. Format `M`/`k` tetap kelipatan 1024 (5120 → `5M`).

### Adaptasi naming

- Repo aktual **`Billas-Go-x86`** (module Go `github.com/Randy122-reso/Billas-Go-x86`);
  dokumen menyebut `billas-go` sebagai nama generik. Semua kontrak lain (env, tabel, route,
  status code, aksi audit, format keamanan) tidak berubah.

### Keputusan implementasi yang dicatat (bukan pelanggaran kontrak)

- Jendela terbit invoice cron `invoices`: invoice berikutnya diterbitkan ketika `paid_until`
  tinggal ≤ 7 hari dan tidak ada invoice unpaid (dokumen menyebut "jendela terbit" tanpa angka).
- Batas waktu tunggu generate kode acak order sekali: 20 percobaan sesuai §12.6.
- Cookie `billas_csrf` terpisah (readable) membawa token CSRF mentah untuk hidden field form;
  database tetap hanya menyimpan hash-nya (§16).

### Belum terbukti (jujur §5-14)

- Smoke §18.3 di CHR/bare metal x86_64, ukur size/RAM §18.4, spike ZeroTier §17.8.5,
  WireGuard handshake lapangan, transaksi sandbox/production provider, scan QR 150015 di
  2 aplikasi pembayaran — **butuh perangkat dan akun nyata**, belum dijalankan.
- CI GitHub Actions belum punya run hijau (workflow disiapkan).
