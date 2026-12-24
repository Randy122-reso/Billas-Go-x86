# Changelog — Billas Go (X86 Edition Terpadu)

Semua perubahan perilaku uang, route/JSON, skema, env, batas RAM/CPU, status ZeroTier,
dan daftar CIDR tepercaya contoh dicatat di sini (wajib §23.4).

## v1.2.0 — 24 Desember 2026 (X86 Edition Terpadu + Modul 11 Nodara)

Rilis kedua: Modul 11 Nodara lengkap (monitoring PPPoE, topologi, peta GPS, deteksi ODP
diduga down, notifikasi multi-kanal, OLT SNMP/file) mengikuti dokumen rencana v1.2.
Binary sekarang 11 subcommand, skema 33 tabel, 102 method-route.

### Diterapkan (kode + test)

- **Skema v3**: 10 tabel baru `nodara_*` (nodes, events, discovered_secrets, olt_sources,
  onu_status, sync_runs, notification_channels, notification_outbox, geocode_cache,
  maintenance_windows) + kolom monitoring pada `routers` dan `customers` (v2) + `users.role`
  diperluas `('admin','viewer')` via rebuild tabel idempotent (`user_version=3`,
  tertest upgrade v1→v2→v3 tanpa kehilangan data).
- **Poller**: per router `monitor_enabled=1`, `/ppp/active/print` tiap 5 dtk dan
  `/ppp/secret/print` tiap 300 dtk lewat `internal/rosapi`, kredensial monitor terpisah
  (fallback API billing + peringatan UI), anti tumpang tindih per router, timeout 4 dtk,
  retry 5/10/30 dtk, polling gagal tidak mengubah status siapa pun.
- **Mesin status §12.10**: fungsi murni di `internal/nodara` (hijau/kuning/kuning_tua/merah/abu,
  ambang merah min 3 pelanggan + 75% + burst 60 dtk + hold 30 dtk), agregasi induk dari
  SELURUH pelanggan eligible di bawahnya, gangguan massal >=80% dengan penekanan notifikasi
  node, baseline tanpa badai event setelah boot/sync putus > 10 menit, isolir keluar
  denominator dengan event beralasan isolir.
- **Topologi & peta**: node OLT-PON-ODC-ODP berinduk ketat (test menolak induk terbalik),
  kode tampil unik per router+tipe, peta Leaflet (jalan/satelit, cluster ODP kotak,
  pelanggan lingkaran, panel pelanggan + assign massal + perawatan), mentitik klik/GPS/paste
  dengan usulan wilayah waris 300 m dan suffix A..Z/AA radius 30 m, geocoder Nominatim
  cache 5 desimal + 1 req/dtk (provider `manual`/`none` tersedia).
- **Notifikasi**: outbox atomik (`ClaimDueOutbox`), dedup key `node-down/node-up/router-down`,
  cooldown per kanal+node dari outbox terakhir terkirim, jendela perawatan menahan notifikasi,
  kanal Telegram/webhook (header `X-Billas-Signature: sha256=<hmac>`)/email SMTP
  STARTTLS-TLS/WhatsApp gateway/ntfy, secret hanya dari env `NODARA_SECRET_*` via
  `secret_ref`, timeout kirim 10 dtk, retry backoff lalu expired, kegagalan 1 kanal tidak
  menahan kanal lain.
- **OLT**: provider SNMP (`gosnmp`, profil vendor OID + test fixture walk) dan import file
  CSV/JSON (`nodara-import-onu` + endpoint upload), pencocokan serial → MAC → ikatan manual,
  ONU tak cocok tersimpan sebagai temuan tanpa membuat pelanggan, label kepastian normatif
  (`Diduga down dari PPPoE`, `ONU LOS serentak…`, `ONU online, cek router pelanggan`,
  `ONU dying gasp…`), circuit breaker pelindung, daya optik di bawah ambang = peringatan.
- **HTTP**: 29 route Modul 11 baru (total 102) — 7 halaman admin (dashboard, map, topology,
  nodes, unmapped, events, integrations), snapshot JSON A.3b, SSE delta (`text/event-stream`,
  `no-store`, `X-Accel-Buffering: no`, heartbeat `: ping` 25 dtk, write deadline dimatikan
  per koneksi, maks 5 koneksi per sesi → ke-6 menjawab 429), titik/assign/nodes/channels/
  maintenance/olt-sync/import/export. Flag `FEATURE_NODARA=false` membuat semua route
  Modul 11 menjawab 403 dan menu disembunyikan; toggle settings `features.nodara` tersedia.
- **Peran viewer**: `users.role='viewer'` hanya lolos GET Modul 11 dan logout; route tulis
  dan export CSV menjawab 403; snapshot/JSON viewer tanpa kontak, alamat, IP sesi, paket,
  tempo, saldo. Migrasi v3 rebuild `users` idempotent (test upgrade v1→v3).
- **Import/export CSV**: header wajib `pppoe_username`, kolom lapangan opsional, tolak per
  baris (username tak dikenal, ODP tak dikenal, koordinat di luar rentang, kolom uang/identitas
  diisi), baris sah dalam 1 transaksi, ringkasan valid/rejected/unchanged + laporan per baris;
  export BOM UTF-8 + netralisasi formula (§12.8).
- **CLI & cron**: 2 subcommand baru `nodara-import-onu` dan `nodara-rebuild-status`; `serve`
  menjalankan poller + dispatcher; cron bertambah `nodara_notify` (dispatcher outbox tiap
  1 menit) dan `nodara_purge_events` (retensi `NODARA_EVENT_RETENTION_DAYS`).
- **Versi**: `billas version` kini `v1.2.0`; `.env.example` dilengkapi seluruh blok
  `NODARA_*` §10; README diperbarui (modul 11, subcommand, struktur, keamanan viewer).

### Koreksi kode selama pengembangan v1.2

- Diff aktif 5 dtk tidak lagi menyentuh kolom secret (menghapus `secret_present` palsu);
  keadaan secret hanya berubah pada tick secret 300 dtk.
- `processPoll` menerima flag `withSecret` agar poll aktif dan poll secret punya batas jelas.
- Rebuild migrasi v3 menonaktifkan `PRAGMA foreign_keys` hanya saat perlu dan menyalakan
  kembali dalam semua jalur sukses/gagal.

### Belum diuji (butuh perangkat/produksi)

- SNMP walk OLT vendor nyata (profil OID dari fixture test, bukan perangkat lapangan).
- Kirim notifikasi ke Telegram/WhatsApp/SMTP/ntfy gateway sungguhan (test memakai
  httptest server lokal).
- Smoke CHR/bare metal Modul 10 dan spike ZeroTier §17.8.5 (masih tunda dari v1.1).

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
  **Fase 13 tuntas 23 Desember 2026** (tertest penuh, lihat Koreksi kode di bawah).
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
  rosapi melawan fake server, `go test -race` lulus. Total **63 fungsi test**, semuanya hijau
  di sandbox linux/amd64 (build + vet + test + race).

### Fase 13 tuntas — tertest Modul 6-7 (23 Desember 2026)

- **Modul 6 simulator**: dispatch masuk pipeline webhook yang sama terbukti test — mode `sign`
  (tripay HMAC dan midtrans SHA512) melunasi order penuh + voucher via pipeline yang sama,
  event `webhook_events` berstatus `simulated`; mode `bypass` ditolak verifikasi tanpa efek
  bisnis; dispatch dobel tetap efek 1 kali; `simulator_runs` tersimpan dengan signature
  ter-mask; audit `simulator.dispatch` tercatat; `qris_static` dan provider asing ditolak
  dengan pesan jelas; POST dispatch flag OFF 403 di level HTTP (sesi admin + CSRF end-to-end).
- **Modul 7 API tester**: host dibangun dari base config terbukti (host input tidak pernah
  sampai server), whitelist path per provider dan method GET/POST/DELETE dijalankan, URL
  absolut (termasuk `//` dan query `://`) ditolak sebelum request dibuat, redirect 302 tidak
  diikuti, `qris_static` ditolak, provider tanpa base config ditolak; secret di body/request
  dan respons provider ter-mask di `api_tester_runs` — termasuk pada jalur error.
- **Production guard** (config `Validate`): flag ON di production tanpa
  `WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION` / `API_TESTER_ALLOW_PRODUCTION_REQUESTS` membuat
  boot gagal (tertest), mode/rentang invalid ditolak (mode simulator, mode tester, method
  di luar GET/POST/DELETE, timeout 1-60, body ≤ 1 MiB), flag OFF default tetap boot di
  production.

### Koreksi kode — masking API tester (protokol §24)

- Jalur error `Send` (koneksi gagal, redirect ditolak, timeout) sebelumnya menyimpan body
  permintaan **mentah** ke `api_tester_runs`; kini jalur error menyimpan versi ter-mask yang
  sama dengan jalur sukses — sesuai §4.7 "di-mask sebelum disimpan" tanpa pengecualian.
- `maskJSON` sebelumnya tidak menelusuri array of object, sehingga secret bersarang di dalam
  array respons provider (mis. `{"data":[{"server_key":...}]}`) tidak ikut ter-mask; kini
  array ditelusuri. Test baru membekukan kedua perilaku ini.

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

### Koreksi kode — UI §15: render layout, CSRF di dalam range, menu flag (23 Desember 2026)

Verifikasi bagian 15 UI/Views menemukan 5 cacat nyata yang tersembunyi karena
test lama hanya memeriksa status code, bukan isi halaman. Semua diperbaiki dan
kini tertest:

- **Semua 26 halaman mengembalikan body kosong (200)**: `layout.html` tidak
  dibungkus `{{define "layout"}}` sehingga template "layout" tidak pernah
  terisi — `ExecuteTemplate("layout")` gagal "incomplete template" dan error
  ditelan senyap (`_ = err`). Perbaikan: layout dibungkus define; kegagalan
  render kini dicatat `slog.Error` (tidak ditelan lagi). Ditambah test yang
  merender 25 halaman lewat handler nyata + halaman voucher lewat alur lunas.
- **CSRF di dalam `{{range}}` (7 template)**: customers, packages, invoices,
  routers, vouchers, reconciliation, qris_reconciliation memakai
  `{{.CSRF}}` di dalam baris tabel sehingga dievaluasi pada elemen
  (*store.Customer* dsb.) dan seluruh halaman gagal render begitu tabel punya
  baris. Perbaikan: `{{$csrf := .CSRF}}` ditangkap di level halaman.
- **`csrfField` (FuncMap wajib §15.1)**: nilai token tidak di-escape dan alasan
  `template.HTML` tidak dicatat. Perbaikan: nilai di-escape atribut
  (`HTMLEscapeString`) + alasan dicatat di kode; tertest dengan nilai berbahaya.
- **Menu admin tidak menyembunyikan Simulator/API Tester/BurstCalc saat flag
  OFF (§15.1)** dan link Modul 6/7 tidak pernah ada di navigasi. Perbaikan:
  `web.MenuFlags` diinjeksi per render dari resolver settings/env (toggle dari
  Admin Pengaturan langsung tercermin tanpa restart; tanpa penyedia = fail-safe
  OFF), tertest flag OFF/ON via settings.
- **`wifi/payment.html` tidak pernah dirender**: `wifi.js` mengarah ke
  `GET /wifi?stage=pay&order=...` tetapi handler mengabaikannya. Perbaikan:
  cabang `stage=pay` merender halaman pembayaran (nominal, poster QR via
  `store.TxnByOrder` bila transaksi punya QR, countdown, polling) — order
  captive saja, 404 untuk order lain.
- **Navigasi sesuai peran (§15.2)**: menu admin kini hanya dirender di halaman
  admin (`{{if .IsAdmin}}`), tidak lagi tampil di portal publik/pelanggan.

Total test kini **69 fungsi** (8 paket: +internal/web), semuanya hijau di
sandbox linux/amd64 — build, vet, test, race. Testing dihentikan setelah hijau.

### Verifikasi bagian 14 Alur Inti v1.1 (23 Desember 2026)

Seluruh alur §14.1–14.11 diperiksa silang ke kode dan test — tidak ada perubahan perilaku
baru pada verifikasi ini, hanya penegasan status:

- **14.1–14.4**: `POST /api/pay/create` + polling `GET /api/pay/status/{orderId}`, voucher
  idempotent + `retry_queue`, cron `vouchers`; `markPaid` monoton, alokasi saldo §12.4,
  cron `invoices` + `isolir` (skip garansi, kick); QRIS unik `qris_unique_ref` +
  `service_guaranteed_until` monoton (test `TestMarkPaidMonoton`,
  `TestMarkPaidKeduaTidakMaju2Kali`); captive portal Modul 5 lengkap.
- **14.5–14.6**: webhook raw body 256 KiB → 413, signature → 401 tanpa efek, idempotensi
  `(provider, event_key)` di `webhook_events`, mismatch/unmatched tidak auto-lunas, 200
  sesudah commit; cron 8 task dengan claim `job_state` dalam 1 transaksi.
- **14.7–14.8**: simulator Modul 6 masuk pipeline webhook yang sama, API tester Modul 7
  SSRF-safe (tertest fase 13, lihat di atas).
- **14.9**: subcommand `billas qris-inspect` (payload tidak pernah dicetak) dan
  `billas qris-assign-fixed-codes [--dry-run]` ada di `cmd/billas`.
- **14.10**: papan `GET /admin/reconciliation` + confirm + batch (pratinjau/terapkan,
  maksimal 200 baris, baris cocok tepat 1 saja diterapkan, invoice paid dilewati),
  `POST /admin/test-gateway` (timeout 10 detik, `qris_static` = parse + CRC, secret tidak
  tampil), settings hanya key §11.6.
- **14.11**: `POST /api/admin/burst/calc`, preset, `GET /api/admin/burst/router/targets`,
  `POST /api/admin/burst/apply` dengan `clientRequestId` + diff + read-back, restore dari
  journal — semua di belakang flag + CIDR tepercaya.

Suite: `go build ./...`, `go vet ./...`, `go test ./...`, `go test -race ./...` — 63 fungsi
test hijau di sandbox linux/amd64 (Go 1.23.4). Setelah ini testing dihentikan sesuai
permintaan; sisa pekerjaan hanya di perangkat nyata (lihat "Belum terbukti").

### Koreksi kode + audit pasca-push — claim/konfirmasi dan isolir/reaktivasi (23 Desember 2026)

Audit checklist rilis (Lampiran C) pasca-push `3207de9` menemukan dua alur inti yang belum
punya test langsung dan dua cacat nyata di jalur yang tidak tertutup test. Semua diperbaiki
dan ditutup test; suite kembali hijau penuh (vet, test, race).

- **Test baru (4)** — `TestIsolirDueCron` (isolir hanya pelanggan lewat tempo+tenggang tanpa
  garansi aktif, run kedua tidak mengisolir ulang, job disable/kick diantrekan),
  `TestClaimKonfirmasiReaktivasi` (claim nominal persis → konfirmasi admin → lunas 1 kali,
  tempo maju ke period_end, pelanggan reaktivasi dengan job enable/kick + audit
  `qris_claim.confirm` 1 kali, konfirmasi kedua tanpa efek),
  `TestClaimTolakNominalTidakCocok` (nominal salah → `unmatched` → tolak → invoice tetap
  unpaid, tolak/konfirmasi ulang error tanpa efek dobel),
  `TestQrisFixedAssignTanpaTabrakan` (kode diminta yang payable-nya dipakai ditolak bukan
  digeser, kandidat terkecil, assign ulang idempotent, payable karantina dihormati).
- **Diperbaiki — `customerTx` tanpa awalan `SELECT`** (`domain/invoice.go`): query rusak
  membuat setiap transaksi yang memanggil reaktivasi/konfirmasi claim/mark-paid admin gagal
  dengan "syntax error near id" saat runtime — tidak tertangkap sebelumnya karena alur ini
  belum tertest langsung.
- **Diperbaiki — tolak claim `unmatched` no-op diam-diam** (`store/repo_payment.go`,
  `domain/reconciliation.go`, template rekonsiliasi): `RejectClaimTx` hanya menyentuh status
  `claim`, padahal §4.8 mewajibkan konfirmasi nominal salah ditolak. Kini tolak berlaku
  untuk `claim` dan `unmatched`, mengembalikan false bila status bukan keduanya (service
  menjawab error jelas `ErrClaimNotPending`, bukan menulis audit tanpa efek), dan tabel
  Unmatched di halaman rekonsiliasi diberi kolom customer/invoice + tombol Tolak.
- Karena `confirmed_by` ber-FK ke `users`, fixture test kini membuat user admin sungguhan.
- Total suite: **73 fungsi test** hijau (build, vet, test, race) di sandbox linux/amd64.

### Belum terbukti (jujur §5-14)

- Smoke §18.3 di CHR/bare metal x86_64, ukur size/RAM §18.4, spike ZeroTier §17.8.5,
  WireGuard handshake lapangan, transaksi sandbox/production provider, scan QR 150015 di
  2 aplikasi pembayaran — **butuh perangkat dan akun nyata**, belum dijalankan.
- CI GitHub Actions belum punya run hijau (workflow disiapkan).
