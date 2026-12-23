# Billas Go — X86 Edition Terpadu

> **Satu billing, semua akses. Hitung burst sekali, pakai di semua profil.**
> Hotspot voucher tempo kalender, billing PPPoE dengan `paid_until` dan garansi layanan,
> QRIS nominal terkunci kode tetap dengan rekonsiliasi manual BRImerchant, captive portal
> WiFi publik RTRWNET, BurstCalc terpadu, dan remote admin privat — **satu binary Go amd64,
> satu database SQLite, satu sesi admin.**

[![CI](https://github.com/Randy122-reso/Billas-Go-x86/actions/workflows/build-push.yml/badge.svg)](https://github.com/Randy122-reso/Billas-Go-x86/actions/workflows/build-push.yml)

| | |
|---|---|
| Versi | v1.1.0 (X86 Edition Terpadu) |
| Arsitektur | `linux/amd64` saja, `GOAMD64=v1`, `CGO_ENABLED=0` — arm64/MIPS/x86-32 bukan target |
| Stack | Go 1.23 stdlib, SQLite `modernc.org/sqlite` (pure Go), `html/template` + `embed.FS` |
| Dependensi | hanya 3: sqlite pure Go, `golang.org/x/crypto`, `skip2/go-qrcode` |
| Rencana | [Billas-Go-V1-1-X86-Edition-...-Rem.md](Billas-Go-V1-1-X86-Edition-Terpadu-Rencana-Pengembangan-Aplikasi-Terpadu-1-App-Billing-BurstCalc-Rem.md) — status implementasi per bab ditandai di dokumen |
| Status uji | `go build`, `go vet`, `go test`, `go test -race` lulus di sandbox linux/amd64 (**73 fungsi test** — tertest penuh Modul 6-7 fase 13, alur §14 termasuk claim/konfirmasi/tolak + isolir/reaktivasi + kode tetap anti-tabrakan, bagian 15 UI: 25 halaman ter-render utuh lewat handler nyata, menu admin flag-gated, CSRF escape; audit pasca-push menutup 2 bug: `customerTx` tanpa `SELECT`, tolak `unmatched` no-op — lihat Changelog). Size binary amd64: 12,8 MB. Smoke CHR/bare metal dan spike ZeroTier **belum diuji** (butuh perangkat) |

## Modul

1. **Hotspot voucher tempo kalender** — order sekali bayar, `expires_at` kalender, cron revoke.
2. **Akun pembayaran persisten PPPoE** — saldo prepaid, alokasi invoice tertua dulu (§12.4).
3. **Validitas eksplisit `paid_until`** — tanggal inklusif, monoton, anchor + clamp akhir bulan.
4. **QRIS unik provider + garansi layanan** — `service_guaranteed_until` tidak pernah mundur.
5. **WiFi publik RTRWNET** — captive portal, bayar QRIS, password sekali tampil, push hotspot user.
6. **Webhook Simulator** (admin-only, default OFF) — dispatch masuk pipeline webhook yang sama (sign lulus verifikasi, bypass ditolak), riwayat `simulator_runs` ter-mask, production guard boot gagal tanpa env ALLOW.
7. **Gateway API Tester** (admin-only, default OFF, SSRF-safe) — base config + whitelist path, URL absolut dan redirect ditolak, `qris_static` ditolak, secret ter-mask sebelum disimpan termasuk jalur error, production guard boot gagal tanpa env ALLOW.
8. **QRIS nominal terkunci kode tetap** — base + kode = payable, anti-tabrakan, karantina 90 hari, claim → konfirmasi admin dari BRImerchant.
9. **BurstCalc terpadu** — rumus normatif §12.9, 5 snippet, preset + journal di database, apply update-existing dengan diff + read-back, flag OFF default, CIDR tepercaya.
10. **Remote admin terpadu** — LAN + WireGuard native (produksi privat), ZeroTier container (remote test, belum terbukti), Cloudflare Tunnel (publik), Tailscale Funnel (testing webhook).

## Quickstart (Docker amd64)

```bash
# 1. Siapkan env
cp .env.example .env
# isi ENCRYPTION_KEY (openssl rand -base64 32), SESSION_SECRET (min 32 karakter),
# CRON_TOKEN, kredensial gateway sandbox, APP_URL.

# 2. Build & migrate & admin pertama
docker compose build billas
docker compose run --rm billas migrate
docker compose run --rm -e BILLAS_ADMIN_PASSWORD='ganti-dengan-password-kuat' billas admin-create --username admin

# 3. Nyalakan
docker compose up -d
curl -s http://localhost:8080/health   # {"status":"ok","version":"v1.1.0","arch":"linux/amd64"}
curl -s http://localhost:8080/ready    # database ok, gateway status, qris_static status
```

## Build dari sumber

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
  go build -trimpath -ldflags="-s -w" -o billas ./cmd/billas
go test ./... && go test -race ./internal/...
./billas version    # billas v1.1.0 (...) linux/amd64
```

UPX dilarang. Tag tanpa `-amd64` tidak dibuat.

## Subcommand binary

| Subcommand | Fungsi |
|---|---|
| `serve` | HTTP server + worker retry queue + cron ticker opsional |
| `migrate` | migrasi skema idempotent (23 tabel, `user_version=1`) |
| `healthcheck` | cek `/health` lokal, exit non-nol jika gagal (image scratch tidak punya shell) |
| `version` | versi + commit + `linux/amd64` |
| `admin-create` | admin pertama; password dari env `BILLAS_ADMIN_PASSWORD` (min 12 karakter, tidak pernah lewat argumen) |
| `qris-inspect` | inspeksi payload QRIS: tag 01/53, merchant, NMID ter-mask, CRC — payload penuh tidak pernah dicetak |
| `qris-assign-fixed-codes [--dry-run]` | assign kode tetap per pelanggan; `--dry-run` menampilkan rencana tanpa menulis |
| `backup` | checkpoint WAL + `VACUUM INTO` ke folder `backups/` |
| `cron-run` | jalankan semua task cron due sekali |

## Deploy di MikroTik RouterOS 7 x86_64

Jalur deploy **hanya container manual dari tar amd64** (§17.6). Contoh perintah lengkap di
[`deploy/mikrotik/deploy-x86.rsc`](deploy/mikrotik/deploy-x86.rsc). Ringkas:

1. Gerbang: `/system/resource/print` wajib terbaca `architecture-name: x86_64`; paket `container`
   versi sama dengan RouterOS; disk container ≥ 8 GiB bebas; device-mode aktif (cold reboot);
   NTP sinkron.
2. Artifact: `billas-v1.1.0-linux-amd64.tar` + `SHA256SUMS` dari CI; verifikasi checksum dan
   `billas version` sebelum upload. Tar checksum-nya tidak cocok tidak di-upload.
3. Jaringan: bridge `bridge-billas` 172.29.18.0/24, veth per container, user API
   `billing-api` policy `api,read,write,test` dibatasi `address=172.29.18.2/32`.
4. Container: `memory-high=128MiB memory-max=192MiB swap-max=0`; mount `disk2/billas-data` ke `/data`.
5. Urutan nyala: migrate → admin-create → app → `/health` → `/ready` → cloudflared →
   RouterOS Scheduler cron per 1 menit (`POST /internal/cron/run`, header `X-Cron-Token`).
6. `FEATURE_BURST_APPLY` dinyalakan paling akhir sesudah apply dummy lab lulus (§21.3) —
   lewat env + restart, bukan toggle UI.

## Backup dan restore

- `billas backup` — checkpoint WAL lalu `VACUUM INTO`; copy file mentah saat WAL aktif dilarang.
- Cron `backup` menghapus backup > 30 hari, menyisakan minimal 7 file terakhir.
- Restore: matikan container app → salin backup ke `/data/billas.db` → hapus `-wal`/`-shm` lama →
  `billas migrate` → nyalakan → cek `/ready`. Drill restore wajib sebelum produksi (§18.3).
- Backup tidak berisi env dan secret — memang disengaja. Identity ZeroTier dicadangkan terpisah.

## SOP Rekonsiliasi BRImerchant (Modul 8)

1. Pastikan `/ready` sehat untuk `qris_static` dan `billas qris-inspect` menampilkan NMID ter-mask.
2. Admin assign kode tetap per pelanggan (atau `qris-assign-fixed-codes --dry-run` lebih dulu).
3. Invoice terbit dengan payable = base + kode tetap; pelanggan scan QR nominal terkunci.
4. Pelanggan klik **Saya sudah bayar** → claim masuk antrean; tempo belum berubah.
5. Admin cek riwayat BRImerchant, cari nominal **persis**, lalu konfirmasi atau tolak di
   `/admin/qris-reconciliation`. Konfirmasi nominal salah wajib ditolak. Konfirmasi kedua pada
   claim yang sama tidak memajukan tempo 2 kali.
6. Pembayaran tanpa claim dicatat **unmatched**, nominal ambigu tetap unmatched — tidak pernah
   auto-lunas. Double-pay terkonfirmasi menjadi invoice prepaid lunas.
7. Notification listener tetap OFF sampai semua syarat §21.2 terpenuhi.

## Remote admin

| Jalur | Alamat | Status |
|---|---|---|
| Cloudflare Tunnel | `https://billing.example.id` | Produksi (pelanggan + webhook) |
| Tailscale Funnel | `https://<node>.<tailnet>.ts.net` | Testing webhook sandbox saja |
| LAN admin | `http://192.168.88.1:8081` | Produksi privat |
| WireGuard native | `http://10.99.0.1:8081` | Produksi privat utama |
| ZeroTier container | `http://<ip-member>:8080` | **Remote test** — belum terbukti sampai spike §17.8.5 lulus |

Aturan penting: cookie `Secure` hanya pada request HTTPS supaya login dari jalur privat HTTP
tetap bekerja (§16.4); apply burst hanya dari `BURST_APPLY_TRUSTED_CIDRS`; port app tidak
pernah dibuka ke WAN; Winbox dan UI Billas dicatat sebagai 2 bukti terpisah.

## Struktur repo

```
cmd/billas/           subcommand binary
internal/config/      env + validate §10, settings resolver
internal/store/       schema 23 tabel, migrate idempotent, repos (tulis serial, baca WAL)
internal/burst/       rumus BurstCalc murni + snippet + test normatif
internal/qris/        TLV QRIS, WithAmount, CRC16, poster
internal/domain/      invoice/paid_until, webhook pipeline, captive, kode tetap, burst apply,
                      cron, retry worker, analytics CSV, rekonsiliasi, simulator, api tester
internal/gateway/     5 provider (Tripay/Midtrans/Xendit/Duitku/QRIS statis) + factory
internal/rosapi/      klien RouterOS API tulis sendiri (length-prefixed, !re/!done/!trap)
internal/httpapi/     wiring 73 route, middleware, handler semua modul
internal/web/         template + statik embed (tanpa framework CSS/JS)
docker/               Dockerfile scratch + Alpine, ZeroTier rakitan + entrypoint normatif
deploy/               contoh .rsc MikroTik x86, serve.json Tailscale
```

Aturan arsitektur: `internal/domain` tidak mengimpor `internal/httpapi`; `internal/burst`
hanya stdlib; handler tipis, logika di domain; pelanggaran arah impor adalah bug.

## Keamanan

- bcrypt cost 12; password admin min 12 karakter; password portal min 8.
- Password router & voucher: AES-256-GCM format `v1:` + base64(nonce‖ciphertext‖tag), AAD `billas-secret-v1`.
- Session di SQLite (cookie hanya token acak), rotate token + CSRF setelah login, logout dicabut dari server.
- Webhook: raw body dulu (maks 256 KiB → 413), signature constant-time (HMAC/SHA512/MD5 per provider), idempotency `(provider, event_key)`, nominal salah tidak pernah auto-lunas.
- Rate limit jendela tetap di tabel `rate_limits`; 429 + `Retry-After`.
- Security header persis §16.2; HSTS hanya HTTPS; static cache 86400, halaman no-store.
- Secret tidak pernah keluar backend: tidak ke log, tidak ke UI, tidak ke `/ready`.
- Fitur berbahaya default OFF: Modul 6, Modul 7, listener QRIS, apply burst. Production guard fail-fast.

## Operasional

- **Rotasi secret** §16.5: ENCRYPTION_KEY (dekripsi ulang dalam 1 transaksi), SESSION_SECRET
  (membatalkan token captive), CRON_TOKEN (ganti env + Scheduler dalam jendela sama).
- **Troubleshooting** §17.6.8 urut frekuensi: container tidak start karena DNS → root-dir penuh →
  tar salah arsitektur → env invalid → database terkunci proses lama → jam router melompat →
  token cloudflared salah → user API address tidak cocok.
- **ZeroTier**: image rakitan sendiri (`docker/zerotier/`), identity di volume persisten,
  `veth-zerotier` (nama `zt*` dilarang), spike §17.8.5 wajib lulus tertulis sebelum dipakai.

## Changelog & lisensi

- [Changelog.md](Changelog.md) — catatan rilis wajib §23.4.
- [BACKUP-PLAN-Billas-Go-x86.md](BACKUP-PLAN-Billas-Go-x86.md) — rencana push GitHub.
- Lisensi MIT ([LICENSE](LICENSE)).
