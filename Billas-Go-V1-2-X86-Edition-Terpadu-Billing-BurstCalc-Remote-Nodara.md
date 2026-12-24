# 🧾 Billas Go v1.2 X86 Edition Terpadu — Rencana Pengembangan Aplikasi Terpadu (Go amd64, 1 App: Billing + BurstCalc + Remote Admin + Nodara Monitoring Peta Jaringan, MikroTik RouterOS 7 x86_64)

> **Tagline:** *Satu billing, semua akses. Hitung burst sekali, pakai di semua profil. Lihat ODP mana yang diduga putus, dari peta yang sama.*
>
> **Sub-tagline (README):** *Hotspot voucher tempo kalender, billing PPPoE dengan akun pembayaran persisten dan validitas `paid_until`, QRIS unik provider dengan garansi layanan, WiFi publik SSID RTRWNET dengan captive portal QRIS menjadi password unik per transaksi, QRIS nominal terkunci kode tetap per pelanggan dengan rekonsiliasi manual BRImerchant, Webhook Simulator admin-only, Gateway API Tester admin-only, BurstCalc terpadu untuk hitung rasio burst dan apply profil PPPoE/Hotspot/Simple Queue, remote admin privat lewat LAN, WireGuard native, dan ZeroTier container sebagai fitur remote test, serta **Nodara** sebagai Modul 11: monitoring PPPoE online/offline tiap 5 detik, topologi OLT-PON-ODC-ODP, peta GPS pelanggan dan ODP dengan nama wilayah dan suffix A B C, deteksi ODP diduga down, notifikasi multi-kanal dari outbox, dan pengayaan status ONU dari OLT lewat SNMP atau file import. Satu binary Go, satu database SQLite, satu sesi admin, container app `linux/amd64` plus sidecar ingress, jalan di CHR x86_64, RouterOS x86_64 bare metal, atau Docker amd64.*
>
> **Naming resmi:**
> - Repo: `billas-go` (1 codebase, target build dikunci `linux/amd64`)
> - Image app: `ghcr.io/<org>/billas-go:v1.2.0-amd64`
> - Image debug: `ghcr.io/<org>/billas-go:v1.2.0-amd64-alpine`
> - Image ZeroTier rakitan sendiri: `ghcr.io/<org>/billas-zerotier:<versi-zerotier>-amd64` (binary resmi `zerotier-one` + `iproute2` + `iptables`, §17.8)
> - File tar MikroTik: `billas-v1.2.0-linux-amd64.tar`, `cloudflared-<versi>-linux-amd64.tar`, khusus testing `tailscale-<versi>-linux-amd64.tar`, khusus remote test `billas-zerotier-<versi>-linux-amd64.tar`
> - Container: `billas`, `billas-cloudflared`, khusus testing `billas-tailscale`, khusus remote test `billas-zerotier`
> - Binary: `billas` (subcommand: `serve`, `migrate`, `healthcheck`, `version`, `admin-create`, `qris-inspect`, `qris-assign-fixed-codes`, `backup`, `cron-run`, `nodara-import-onu`, `nodara-rebuild-status`)
> - Database: `/data/billas.db`
> - Volume: `billas-data`, khusus remote test `billas-zerotier-data` untuk identity ZeroTier
> - Versi dokumen: **v1.2 X86 Edition Terpadu** (24 Desember 2026)
> - Target resmi: **CHR x86_64 dan RouterOS 7 x86_64 bare metal**, plus Docker `linux/amd64` untuk dev, staging, dan deploy di luar router
> - Bukan target v1.2: arm64, ARM 32-bit, MIPS, PPC, TILE, dan x86 32-bit
> - Status: **v1.2.0 IMPLEMENTASI SELESAI (kode + test lokal lulus di sandbox linux/amd64): Modul 1-10 v1.1 + Modul 11 Nodara lengkap (polling 5 dtk, mesin status §12.10, topologi, peta GPS, SSE, notifikasi outbox, OLT SNMP/file, CSV, viewer). 149 fungsi test, 33 tabel, 102 route, 11 subcommand. Deploy perangkat CHR/bare metal x86_64, smoke §18.3, SNMP vendor nyata, dan spike ZeroTier §17.8.5 BELUM diuji — butuh perangkat nyata.**
> - Integrasi v1.2: **Nodara bukan aplikasi kedua.** Tidak ada binary `nodara`, database `nodara.db`, container `nodara`, login Nodara, atau provider billing eksternal. Nodara adalah Modul 11 di dalam binary, database, sesi, router, dan pelanggan Billas yang sama. Nama Nodara dipertahankan sebagai nama modul dan awalan tabel/route/env-nya supaya batasnya jelas di kode.

Dokumen ini adalah satu-satunya rencana yang dibutuhkan untuk membangun Billas Go v1.2 dari folder kosong sampai rilis pertama, termasuk Modul 11 Nodara. Rencana Nodara yang tadinya berdiri sendiri sudah dilebur ke dokumen ini dan tidak lagi menjadi rujukan terpisah; jika ada perbedaan antara dokumen Nodara lama dan dokumen ini, dokumen ini yang berlaku. Semua perilaku bisnis, skema database, kontrak route dan JSON, format keamanan, aturan uang, rumus burst, target perangkat x86, jalur remote, dan checklist pengujian ditulis di sini. Jika ada hal yang belum diputuskan, dokumen ini menyatakannya sebagai keputusan yang wajib diambil sebelum fase terkait, bukan menyembunyikannya di balik rujukan ke dokumen lain.

**Kenapa dokumen ini perancangan ulang penuh, bukan tambalan:** 4 rencana yang tadinya berdiri sendiri sekarang menjadi 1 app. BurstCalc tidak lagi aplikasi kedua dengan binary, token, origin, dan `localStorage` sendiri; ia menjadi Modul 9 di dalam binary, database, dan sesi admin Billas yang sama. ZeroTier tidak lagi lampiran terpisah; ia menjadi Modul 10 remote admin sebagai fitur remote test yang terintegrasi ke topologi container, firewall, dan halaman admin yang sama. YAML app RouterOS **diurungkan dan tidak ada di dokumen ini**: tidak ada jalur `/app`, tidak ada contoh custom app, tidak ada swap file menu app yang dihitung. Satu-satunya jalur deploy di MikroTik adalah container manual dari file tar amd64. Nodara juga tidak lagi aplikasi kedua dengan polling, pelanggan, dan login sendiri: status PPPoE dibaca dari router Billas yang sama lewat RouterOS API yang sama, pelanggan yang dipetakan adalah baris `customers` Billas yang sama, dan status isolir dari billing dipakai mesin status Nodara supaya pelanggan isolir tidak dihitung sebagai gangguan ODP. YAML app hanya boleh dipertimbangkan lagi nanti sebagai perancangan versi yang lebih komplit, lewat revisi dokumen baru, bukan sebagai opsi yang menggantung di versi ini. File `docker-compose.yml` di Bab 17 bukan YAML app RouterOS, itu Compose untuk Docker di luar router.

**Arti 1 app, supaya tidak salah baca:** 1 binary `billas`, 1 container app, 1 database, 1 sesi admin/viewer, 1 daftar route, 1 daftar pelanggan, 1 daftar router. Sidecar bukan app kedua: `cloudflared` adalah ingress publik, `tailscale` adalah ingress testing, `zerotier` adalah ingress remote test. Ketiganya tidak punya logika bisnis, tidak punya database bisnis, dan tidak punya login sendiri. Menggabung sidecar ke container app tidak dikerjakan §17.9, karena coupling restart dan hak istimewa TUN justru merusak batas yang membuat app aman.

**Sebelas modul produk:**

| Modul | Nama | Inti perilaku |
|---|---|---|
| 1 | Hotspot voucher tempo kalender | Order sekali bayar, voucher punya `expires_at` kalender, cron merevoke voucher lewat tempo |
| 2 | Akun pembayaran persisten PPPoE | Akun terikat ke pelanggan, pembayaran dialokasikan ke invoice tertua atau saldo prepaid |
| 3 | Validitas langganan eksplisit | `paid_until` adalah tanggal layanan berbayar, bukan turunan status invoice |
| 4 | QRIS unik provider + garansi | Pembayaran memperpanjang `paid_until` dan `service_guaranteed_until`, garansi tidak pernah mundur |
| 5 | WiFi publik RTRWNET | Captive portal, bayar QRIS, password unik sekali tampil, push hotspot user ke MikroTik |
| 6 | Webhook Simulator | Admin-only, flag default OFF, dispatch masuk pipeline webhook yang sama |
| 7 | Gateway API Tester | Admin-only, flag default OFF, SSRF-safe dengan whitelist path |
| 8 | QRIS nominal terkunci kode tetap | Kode tetap per pelanggan, contoh base 150000 + kode 15 = payable 150015, claim pelanggan, konfirmasi manual admin dari riwayat BRImerchant |
| 9 | BurstCalc terpadu | Hitung rasio burst, snippet PPP/Hotspot/Queue/RADIUS/Static IP, preset dan journal di database, apply update profil existing dengan diff dan read-back, flag apply default OFF |
| 10 | Remote admin terpadu | LAN admin dan WireGuard native jalur privat utama, ZeroTier container fitur remote test untuk CGNAT, Tailscale Funnel khusus testing webhook, Cloudflare Tunnel khusus publik |
| 11 | **Nodara: monitoring dan peta jaringan** | Polling secret dan sesi aktif PPPoE tiap 5 detik lewat RouterOS API, topologi OLT-PON-ODC-ODP, peta GPS pelanggan dan ODP, nama wilayah waris tetangga dan suffix A B C, deteksi ODP diduga down, SSE realtime, notifikasi Telegram/webhook/email/WhatsApp gateway/ntfy dari outbox, status ONU dari OLT SNMP atau file import |

**Cara membaca dokumen ini:** Bab 0 keputusan fondasi x86 dan target ukuran. Bab 1-8 produk dan arsitektur. Bab 9-16 kontrak implementasi: repo, env, database, service, route, alur, UI, keamanan. Bab 17-24 deploy x86, remote, pengujian, timeline, rilis. Modul 11 Nodara tidak punya bab terpisah di belakang: perilakunya di §4.11, arsitekturnya di Bab 6-8, env-nya di Bab 10, tabelnya di Bab 11, kontrak mesin statusnya di §12.10, route-nya di Bab 13, alurnya di §14.13, UI-nya di §15.5, dan gerbang produksinya di §21.5. Lampiran A-D kontrak JSON/CSV/audit, tabel uji QRIS, burst, dan Nodara, checklist rilis pertama, contoh data uji normatif. Jika hanya punya waktu 10 menit, baca Bab 0, Bab 1, dan §17.6. Jika akan implementasi, baca berurutan tanpa lompat.

**Aturan bahasa dokumen ini:** kata **wajib** berarti syarat rilis, kata **sebaiknya** berarti rekomendasi kuat, kata **boleh** berarti opsional. Angka size dan RAM adalah **target dan estimasi** sampai diganti hasil ukur nyata di perangkat x86 target. Kata **remote test** berarti fitur dirancang lengkap tetapi belum terbukti di perangkat, dan tidak boleh diklaim jalan sebelum gerbang spike-nya lulus tertulis.

---

## 0. Keputusan Fondasi X86 — Target Resmi, Kenapa Go, Target Ukuran, dan Batasnya

> **Status implementasi v1.2.0:** SELESAI (kode): target amd64 terkunci di Dockerfile + workflow CI v1.1; ukur size/RAM nyata di perangkat ⬜.

### 0.1 Target resmi: 2 bentuk x86_64, 1 artifact amd64

Billas Go v1.2 resmi jalan di 3 tempat, dan ketiganya memakai artifact `linux/amd64` yang sama persis:

| Target | Bentuk | Peran resmi | Bukti rilis yang wajib ada |
|---|---|---|---|
| CHR x86_64 | VM, misalnya VMware, KVM, Hyper-V, VirtualBox | **Target produksi utama di dalam router** | Smoke test §18.3 di CHR versi RouterOS yang sama dengan produksi |
| RouterOS x86_64 bare metal | PC atau server yang boot RouterOS langsung | Target produksi di dalam router | Smoke test §18.3 di PC target, termasuk NIC dan disk nyatanya |
| Docker `linux/amd64` | PC atau server Linux di luar router | Dev, staging, dan produksi di luar router | Compose §17.2 jalan, health dan webhook sandbox lulus |

Yang **bukan** target versi ini: router arm64, ARM 32-bit, MIPS, PPC, TILE, dan instalasi x86 32-bit. Kode Go-nya memang portabel, tetapi portabel bukan berarti teruji. Menambah target arm64 sesudah v1.2 berarti revisi dokumen, artifact CI baru, dan smoke test di perangkat arm64 nyata. Klaim dukungan tanpa 3 hal itu dilarang.

Alasan mengunci 1 arsitektur bukan karena Go tidak bisa cross-compile. Alasannya beban bukti: setiap arsitektur resmi menggandakan artifact, checksum, contoh deploy, dan smoke test perangkat. Dengan 1 target, CI build native amd64, test jalan di arsitektur yang sama dengan produksi, dan tidak ada tar tertukar di folder rilis.

### 0.2 Tiga nama untuk target yang sama

Ini sumber salah unduh paling umum di x86. Ketiga nama berikut menunjuk target yang sama, dan dokumen ini memakai masing-masing hanya di tempatnya:

| Tempat | Nama yang benar | Contoh pemakaian |
|---|---|---|
| `/system/resource/print` di RouterOS | `architecture-name: x86_64` | Syarat lolos sebelum deploy, §17.6.1 |
| Paket RouterOS yang diunduh dari MikroTik | `x86` | Extra packages dan paket `container` versi sama dengan RouterOS |
| Go dan Docker | `amd64`, platform `linux/amd64` | `GOARCH=amd64`, nama image, nama file tar |

Aturan kerasnya: `architecture-name` wajib terbaca `x86_64` sebelum deploy dimulai. Jika terbaca selain itu, berhenti. Mengganti nama file tar tidak mengubah arsitektur binary di dalamnya, dan Skopeo hanya bisa memilih platform yang memang ada di image sumber, bukan mengubah binary arm64 menjadi amd64.

Catatan ZeroTier di x86: package `zerotier` RouterOS tidak tersedia untuk arsitektur x86, jadi tidak ada interface `zt1` native di target ini. Itulah alasan Modul 10 memakai container `billas-zerotier` rakitan sendiri §17.8, dan alasan statusnya remote test: jalur itu belum terbukti tembus di perangkat target, baru dirancang lengkap dengan gerbang spike.

### 0.3 Profil beban Billas

Beban Billas kecil dan didominasi I/O:

1. Request portal pelanggan dan admin, jumlahnya kecil.
2. Polling status pembayaran dari browser.
3. Webhook payment gateway.
4. Cron berkala: invoice, isolir, voucher, expire, backup.
5. Push ke MikroTik RouterOS API untuk hotspot user, PPP secret, dan apply burst profil Modul 9.
6. Hitung burst Modul 9, aritmetika integer kecil per request admin.
7. Query SQLite 1 file.
8. Polling Nodara Modul 11: sesi aktif PPPoE tiap 5 detik dan secret tiap 300 detik per router aktif, diff online/offline, agregasi status ODP, siaran SSE ke browser admin, dan dispatcher notifikasi outbox. Ini beban latar pertama Billas yang berjalan terus, bukan hanya saat ada request atau cron.

Tidak ada komputasi berat, tidak ada rendering video, tidak ada model machine learning, tidak ada traffic publik berskala besar. Polling Nodara memang periodik, tetapi isinya daftar sesi aktif yang di-diff di memori; yang ditulis ke SQLite hanya perubahan status, event, dan cache status node yang berubah. Profil ini cocok untuk 1 binary Go yang menjalankan HTTP server, worker antrean, cron ticker, poller Nodara, hub SSE, dan dispatcher notifikasi sebagai goroutine dalam 1 proses, selama batas CPU §0.5 dibuktikan dengan polling menyala, bukan hanya saat idle.

Di x86, CPU yang sama dipakai routing, queue, PPPoE, dan container, dan di CHR CPU itu juga dibagi dengan host VM. Billas tidak boleh menang melawan routing. Karena itu batas CPU dan RAM di §0.5 tetap ketat walaupun RAM CHR atau PC biasanya besar.

### 0.4 Keputusan runtime

| Keputusan | Pilihan | Alasan |
|---|---|---|
| Bahasa | Go, versi dipin di `go.mod` dan Dockerfile | 1 binary statis `linux/amd64`, goroutine untuk worker |
| Level instruksi CPU | `GOAMD64=v1` | Jalan di PC x86_64 lama dan VM yang CPU-nya dimasking hypervisor. `v2` dan `v3` dilarang karena binary bisa mati `illegal instruction` sesudah pindah host |
| HTTP | `net/http` stdlib, tanpa framework web | Route hanya puluhan, middleware bisa ditulis eksplisit dan diaudit |
| Template | `html/template` + `embed.FS` | Template, CSS, JS, dan logo masuk binary, tidak ada file view terpisah di container |
| Database | SQLite 1 file, WAL, driver pure Go | Deploy cukup mount 1 volume `/data`, backup cukup 1 file |
| Proses | Binary sebagai PID 1 | Tidak ada web server terpisah, tidak ada init system, tidak ada process manager |
| Container app | Image `scratch` produksi, varian Alpine untuk debug, keduanya amd64 | Image app hanya berisi binary dan CA certificate |
| Tunnel publik | `cloudflared` container terpisah, image amd64 versi dipin | Ingress publik outbound-only, token tunnel tidak masuk proses billing |
| Remote test | `zerotier` container terpisah rakitan sendiri, image amd64 versi dipin | Butuh TUN dan berpotensi `privileged=yes`, tidak boleh menyentuh container app |
| Cron | RouterOS Scheduler memanggil endpoint internal, ticker internal opsional | 2 pemicu, 1 pintu logika, dilindungi `job_state` |
| Jalur deploy di MikroTik | Container manual `/container` dari file tar amd64, satu-satunya jalur | Deterministik, IP tetap, jalan tanpa registry. YAML app diurungkan, tidak ada di versi ini |

### 0.5 Target size, RAM, CPU, dan disk

Target ini wajib dibuktikan dengan ukur nyata di CHR atau PC x86 target, bukan diklaim dari estimasi:

| Ukuran | Target rilis pertama | Cara ukur |
|---|---|---|
| Image app amd64 uncompressed | ≤ 40 MB | `docker images` di mesin amd64, dan `docker image inspect` memastikan `Architecture` = `amd64` |
| RAM idle container app | ≤ 64 MiB setelah 10 menit idle | `docker stats --no-stream`, dan `memory-current` container di RouterOS |
| RAM idle total app + cloudflared | ≤ 128 MiB | Jumlah kedua container produksi di perangkat target |
| RAM idle sidecar remote test | ZeroTier dan Tailscale masing-masing di luar target produksi, `memory-high` 64 MiB dan `memory-max` 128 MiB | `memory-current` saat spike §17.8.5 dan §17.7.4, container dimatikan saat tidak dipakai |
| CPU app saat idle | Mendekati 0, tidak ada polling sibuk | Resource container dan CPU router saat traffic routing normal |
| CPU app dengan Nodara menyala | Polling 5 detik tidak menaikkan CPU router secara terasa dan tidak mengganggu PPPoE/queue | `memory-current` dan CPU container selama 1 jam polling 1.000 pelanggan simulasi, dibandingkan polling mati |
| `GOMAXPROCS` di MikroTik | 2 | Env container §17.6.6, supaya bcrypt, poster, dan backup tidak mengambil semua vCPU routing |
| `GOMEMLIMIT` app | 96MiB, di bawah `memory-high` 128 MiB | Env container, 1 angka yang sama di semua bab |
| Startup sampai `/health` 200 | ≤ 10 detik | Timer saat restart container di perangkat target |
| Shutdown bersih | < 10 detik | Log SIGTERM sampai proses keluar |
| Disk container bebas sebelum deploy | ≥ 8 GiB, rekomendasi 16 GiB atau lebih | `/disk/print` di RouterOS, §17.6.2 |

Profil perangkat normatif:

| Profil | CPU | RAM total | Disk container | Status |
|---|---|---|---|---|
| CHR minimum lab | 2 vCPU | 2 GiB | 8 GiB bebas | Boleh lab dan produksi kecil yang terbukti ringan |
| CHR rekomendasi produksi | 4 vCPU | 4-8 GiB | 16-32 GiB | **Profil acuan dokumen ini** |
| Bare metal minimum | 2 core x86_64 | 4 GiB | SSD 16 GiB bebas untuk container dan data | Boleh jika NIC dan disk lulus §17.6.2 |
| Bare metal rekomendasi | 4 core x86_64 | 8 GiB | SSD terpisah untuk container dan data | Profil acuan bare metal |

RAM besar bukan alasan menaikkan batas container. Batas app `memory-high` 128 MiB dan `memory-max` 192 MiB, cloudflared 48 MiB dan 96 MiB, tetap sama di CHR 8 GiB dan di PC 16 GiB. Yang berubah mengikuti perangkat hanya ruang napas routing, bukan jatah Billas. Menaikkan batas wajib lewat bukti `memory-current` dan revisi dokumen.

Catatan jujur soal sidecar: image cloudflared sendiri puluhan MB uncompressed dan RAM idle belasan sampai puluhan MiB, tergantung versi yang dipin. Image ZeroTier rakitan sendiri juga bukan image kecil. Mengecilkan app tidak mengecilkan sidecar. Karena itu target total ditulis terpisah dari target app, supaya tidak ada klaim hemat yang menyembunyikan komponen tunnel.

Estimasi binary Go amd64 dengan driver SQLite pure Go, template embed, dan tzdata embed adalah belasan MB. BurstCalc menambah kode hitung dan 1 halaman admin, kenaikannya kecil. Nodara menambah Leaflet dan plugin cluster yang di-embed lokal, kode peta/topologi, dan klien SNMP; kenaikannya diperkirakan 1-3 MB dan target image ≤ 40 MB tetap berlaku. Tiles peta tidak masuk image dan tidak disimpan di container. Angka pastinya tergantung versi Go dan dependensi final. UPX dilarang: size memang turun, tetapi RAM saat decompress, waktu startup, dan perilaku di container RouterOS menjadi variabel baru.

Swap bukan bagian desain ini. Jalur container manual tidak membuat dan tidak mengandalkan swap file, dan target RAM di atas wajib lulus tanpa swap. Jika di router sudah terlanjur ada swap dari pemakaian lain, container Billas tetap diberi `swap-max=0` supaya tidak memakainya, dan keberadaan swap itu tidak pernah dihitung sebagai RAM.

### 0.6 Risiko terbesar bukan bahasa, dan bukan arsitektur

Risiko terbesar Billas adalah regresi logika uang:

1. Isolir pelanggan yang sudah bayar.
2. `paid_until` mundur atau maju 2 kali untuk 1 pembayaran.
3. Webhook dobel menjadi voucher dobel.
4. Claim QRIS terkonfirmasi 2 kali.
5. QR nominal terkunci tidak ter-scan atau nominalnya tidak terkunci.
6. Password voucher bocor ke log.

Risiko khas x86 dan remote ada di bawahnya, dan semuanya operasional:

1. Tar atau paket `container` salah arsitektur karena 3 nama di §0.2 tertukar.
2. Disk CHR masih 128 MiB bawaan image, container gagal ekstrak atau database kehabisan ruang.
3. Device-mode belum aktif dan konfirmasi cold reboot belum dijadwalkan, deploy berhenti di tengah.
4. Snapshot atau clone VM diperlakukan sebagai backup, lalu 2 Billas hidup dengan secret, token tunnel, dan database yang sama.
5. Jam VM melompat sesudah suspend, resume, atau restore snapshot, lalu cron isolir dan signature webhook salah waktu.
6. Billas mengambil CPU routing saat queue dan PPPoE sedang sibuk.
7. Apply burst mengubah profil yang salah atau nilai lama sudah berubah, semua pelanggan di profil itu ikut kena.
8. Container ZeroTier jalan `privileged=yes` sebagai root, identity hilang sesudah container dibuat ulang, atau forwarding-nya membuka LAN ke member ZeroTier lain.
9. Polling Nodara tiap 5 detik membebani RouterOS API, menulis SQLite terlalu sering, atau mengirim badai notifikasi saat router reboot dan semua pelanggan putus serentak.
10. Titik GPS dan nama wilayah pelanggan bocor ke peran yang tidak berhak, atau viewer Nodara bisa melihat data uang pelanggan.

Karena itu urutan bangun di Bab 19 menaruh inti uang lebih dulu, BurstCalc hitung sebelum apply, apply sebelum ZeroTier, modul admin-only paling akhir, verifikasi perangkat x86 di fase 0, dan Bab 18 mewajibkan test untuk setiap aturan uang plus smoke test CHR sebelum rilis.

### 0.7 Yang tidak dikerjakan di v1.2

1. Aplikasi Android, PWA, atau frontend SPA. UI server-side template.
2. Database selain SQLite. Tidak ada PostgreSQL atau MySQL.
3. Menggabung cloudflared atau zerotier ke container app. Cloudflared dibahas sebagai opsi masa depan di §17.9, zerotier tidak boleh digabung karena butuh TUN dan berpotensi `privileged=yes`.
4. Notification listener QRIS otomatis. Endpoint disiapkan, flag default OFF, syarat nyala di §21.2.
5. Provider pembayaran di luar 5 provider Bab 21.
6. Artifact arm64 atau arsitektur lain. Bukan ditunda diam-diam, memang di luar lingkup versi ini §0.1.
7. YAML app RouterOS. Diurungkan di v1.2: tidak dirancang, tidak dibuat contohnya, tidak ada jalur `/app`. Pertimbangan ulang hanya lewat perancangan versi yang lebih komplit nanti.
8. Aplikasi BurstCalc terpisah. Sudah dilebur jadi Modul 9, tidak ada binary, token, atau origin kedua.
9. ZeroTier sebagai jalur produksi yang diklaim jalan. Statusnya fitur remote test Modul 10 sampai gerbang spike §17.8.5 lulus tertulis.
10. Apply burst yang membuat atau menghapus objek RouterOS. Modul 9 hanya update profil dan queue yang sudah ada.
11. Nodara sebagai aplikasi, binary, container, database, atau login terpisah. Modul 11 hanya hidup di dalam Billas.
12. Adapter OLT HTTP API dan web scraping, provider router SNMP generik, dan billing eksternal CSV/REST/webhook ala rencana Nodara lama. Billingnya sudah internal; OLT HTTP/scraping masuk roadmap sesudah v1.2 §21.5.
13. Nodara mengubah konfigurasi router atau OLT. Modul 11 hanya membaca secret, sesi aktif, dan status ONU; satu-satunya tulis ke router tetap jalur billing dan apply burst yang sudah ada.

---

## 1. Analisis Sintesis — Billas Go v1.2 Terpadu

> **Status implementasi v1.2.0:** SELESAI (dokumen): jadi acuan pembagian modul 1-11; semuanya masuk kode.

Sintesisnya 9 kalimat:

1. **Satu binary amd64, semua peran.** HTTP server, worker `retry_queue`, cron ticker, dan kalkulator burst hidup dalam 1 proses Go `linux/amd64` dengan batas goroutine yang jelas.
2. **Satu database, satu sumber kebenaran.** SQLite WAL di `/data/billas.db`, uang INTEGER rupiah, tanggal bisnis Asia/Jakarta, preset dan journal burst ikut di database yang sama.
3. **Uang tidak bergerak tanpa bukti.** Webhook terverifikasi signature, claim QRIS menunggu konfirmasi admin, nominal tidak cocok masuk unmatched, tidak ada auto-lunas dari nominal yang salah.
4. **MikroTik tidak pernah ditunggu handler.** Semua push hotspot dan PPPoE masuk `retry_queue`, worker yang mengeksekusi dengan backoff. Apply burst pengecualian sadar: sinkron, karena admin menunggu diff dan read-back.
5. **Fitur berbahaya default OFF.** Webhook Simulator, Gateway API Tester, notification listener, dan apply burst mati secara default.
6. **x86 adalah target perangkat, bukan varian.** CHR dan bare metal x86_64 dibuktikan dengan smoke test sendiri, artifact hanya amd64.
7. **BurstCalc adalah modul, bukan aplikasi kedua.** Rumus, snippet, preset, journal, dan apply hidup di binary, database, dan sesi admin yang sama, dan terikat ke `packages.profile_name` serta `packages.rate_limit` yang memang sudah ada.
8. **Remote dipisah per tujuan, bukan 1 tunnel untuk semua.** Publik dan webhook lewat Cloudflare Tunnel, testing webhook lewat Tailscale Funnel, admin privat lewat LAN dan WireGuard native, ZeroTier container sebagai remote test untuk CGNAT yang belum terbukti.
9. **Nodara adalah modul, bukan aplikasi kedua.** Polling PPPoE, topologi ODP, peta GPS, dan notifikasi gangguan hidup di binary, database, pelanggan, router, dan sesi yang sama; status isolir billing membuat denominator deteksi ODP jujur, dan kegagalan poller atau OLT tidak pernah menjatuhkan billing.

**Keputusan produk yang dikunci dokumen ini:**

| # | Keputusan | Dampak |
|---|---|---|
| 1 | `paid_until` inklusif: pelanggan berhak layanan sampai akhir tanggal itu | Cron isolir membandingkan tanggal, bukan jam |
| 2 | Garansi layanan monoton: `service_guaranteed_until` tidak pernah mundur | Cron isolir wajib skip garansi aktif |
| 3 | Kode tetap QRIS unik dalam arti payable tidak tabrakan | Assign yang tabrakan ditolak, bukan diam-diam digeser |
| 4 | Claim "sudah bayar" tidak mengubah tempo | Hanya konfirmasi admin yang melunasi |
| 5 | Password captive ditampilkan sekali, dijaga flag database | Refresh tidak menampilkan lagi |
| 6 | Session disimpan di SQLite, cookie hanya membawa token acak | Logout dan expire bisa dicabut dari server |
| 7 | Semua secret hanya di backend | Payload QRIS, secret gateway, password router tidak ke UI, log, atau `/ready` |
| 8 | Target resmi hanya x86_64, artifact hanya amd64 | Tidak ada klaim arm64 tanpa revisi dan smoke test §0.1 |
| 9 | Deploy di MikroTik hanya tar manual, YAML app diurungkan | IP, firewall, dan secret deterministik §17.6, tidak ada jalur kedua |
| 10 | BurstCalc 1 app dengan Billas, preset dan journal di SQLite | Tidak ada token admin kedua, tidak ada `localStorage` per origin, apply diaudit di `audit_trail` yang sama |
| 11 | Apply burst hanya update profil existing, flag default OFF | Tidak membuat dan tidak menghapus objek RouterOS, diff dan read-back wajib §12.9 |
| 12 | ZeroTier adalah fitur remote test, belum terbukti | Tidak diklaim jalan sebelum spike §17.8.5, WireGuard native tetap jalur privat utama |
| 13 | Remote dipisah per tujuan | Publik, testing webhook, dan admin privat tidak dicampur dalam 1 tunnel §17.8.1 |
| 14 | Nodara 1 app dengan Billas, tabel berawalan `nodara_` | Tidak ada pelanggan, router, login, atau database kedua; titik GPS menempel di `customers` yang sama |
| 15 | Polling Nodara lewat RouterOS API 8728/8729 yang sudah ada, bukan REST | Tidak perlu www-ssl dan sertifikat baru; keputusan §8.3 tidak dibuka lagi |
| 16 | Secret di router yang belum ada di Billas tidak auto-membuat pelanggan billing | Masuk antrean `nodara_discovered_secrets`, admin yang menghubungkan atau membuat pelanggan |
| 17 | Status Nodara selalu label dugaan sampai didukung data ONU | PPPoE putus serentak ditulis diduga down, bukan vonis fiber putus |
| 18 | Viewer hanya untuk Nodara baca-saja | Viewer tidak melihat uang, nomor HP, alamat detail, dan tidak bisa mentitik atau assign |

---

## 2. Identitas & Naming (resmi)

> **Status implementasi v1.2.0:** SELESAI (kode): 11 subcommand persis daftar ini (`billas version` = v1.2.0), image tag v1.2.0-amd64 di compose, nama tar di deploy-x86.rsc.

| Hal | Nilai resmi |
|---|---|
| Produk | Billas Go X86 Edition Terpadu |
| Versi | v1.2 |
| Arsitektur binary dan image | `linux/amd64`, `GOAMD64=v1` |
| Target RouterOS | CHR x86_64 dan RouterOS x86_64 bare metal, `architecture-name` wajib `x86_64` |
| File tar app | `billas-v1.2.0-linux-amd64.tar` |
| Repo | `billas-go` |
| Module Go | `github.com/<org>/billas-go` |
| Image app | `ghcr.io/<org>/billas-go:v1.2.0-amd64` |
| Image debug | `ghcr.io/<org>/billas-go:v1.2.0-amd64-alpine` |
| Image ZeroTier | `ghcr.io/<org>/billas-zerotier:<versi-zerotier>-amd64`, rakitan sendiri §17.8.3 |
| Container app | `billas` |
| Container tunnel | `billas-cloudflared` |
| Container remote test | `billas-zerotier`, `billas-tailscale` khusus testing |
| Network container MikroTik | Bridge manual `bridge-billas`, subnet `172.29.18.0/24` §17.6.4 |
| Network Compose | `billas-net` |
| Port app | 8080, listen langsung dari binary |
| Database | `/data/billas.db` |
| Backup | `/data/backups/billas-<timestamp>.db` |
| Volume | `billas-data` mount ke `/data`, `billas-zerotier-data` mount ke `/var/lib/zerotier-one` |
| Hostname publik contoh | `billing.example.id`, diganti hostname nyata di env |
| SSID WiFi publik | `RTRWNET` |
| Brand poster QRIS | `R.NET WIFI` |
| Modul BurstCalc | UI `/admin/burst`, API `/api/admin/burst/*`, tabel `burst_presets` dan `burst_journal` |
| Remote admin | LAN, WireGuard `wg-admin` HP `10.99.0.2/32`, ZeroTier test §17.8 |
| Modul Nodara | UI `/admin/nodara/*`, API `/api/admin/nodara/*`, tabel `nodara_*`, env `FEATURE_NODARA*` dan `NODARA_*` |
| Peta Nodara | Leaflet lokal di `/js/vendor/leaflet.js`, tiles OSM/Esri/custom XYZ dari env, tanpa CDN |
| Peran viewer | `users.role='viewer'`, hanya GET Modul 11, dibuat admin atau `admin-create --role viewer` |

Aturan naming:

- Tag image memakai semver ditambah arsitektur: `v<major>.<minor>.<patch>-amd64`. Varian debug berakhiran `-amd64-alpine`. Tag tanpa `-amd64` tidak dibuat, supaya image lama multi-arch tidak tertukar dengan artifact edisi x86.
- Nama env, tabel, kolom, route, settings key, dan nama aksi audit di dokumen ini adalah kontrak. Mengganti nama berarti mengubah dokumen ini lebih dulu.
- Contoh hostname, merchant, dan nominal di dokumen ini adalah contoh normatif untuk test, bukan data produksi.
- Nama VETH ZeroTier dikunci `veth-zerotier`, tidak boleh diawali `zt`, mengikuti temuan lapangan bahwa ZeroTier mengabaikan interface bernama `zt*` dan statusnya tetap offline.
- Kata **Nodara** hanya nama Modul 11. Nama produk, repo, image, container, binary, database, dan volume tetap Billas. Tidak ada artifact bernama nodara di rilis.

---

## 3. Ruang Lingkup

> **Status implementasi v1.2.0:** SELESAI (kode): lingkup dalam dikerjakan semua (modul 1-11), lingkup luar dihormati, asumsi diverifikasi saat fase terkait.

### 3.1 Di dalam lingkup

- Modul 1-11 Bab 4 secara lengkap, termasuk poster QRIS, rekonsiliasi manual, captive portal, flag modul 6-7, BurstCalc Modul 9, remote admin Modul 10, dan Nodara Modul 11: polling PPPoE, topologi OLT-PON-ODC-ODP, peta GPS, wilayah dan suffix, deteksi ODP diduga down, SSE, notifikasi multi-kanal, dan status ONU SNMP/file import.
- Webhook 5 provider: Tripay, Midtrans, Xendit, Duitku, QRIS statis.
- Push MikroTik RouterOS API TCP 8728 dan TLS 8729: hotspot user, PPP secret enable/disable, kick sesi aktif, dan apply burst update profil PPP, profil Hotspot, Simple Queue.
- Cron 9 task, retry queue dengan backoff, analytics CSV, backup dan restore drill.
- Build 1 arsitektur `linux/amd64` dengan `GOAMD64=v1`, image scratch dan varian Alpine debug, file tar amd64 untuk Billas, cloudflared, Tailscale testing, dan ZeroTier remote test rakitan sendiri.
- Deploy container manual di CHR x86_64 dan RouterOS x86_64 bare metal §17.6, plus Docker amd64 §17.2 untuk dev, staging, dan produksi di luar router.
- Remote admin LAN dan WireGuard native §17.8.2, ZeroTier container remote test §17.8.3-§17.8.5, Tailscale Funnel testing §17.7.
- Import/export CSV titik dan mapping Nodara yang tidak pernah menimpa kolom uang, paket, `paid_until`, saldo, dan kode QRIS pelanggan.

### 3.2 Di luar lingkup

- Fitur bisnis di luar modul 1-11.
- Artifact dan dukungan arm64, ARM 32-bit, MIPS, PPC, TILE, dan x86 32-bit §0.1.
- YAML app RouterOS dan jalur `/app`. Diurungkan, bukan ditunda diam-diam.
- BurstCalc sebagai aplikasi terpisah, dan ZeroTier sebagai klaim produksi sebelum spike lulus.
- Ganti database, ganti tunnel publik, aplikasi mobile, SPA.
- Notification listener QRIS menyala di produksi. Endpoint dan kontraknya ada, flag OFF.
- Otomasi membaca mutasi bank. Rekonsiliasi Modul 8 adalah manual dari riwayat BRImerchant, dan itu desainnya, bukan kekurangan sementara.
- Apply burst membuat atau menghapus profil, queue, secret, atau user RouterOS.
- Nodara mengubah konfigurasi router/OLT, adapter OLT HTTP API dan web scraping, provider router selain MikroTik, dan sinkronisasi billing eksternal. Pelanggan dan status langganan sudah internal di Billas.

### 3.3 Asumsi yang wajib diverifikasi sebelum fase terkait

| Asumsi | Cara verifikasi | Jika salah |
|---|---|---|
| Target benar x86_64 dan sanggup 2 container produksi, plus sidecar test saat dipakai | `/system/resource/print` terbaca `x86_64`, paket `container` x86 terpasang, sisa RAM dan disk memenuhi §0.5 | Berhenti. Jangan deploy tar amd64 ke perangkat lain, dan jangan menurunkan batas sampai routing terganggu |
| Disk container CHR atau bare metal cukup dan cepat | `/disk/print` dan `/disk/test`, layout §17.6.2 | Tambah disk virtual atau SSD kedua. Disk sistem 128 MiB bawaan CHR bukan tempat container |
| Device-mode bisa diaktifkan | Jadwal cold reboot VM atau PC dan akses konsol host | Deploy ditunda sampai jendela reboot ada, §17.6.2 |
| Traffic memang kecil | Perkirakan pelanggan, order per hari, polling per menit | Tinjau ulang pool SQLite, rate limit, dan interval polling |
| RouterOS x86 target mendukung API 8728/8729 | Uji login dan 1 operasi baca di CHR atau PC lab versi sama persis dengan produksi | Perbaiki `internal/rosapi` sebelum modul MikroTik dan apply burst dianggap selesai |
| Payload QRIS statis merchant valid | `billas qris-inspect`, scan QR hasil nominal terkunci | Modul 8 tidak boleh nyala sebelum payload benar |
| Akun gateway sandbox tersedia per provider yang dinyalakan | Buat transaksi sandbox dan terima webhook sandbox | Provider itu tetap OFF, provider lain tetap jalan |
| ZeroTier container bisa TUN di RouterOS target | Spike §17.8.5 di CHR atau PC lab versi sama persis, catat perlu `privileged=yes` atau tidak | Remote ZeroTier tetap berstatus test, jalur privat memakai LAN dan WireGuard. Billing tidak ikut gagal |
| Endpoint UDP WireGuard terjangkau dari HP | Handshake `wg-admin` dari data seluler, `latest-handshake` terbukti | Remote privat ditunda atau memakai ZeroTier test, port admin tidak dibuka ke WAN sebagai jalan pintas |
| Jam perangkat tersinkron NTP | Cek jam RouterOS, container, dan host VM. Uji sesudah restart VM | Perbaiki NTP dan sinkronisasi host sebelum menguji signature dan tempo. Snapshot lama tidak di-restore ke produksi |
| RouterOS API sanggup di-polling sesi aktif tiap 5 detik | Uji di CHR/PC lab dengan 1.000 sesi simulasi atau pelanggan nyata, ukur CPU router dan lama 1 polling | Naikkan `NODARA_POLL_ACTIVE_SECONDS` ke 10 atau 15 detik lewat env, jangan memaksa 5 detik sampai routing terganggu |
| Browser HP admin bisa GPS di jalur yang dipakai mentitik | Buka `/admin/nodara/map` lewat hostname HTTPS publik atau Tailscale, cek izin lokasi | Mentitik lewat klik peta atau paste koordinat; jalur LAN/WireGuard HTTP memang tidak memberi GPS browser |
| OLT mendukung SNMP dan OID vendor terverifikasi di perangkat | Walk OID profil vendor di OLT lab/produksi, cocokkan serial dan status ONU dengan tampilan OLT | Provider OLT tetap `none` atau `file-import`; Nodara inti tetap jalan tanpa data ONU |
| Tiles peta bisa dimuat browser admin | Buka peta dari HP di lapangan, cek tiles OSM/Esri tampil dan atribusi terbaca | Ganti `NODARA_TILE_URL` ke provider lain; topologi dan daftar tetap jalan tanpa tiles |

---

## 4. Modul Inti v1.2 (Perilaku Lengkap)

> **Status implementasi v1.2.0:** SELESAI (kode): modul 1-10 tertest dari v1.1; Modul 11 Nodara lengkap dan tertest (flag OFF 403, snapshot, viewer, SSE limit, CSV per baris).

Bab ini menulis perilaku yang wajib dibangun. Detail algoritma uang yang normatif ada di §12.3-§12.6 dan Lampiran D, rumus burst normatif di §12.9. Jika Bab 4 dan Bab 12 berbeda, Bab 12 yang berlaku dan Bab 4 wajib diperbaiki.

### 4.1 Modul 1 — Hotspot: Voucher Tempo Kalender

- Paket hotspot punya durasi kalender, misalnya 1 hari, 7 hari, 30 hari. Voucher hasil pembayaran punya `expires_at` timestamp Asia/Jakarta.
- `expires_at` dihitung dari waktu voucher dibuat ditambah durasi paket. Contoh: bayar 22 Desember 2026 pukul 15.00, paket 1 hari, `expires_at` 23 Desember 2026 pukul 15.00.
- Cron `vouchers` merevoke voucher yang `expires_at`-nya lewat dan mengantrekan `hotspot_disable` ke MikroTik.
- Order hotspot sekali bayar lewat QRIS statis memakai kode acak 101-999, expire 15 menit di Billas. Pembayaran QR yang masuk setelah order expire masuk unmatched, bukan auto-lunas.
- Halaman voucher menampilkan username, password, dan countdown kalender. Poster QRIS boleh tampil di halaman order sekali dengan countdown yang sama.
- Username voucher format `V` + 8 karakter, password 8 karakter, keduanya dari alfabet tanpa karakter ambigu `0O1lI`, digenerate dari `crypto/rand`.
- Voucher idempotent per order: webhook dobel menghasilkan 1 voucher dengan password yang sama.

### 4.2 Modul 2 — PPPoE: Akun Pembayaran Persisten per Pelanggan

- Pelanggan PPPoE bisa punya akun pembayaran persisten, misalnya virtual account tetap, yang terikat ke pelanggan, bukan ke 1 invoice.
- Pembayaran masuk dialokasikan dengan algoritma §12.4: masuk saldo pelanggan, bayar invoice unpaid tertua selama saldo cukup, sisa menjadi saldo prepaid, dan saldo yang cukup untuk 1 periode tanpa invoice unpaid menjadi invoice prepaid lunas.
- `getOrCreate` wajib idempotent: dipanggil 2 kali menghasilkan 1 baris akun. Dijaga constraint unik database dan transaksi, bukan cek-then-insert tanpa kunci.
- Provider yang tidak mendukung akun persisten mengembalikan error `ErrNotSupported` dengan pesan jelas, bukan diam-diam fallback ke provider lain.
- Saldo prepaid tampil di portal pelanggan dan halaman admin pelanggan. Saldo tidak pernah negatif.

### 4.3 Modul 3 — PPPoE: Validitas Langganan Eksplisit (`paid_until`)

- `paid_until` adalah tanggal inklusif layanan berbayar sampai kapan. Bukan turunan dari status invoice terakhir.
- Invoice punya `period_start` dan `period_end` inklusif. Invoice lunas memajukan `paid_until` menjadi maksimal nilai lama dan `period_end` invoice.
- Bayar awal mempertahankan anchor tanggal asal. Bayar telat dalam tenggang mempertahankan anchor. Bayar telat lewat tenggang dan sudah isolir menggeser anchor ke tanggal bayar. Algoritma lengkap dan contoh tanggal ada di §12.3.
- Cron isolir membaca `paid_until`, tenggang `CRON_GRACE_ISOLIR_DAYS` default 3 hari, garansi Modul 4, dan status pelanggan.
- Semua perhitungan periode ada di 1 fungsi murni yang ditest dengan tabel kasus: akhir bulan, Februari, tahun kabisat, anchor 29, 30, dan 31.

### 4.4 Modul 4 — PPPoE: QRIS Unik Provider + Garansi Layanan

- Pelanggan bisa punya QRIS unik provider (Midtrans, Xendit, Duitku) dengan `qris_unique_ref` yang tersimpan di `customer_payment_accounts`.
- Pembayaran via QRIS unik yang nominalnya cocok memperpanjang `paid_until` dan `service_guaranteed_until`. Nilai garansi monoton: tidak pernah mundur, dijaga di query update dengan `MAX(...)`, bukan hanya di kode aplikasi.
- `service_guaranteed_until` hasil pembayaran adalah maksimal nilai lama dan `paid_until` baru ditambah `PPPOE_SERVICE_GUARANTEE_DAYS`.
- Cron isolir wajib skip pelanggan dengan `service_guaranteed_until >= today`, walaupun invoice terlihat unpaid.
- UI pelanggan menampilkan "layanan dijamin sampai" tanggal garansi. UI admin menampilkan kolom QRIS unik dan garansi.
- Nominal webhook tidak cocok dengan nominal yang diharapkan masuk mismatch, tidak memperpanjang garansi.

### 4.5 Modul 5 — WiFi Publik SSID RTRWNET: Captive Portal QRIS menjadi Password Unik

Alur lengkapnya ditulis di §14.4. Perilaku intinya:

- Klien terhubung SSID `RTRWNET`, MikroTik hotspot redirect ke `https://billing.example.id/wifi` dengan parameter `router_id`, `ssid`, `client_ip`, `client_mac`.
- `GET /wifi` memvalidasi SSID terhadap `WIFI_ALLOWED_SSIDS`, membuat baris `captive_portal_sessions`, dan menerbitkan `session_token` HMAC dengan TTL `WIFI_SESSION_TOKEN_TTL` default 1800 detik. Format token dikunci di §16.3.
- `POST /api/wifi/pay/create` membuat order `source='captive_portal'`, rate limit per IP dan per MAC, batas pending order per MAC `WIFI_MAX_PENDING_ORDERS_PER_MAC` default 2.
- Paket yang tampil hanya paket hotspot dengan `available_on_captive=1`.
- Webhook lunas membuat voucher captive dengan username `W` + 8 karakter dan password unik 8 karakter tanpa `0O1lI`, `expires_at` kalender, lalu worker push hotspot user ke MikroTik.
- Password ditampilkan sekali di `GET /wifi/voucher/{orderId}` dengan peringatan simpan. Sekali tampil dijaga kolom `password_shown_at` di database, bukan hanya session browser.
- Cron `captive_sessions` meng-expire session pending lewat TTL. Cron `vouchers` merevoke voucher captive lewat tempo.

### 4.6 Modul 6 — Webhook Simulator (Admin-only, Flag-gated, Default OFF)

- Admin bisa membangun webhook sintetis untuk target order, invoice, atau akun persisten, per provider, mode `sign` atau `bypass`.
- Mode `sign` menghasilkan signature asli sehingga lulus verifikasi webhook provider itu. Mode `bypass` memakai header `X-Billas-Simulated: 1` dan hanya jalan saat flag ON.
- Dispatch wajib masuk pipeline webhook yang sama, bukan jalur pintas. Handler simulator memanggil service webhook yang sama dengan handler webhook publik, dengan penanda `simulated`.
- Riwayat run tersimpan di `simulator_runs` dengan signature di-mask. Audit `simulator.dispatch` tercatat.
- Production guard: flag ON di production tanpa `WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION=true` membuat boot gagal.
- Modul ini dikerjakan paling akhir di timeline. Route-nya tetap terdaftar sejak awal dan menjawab 403 saat flag OFF, supaya kontrak route tidak berubah di tengah jalan.

### 4.7 Modul 7 — Gateway API Tester (Admin-only, Flag-gated, Default OFF, SSRF-safe)

- Admin bisa mengirim request `GET`, `POST`, `DELETE` ke endpoint provider yang masuk whitelist path per provider.
- Base URL dari config provider, bukan input. URL absolut ditolak. Body dibatasi `API_TESTER_MAX_BODY_BYTES`, timeout dibatasi `API_TESTER_TIMEOUT_SECONDS`, redirect tidak diikuti.
- Header dan body yang mengandung secret di-mask sebelum disimpan ke `api_tester_runs` dan sebelum ditampilkan.
- Provider `qris_static` tidak punya API tester dan wajib ditolak dengan pesan jelas.
- Production guard sama polanya dengan Modul 6.
- SSRF-safe dibangun dari konstruksi, bukan filter string belakangan: URL dibangun dari base config ditambah path whitelist, host tidak pernah dari input pengguna. HTTP client khusus API tester dengan `CheckRedirect` menolak redirect.
- Modul ini dikerjakan paling akhir. Route tetap ada, 403 saat OFF.

### 4.8 Modul 8 — QRIS Nominal Terkunci Kode Tetap per Pelanggan + Rekonsiliasi Manual

Ini modul inti uang Billas. Perilakunya:

- Payload QRIS statis asli merchant disimpan hanya di env `QRIS_STATIC_PAYLOAD`, tidak pernah tampil di UI, log, atau `/ready`.
- Konversi ke nominal terkunci: parse TLV, hapus Tag 63, 55, 56, 57, set Tag 01 = `12`, set Tag 54 = nominal payable, urutkan tag numerik, build, lalu tambahkan `6304` + CRC16 dari `body + '6304'`. Dua kesalahan yang wajib jadi test regresi: CRC tanpa `6304` menghasilkan QR invalid, dan Tag 54 yang ditempel setelah Tag 62 ditolak parser ketat.
- NMID dibaca dari Tag 51 sub 02. Merchant dari Tag 59. Tag 53 wajib `360`. Payload CRC rusak atau NMID kosong diperlakukan seperti payload kosong.
- **Kode tetap per pelanggan PPPoE.** Contoh normatif: Budi base 150000, kode tetap 15, payable 150015, Tag 54 TLV `5406150015`, Tag 01 `12`. Invoice bulan berikutnya payable dan `qr_string` sama persis selama base tidak berubah.
- Kode tetap unik dalam arti payable tidak boleh tabrakan lintas base dan lintas pelanggan aktif. Assign yang tabrakan ditolak dan ditampilkan ke admin.
- Harga paket berubah: QR baru dengan kode tetap yang sama, payable lama tetap bisa dicari untuk rekonsiliasi lewat riwayat invoice.
- Pelanggan berhenti: kode masuk karantina `QRIS_FIXED_CODE_QUARANTINE_DAYS` default 90 hari, tidak boleh di-assign ke pelanggan lain sebelum karantina lewat.
- **Order sekali**, hotspot dan captive, tetap memakai kode acak 101-999 dan tidak boleh tabrakan dengan payable aktif pelanggan.
- Poster brand R.NET WIFI: logo dari aset, merchant dan NMID dari payload per transaksi, nominal terkunci ditampilkan, tanpa logo bank, tanpa meniru poster bank, tanpa hardcode NMID. Flag poster OFF berarti QR polos tampil sebagai fallback.
- Pelanggan klik sudah bayar: `POST /portal/invoice/{id}/claim-paid` membuat claim menunggu verifikasi. `paid_until` tidak berubah sebelum admin konfirmasi.
- Admin cek riwayat BRImerchant, cari nominal persis, lalu konfirmasi atau tolak di antrean rekonsiliasi. Konfirmasi nominal salah wajib ditolak. Konfirmasi kedua pada claim yang sama tidak boleh memajukan tempo 2 kali.
- Double-pay terkonfirmasi tanpa invoice unpaid menjadi invoice prepaid lunas dan tempo maju 1 periode.
- Claim nominal tidak cocok masuk unmatched, tidak bisa konfirmasi langsung.
- Notification listener fase 2 tetap OFF. Endpoint ada, 403 saat OFF, HMAC salah 401 saat ON, notifikasi dobel hanya 1 yang matched, nominal ambigu masuk unmatched.
- Verifikasi lapangan wajib sebelum rilis: QR 150015 hasil Billas ter-scan minimal 2 aplikasi pembayaran, merchant benar, nominal terkunci, dan pembayaran nominal kecil nyata muncul di riwayat BRImerchant dengan nominal gross persis payable.

### 4.9 Modul 9 — BurstCalc Terpadu (Admin-only, Apply Flag Default OFF)

BurstCalc adalah kalkulator rasio burst MikroTik yang hidup di dalam Billas. Bukan aplikasi kedua, bukan binary kedua, bukan token kedua. Admin yang sudah login Billas membuka `/admin/burst`, sesi dan CSRF yang sama berlaku, preset dan journal tersimpan di SQLite yang sama, dan apply diaudit di `audit_trail` yang sama.

**Hitung dan snippet, selalu tersedia saat `FEATURE_BURSTCALC=true`:**

- Input per arah upload dan download: `maxKbps`, rasio burst, threshold, limit-at, burst-time, priority. Rentang dan default normatif di §12.9. UI memakai Mbps, API memakai kbps integer.
- Output 1 string rate-limit RouterOS format `rx/tx` dengan urutan upload dulu baru download, plus snippet PPP profile, Hotspot profile, Simple Queue, RADIUS `Mikrotik-Rate-Limit`, dan Static IP queue. Semua snippet berasal dari 1 `CalcResult` yang sama, dihitung ulang di server, tidak pernah dipercaya dari browser.
- Contoh normatif: upload 5M, download 10M, rasio burst 200 persen, threshold 75 persen, limit-at 50 persen, burst-time 8 detik, priority 8 menghasilkan `5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k`.
- Peringatan wajib tampil jika burst tidak lebih besar dari max, threshold tidak di bawah burst, atau limit-at melebihi max. Peringatan bukan penolakan, input di luar rentang yang ditolak HTTP 422.
- Tombol salin per snippet dan unduh file `.rsc` dari browser. File `.rsc` hanya berisi perintah yang sama dengan snippet tampil, nama file memakai nama profil dan timestamp.
- Dari form paket admin ada tombol **Hitung burst** yang membuka `/admin/burst?package_id=<id>` dengan nama profil terisi dari `packages.profile_name` dan rate-limit lama tampil sebagai pembanding. Hasil hitung bisa disimpan kembali ke `packages.rate_limit` lewat form paket biasa, bukan jalur tulis diam-diam dari kalkulator.

**Preset dan journal, di database bukan di browser:**

- Preset maksimum 100 per admin, nama unik case-insensitive, boleh terikat ke 1 paket lewat `package_id`. Journal maksimum 200 entri per admin, FIFO, mencatat calc yang ditandai, apply sukses, apply gagal, dan restore.
- Export preset dan journal menghasilkan 1 file JSON. Import memvalidasi schema version, jumlah entri, dan rentang input sebelum menulis, dan menolak nama preset yang tabrakan dengan pesan eksplisit.
- Karena preset hidup di server, preset yang sama terbaca dari LAN, WireGuard, ZeroTier test, dan hostname publik. Masalah origin `localStorage` yang dulu memisah preset per alamat akses hilang dengan desain ini, dan itu salah satu alasan utama peleburan.

**Apply, flag `FEATURE_BURST_APPLY=false` secara default:**

- Apply hanya **update** objek existing: PPP profile `rate-limit`, Hotspot user profile `rate-limit`, Simple Queue `max-limit` beserta field burst-nya. Tidak membuat, tidak menghapus, tidak mengganti nama objek RouterOS.
- Target dynamic dan target tanpa nama tidak bisa dipilih. Profil bernama `default` mewajibkan checkbox konfirmasi tambahan, karena semua user di profil itu ikut terpengaruh.
- Modal diff wajib: nama target, router tujuan, nilai lama, nilai baru, dan peringatan dampak. Tanpa modal diff tidak ada apply.
- Server menghitung ulang `CalcResult` dari input, membaca target dari RouterOS, mencocokkan nama, `.id`, dan nilai lama yang diharapkan. Beda 1 saja menjawab HTTP 409 dan tidak menulis apa pun.
- Sesudah set, server membaca ulang target. Apply hanya sukses jika read-back sama persis dengan nilai baru. Set yang timeout dibaca ulang 1 kali, status hanya sukses jika nilai baru terbukti terpasang.
- Klik ganda tidak meng-apply 2 kali: `clientRequestId` UUID dari browser, cache server 128 entri selama 600 detik, request ID sama dengan payload berbeda ditolak HTTP 409.
- Restore mengembalikan nilai lama dari journal dengan pemeriksaan yang sama: nilai sekarang wajib sama dengan nilai hasil apply yang tercatat, kalau sudah berubah di luar Billas restore ditolak 409.
- Apply hanya boleh dari alamat sumber tepercaya `BURST_APPLY_TRUSTED_CIDRS` §16.4. Admin yang login lewat hostname publik tetap bisa hitung dan lihat snippet, tetapi tombol apply menjawab 403 dari alamat yang tidak tepercaya. Ini pagar utama supaya akun admin yang bocor dari internet tidak langsung bisa mengubah profil semua pelanggan.
- Router tujuan dipilih dari tabel `routers` yang sama dengan billing, default router yang dipakai jika tidak dipilih. Kredensial API terenkripsi yang sama dipakai, tidak ada env password API kedua untuk BurstCalc.
- Setiap apply dan restore, sukses atau gagal, menulis `burst_journal` dan `audit_trail` dengan aksi `burst.apply` atau `burst.restore`.

### 4.10 Modul 10 — Remote Admin Terpadu (LAN, WireGuard, ZeroTier Test)

Modul 10 bukan fitur bisnis baru, ia adalah kontrak jalur akses admin yang resmi, supaya tidak ada lagi alamat remote yang dihafal dari catatan terpisah. Empat jalur, empat tujuan, tidak dicampur:

| Jalur | Untuk siapa | Alamat contoh | Status |
|---|---|---|---|
| Cloudflare Tunnel bernama | Pelanggan, captive portal, webhook gateway | `https://billing.example.id` | Produksi |
| Tailscale Funnel | Testing webhook sandbox alamat tetap | `https://<node>.<tailnet>.ts.net` | Testing §17.7 |
| LAN admin + WireGuard native | Admin privat, termasuk apply burst dan Winbox | `http://192.168.88.1:8081`, `http://10.99.0.1:8081` | Produksi privat §17.8.2 |
| ZeroTier container | Admin privat saat WAN di belakang CGNAT | `http://<ip-zerotier-container>:8080` | **Remote test** §17.8.3, belum terbukti |

Perilakunya:

- Halaman **Pengaturan** menampilkan bagian Remote: status flag ZeroTier test, alamat LAN dan WireGuard yang dikonfigurasi, daftar CIDR tepercaya apply, dan catatan hasil spike terakhir yang diisi admin manual. Billas tidak mengklaim bisa membaca status container sidecar dari dalam app, jadi yang ditampilkan adalah konfigurasi dan catatan uji, bukan status hidup yang dikarang.
- Login admin jalan dari semua jalur. Cookie session `Secure` hanya dikirim pada request HTTPS, supaya login dari alamat privat HTTP di dalam tunnel terenkripsi tetap bekerja §16.4. Ini detail kecil yang kalau salah membuat remote terlihat rusak padahal tunnel-nya tembus.
- Apply burst hanya dari CIDR tepercaya, dari jalur mana pun. Hitung, preset, dan snippet boleh dari semua jalur admin.
- Winbox lewat WireGuard dan lewat ZeroTier test adalah 2 bukti terpisah. Ping container tembus tidak boleh ditulis sebagai Winbox tembus, dan UI Billas tembus tidak boleh ditulis sebagai Winbox tembus.
- Port app tidak pernah dibuka langsung ke WAN. Jika WireGuard tidak handshake dan ZeroTier belum lulus spike, remote privat dinyatakan belum ada, bukan diakali dengan membuka port.

### 4.11 Modul 11 — Nodara: Monitoring PPPoE, Topologi ODP, dan Peta GPS

Modul 11 menjawab 1 pertanyaan lapangan: **pelanggan mana yang offline, berkumpul di ODP mana, dan ODP mana yang diduga putus.** Ia membaca keadaan jaringan, tidak mengubahnya.

**Sumber data dan kepemilikan kolom.** Ini aturan integrasi terpenting Modul 11:

| Data | Pemilik | Aturan |
|---|---|---|
| Nama, paket, `paid_until`, garansi, saldo, kode QRIS, status isolir/berhenti | Billing Billas | Poller, import CSV Nodara, dan provider OLT tidak pernah menimpa kolom ini |
| `pppoe_username`, `router_id` pelanggan | Admin Billas | Secret router yang belum terhubung masuk antrean temuan, tidak auto-membuat pelanggan |
| Online/offline, IP sesi, caller ID, secret ada/disabled/profile, terakhir online | Poller Nodara | Ditulis hanya dari hasil polling router, admin tidak mengedit manual |
| ODP pelanggan, titik GPS, wilayah, suffix | Admin/teknisi lewat Nodara | Tidak ditimpa polling, import billing, atau data OLT |
| Status ONU, LOS, daya optik Rx/Tx | Provider OLT | Hanya memperkaya kepastian label, tidak mengubah mapping ODP |

**Polling.** Per router aktif dengan `monitor_enabled=1`, goroutine poller membaca `/ppp/active/print` tiap `NODARA_POLL_ACTIVE_SECONDS` default 5 detik dan `/ppp/secret/print` tiap `NODARA_POLL_SECRET_SECONDS` default 300 detik, lewat `internal/rosapi` yang sama dengan billing. Kredensial polling memakai `routers.monitor_username` dan password terenkripsinya jika diisi, dianjurkan user RouterOS read-only yang dibatasi dari IP container; jika kosong, poller memakai kredensial API billing dan UI menampilkan peringatan. Polling tidak pernah tumpang tindih untuk router yang sama, timeout 4 detik, dan kegagalan polling mempertahankan status lama, menampilkan banner sync putus, lalu retry jeda 5, 10, 30 detik. Polling pertama sesudah boot adalah baseline: status online ditulis tanpa membanjiri event dan notifikasi.

**Pelanggan dan secret temuan.** Sesi aktif dicocokkan ke `customers.pppoe_username`. Secret yang ada di router tetapi belum ada pelanggannya, atau username pelanggan yang secret-nya hilang dari router, masuk antrean **Belum Terpetakan** lewat `nodara_discovered_secrets`. Admin memilih: hubungkan ke pelanggan yang sudah ada, buat pelanggan billing baru lewat form customer biasa, atau abaikan. Tidak ada pelanggan billing yang lahir diam-diam dari polling, karena pelanggan tanpa paket dan tempo adalah data uang yang cacat.

**Topologi.** Node berjenis `olt`, `pon`, `odc`, `odp` di tabel `nodara_nodes`, berinduk berurutan OLT ke PON ke ODC ke ODP. Pelanggan menempel ke 1 ODP lewat `customers.odp_id`. Node punya kode tampil, nama, wilayah, titik GPS, dan status cache. Node tidak di-hard-delete jika masih punya anak atau pelanggan; node kosong dinonaktifkan `is_active=0` mengikuti prinsip Billas.

**Mesin status.** Pelanggan eligible untuk hitungan ODP adalah pelanggan `status='active'`, secret ada dan tidak disabled, `monitor_enabled=1`, `ikut_hitung=1`, dan sudah ter-assign ke ODP. Pelanggan isolir, berhenti, secret disabled, dan belum terpetakan tidak masuk denominator. Warna node dihitung normatif di §12.10: hijau, kuning, kuning tua, merah diduga down, abu belum ada data. Status induk dihitung dari seluruh pelanggan eligible di bawahnya, bukan rata-rata warna anak. Dashboard menonjolkan node merah tertinggi yang induknya tidak merah, supaya teknisi pergi ke titik gangguan tertinggi, bukan ke 20 ODP di bawahnya.

**Peta dan mentitik.** Peta Leaflet lokal dengan tiles jalan OSM dan satelit Esri atau custom XYZ dari env. Marker ODP kotak, pelanggan lingkaran, cluster saat zoom jauh, garis ODP ke pelanggan saat ODP dipilih. Mentitik lewat klik peta, GPS browser, atau paste koordinat, dengan akurasi GPS ditampilkan. GPS browser hanya jalan di HTTPS, jadi mentitik di lapangan memakai hostname publik atau Tailscale; dari LAN/WireGuard HTTP, klik dan paste tetap jalan dan UI menyatakan GPS tidak tersedia di jalur ini, bukan diam-diam gagal.

**Wilayah dan suffix.** Titik baru mewarisi wilayah titik berwilayah terdekat dalam radius 300 meter. Jika tidak ada, reverse geocoding Nominatim dengan cache dan batas 1 request per detik, atau provider `manual`/`none`. Admin boleh mengoreksi wilayah, contoh Hujung Barat atau Turgak Selatan, dan koreksi manual menjadi sumber waris berikutnya. Titik sejenis berwilayah sama dalam radius 30 meter mendapat suffix berurutan: kosong, lalu A, B, C sampai Z, lalu AA. Suffix tersimpan dan tidak bergeser saat titik lain dihapus atau dipindah. Geocoder gagal tidak menggagalkan penyimpanan titik.

**Realtime.** Halaman dashboard, peta, dan topologi menerima delta status lewat SSE `GET /api/admin/nodara/stream` dengan heartbeat 25 detik. Snapshot awal dari `GET /api/admin/nodara/snapshot`. Perubahan sesi tampil maksimal 7 detik sesudah polling yang menangkapnya. Klien SSE lambat diputus, bukan menahan poller.

**Notifikasi.** Event node merah, node pulih, router sync putus, dan gangguan massal masuk `nodara_notification_outbox` per kanal aktif: Telegram, webhook bertanda tangan HMAC, email SMTP, WhatsApp lewat gateway pilihan operator, dan ntfy. Inti hanya membuat pesan kanonik; kanal adalah pelanggan outbox. Dedup key stabil, cooldown per kanal per node default 900 detik, event pulih tetap dikirim jika event down-nya terkirim, retry 30, 120, 600, 1800, 3600 detik maksimal 5 percobaan. Mode perawatan per node menekan notifikasi node itu dan anaknya. Jika 80 persen atau lebih pelanggan eligible 1 router putus serentak, yang dikirim 1 notifikasi gangguan massal/router, bukan puluhan notifikasi ODP. Flag `FEATURE_NODARA_NOTIFY` default OFF sampai kanal diuji.

**OLT dan ONU.** Provider OLT per sumber di `nodara_olt_sources`: `none` default, `snmp` dengan profil vendor, dan `file-import` CSV/JSON. Status ONU tiap 60 detik, daya optik tiap 300 detik dengan timeout 45 detik, karena walk optik sebagian OLT lambat. ONU dicocokkan ke pelanggan lewat serial, lalu MAC, lalu ikatan manual `customers.onu_serial`/`onu_mac`. PPPoE offline tetapi ONU online berarti dugaan masalah router pelanggan. ONU LOS serentak 1 ODP berarti dugaan kuat fiber ODP putus. Provider OLT gagal membuka circuit breaker 300 detik; status PPPoE dan peta tetap jalan. Adapter HTTP API dan web scraping OLT tidak dikerjakan di v1.2.

**Peran viewer.** `users.role='viewer'` hanya boleh membaca Modul 11: dashboard Nodara, peta, topologi, node, event, dan status pelanggan tanpa nomor HP, alamat detail, paket, tempo, saldo, dan data uang lain. Viewer tidak bisa mentitik, assign, mengubah node, kanal, atau membuka halaman billing mana pun. Admin tetap peran penuh yang sudah ada.

**CSV.** Export pelanggan berisi titik, wilayah, suffix, dan ODP. Import CSV hanya boleh mengubah kolom lapangan: ODP, titik, wilayah, suffix, serial/MAC ONU, `ikut_hitung`. Import yang mencoba mengubah nama, paket, tempo, saldo, atau status langganan ditolak per baris dengan laporan. Batas file 5 MB dan 10.000 baris, formula spreadsheet dinetralkan saat export.


---

## 5. Prinsip Desain v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): uang di domain murni + test, skema additive v1→v3, no hard delete, handler tipis.

1. **Aturan uang dan rumus burst ditulis sebagai fungsi murni yang bisa ditest.** Periode, alokasi saldo, kode tetap, QRIS TLV, dan burst tidak bergantung HTTP dan tidak bergantung database untuk diuji.
2. **Kontrak dokumen ini adalah syarat rilis.** Skema database, env, route dan status code, JSON polling, nama aksi audit, dan format keamanan Bab 16 tidak diganti diam-diam saat coding.
3. **Skema database additive setelah v1.2.** Perubahan skema berikutnya hanya menambah tabel dan kolom nullable. Tidak ada `DROP` kolom dan tidak ada ubah makna kolom lama tanpa versi mayor baru.
4. **Fail-safe by default.** Modul 6, Modul 7, notification listener, dan apply burst default OFF. Production guard fail-fast. Payload QRIS kosong membuat `/ready` tidak sehat untuk `qris_static` dan pembuatan QR gagal dengan pesan jelas, tetapi boot tetap lulus dan gateway lain tetap jalan.
5. **Secret tidak pernah keluar backend.** Payload QRIS, secret gateway, password router, password voucher, signature webhook, dan token cron tidak ke UI, tidak ke log, tidak ke `/ready`. Masking dilakukan di titik simpan, bukan hanya di titik tampil.
6. **Stdlib dulu.** Dependensi eksternal baru wajib punya alasan tertulis di Bab 8: masalah apa, kenapa stdlib tidak cukup, tambahan size berapa.
7. **1 proses, banyak goroutine, batas jelas.** HTTP, worker, dan cron ticker punya `context` sendiri, bisa dimatikan bersih saat SIGTERM, dan tidak saling memblokir. Worker yang macet tidak boleh membuat portal ikut macet.
8. **SQLite ditulis serial, dibaca bebas.** 1 jalur tulis yang terkendali, WAL untuk baca. Lihat §11.4.
9. **Waktu selalu Asia/Jakarta.** `TZ` dihormati, tzdata di-embed, tanggal bisnis tidak pernah dihitung dari UTC diam-diam.
10. **Setiap keputusan yang mengurangi scope ditulis.** Tidak ada modul hilang diam-diam. Jika scope dipotong, dokumen ini diperbarui lebih dulu.
11. **1 arsitektur yang dibuktikan, bukan banyak arsitektur yang diklaim.** Build, CI, contoh perintah, dan smoke test semuanya amd64 di x86_64. Dukungan arsitektur lain masuk lewat revisi dokumen, bukan lewat asumsi portabilitas Go.
12. **Routing menang atas billing.** Batas `GOMAXPROCS`, `GOMEMLIMIT`, dan `memory-max` melindungi CPU dan RAM router. Billas yang lambat sesaat lebih baik daripada PPPoE dan queue yang terganggu.
13. **1 app, sidecar hanya ingress.** Logika bisnis hanya di binary `billas`. Sidecar yang kompromi tidak boleh membawa database bisnis, dan app yang kompromi tidak boleh membawa hak TUN.
14. **Belum terbukti ditulis belum terbukti.** ZeroTier remote test dan apply burst punya gerbang bukti masing-masing, dan dokumen serta UI tidak boleh menaikkan statusnya sebelum bukti itu ada.
15. **Kepemilikan kolom antar modul.** Billing memiliki uang dan tempo, poller memiliki status sesi, admin lapangan memiliki titik dan mapping ODP, OLT memiliki status ONU. Modul yang bukan pemilik tidak menimpa, termasuk lewat import CSV.
16. **Monitoring tidak boleh mengganggu yang dimonitor.** Polling Nodara yang membebani router, mengunci SQLite, atau membanjiri notifikasi adalah bug, walaupun datanya akurat. Routing dan billing menang atas kesegaran peta.
17. **Label dugaan tidak dinaikkan diam-diam.** Warna merah berarti pola PPPoE memenuhi aturan §12.10. Kepastian hanya naik oleh data ONU atau konfirmasi teknisi, dan UI menulis alasannya.
18. **Data lokasi adalah data sensitif.** Titik rumah pelanggan hanya untuk admin dan viewer Nodara, tidak tampil di portal pelanggan, tidak masuk JSON publik, dan tidak dikirim ke geocoder lebih dari koordinat yang sedang dimentitik.

---

## 6. Arsitektur Terpadu v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): 1 binary 11 subcommand, 1 database SQLite WAL, worker + cron + poller + dispatcher dalam 1 proses `serve`.

```text
                         ┌─────────────────────────────────────┐
                         │  Cloudflare Edge (HTTPS)            │
                         │  pelanggan + webhook gateway        │
                         └───────────────┬─────────────────────┘
                                         │ (outbound-only tunnel)
┌──────────────────────────────┐         ▼
│  billas-cloudflared          │  ┌─────────────────────────────────┐
│  172.29.18.3                 │─▶│  billas (Go, 1 binary, 1 app)   │
└──────────────────────────────┘  │  172.29.18.2:8080               │
┌──────────────────────────────┐  │  ├─ HTTP server :8080           │
│  billas-tailscale (testing)  │─▶│  │   portal, admin, /admin/burst│
│  172.29.18.4                 │  │  ├─ worker goroutine            │
└──────────────────────────────┘  │  │   retry_queue, backoff       │
┌──────────────────────────────┐  │  └─ cron ticker (opsional)      │
│  billas-zerotier (remote     │─▶│                                 │
│  test) 172.29.18.5 + TUN     │  └───────────────┬─────────────────┘
└──────────────────────────────┘                  │
   HP admin ── WireGuard wg-admin 10.99.0.2 ── DNAT 10.99.0.1:8081 ──┘
   HP admin ── ZeroTier network ── TUN container ── DNAT ────────────┘
   Admin LAN ── 192.168.88.1:8081 ── DNAT ──────────────────────────┘
                                          │
               ┌──────────────────────────┼──────────────────────────┐
               ▼                          ▼                          ▼
     ┌──────────────────┐       ┌───────────────────────┐  ┌──────────────────┐
     │  SQLite          │       │  Payment Gateway      │  │  MikroTik API    │
     │  /data/billas.db │       │  Tripay/Midtrans/     │  │  hotspot + PPPoE │
     │  WAL, backup     │       │  Xendit/Duitku/QRIS   │  │  profil burst    │
     └──────────────────┘       └───────────────────────┘  │  TCP 8728 / 8729 │
                                                           └──────────────────┘
   MikroTik RouterOS Scheduler ──▶ POST /internal/cron/run
   Poller Nodara ──▶ RouterOS API /ppp/active/print + /ppp/secret/print
   Provider OLT (SNMP/file) ──▶ status ONU ──▶ mesin status ──▶ SSE ke browser
   Outbox Nodara ──▶ Telegram/webhook/email/WhatsApp gateway/ntfy
   Browser admin ──▶ tiles OSM/Esri dan GPS; app ──▶ Nominatim (cache, 1 req/detik)
```

Aturan arsitektur:

1. Hanya binary `billas` yang membaca database, secret gateway, payload QRIS, dan password router. Sidecar hanya meneruskan paket.
2. Semua ingress masuk ke port 8080 yang sama. Perbedaan jalur dikenali dari alamat sumber dan header tepercaya §16.4, bukan dari port atau binary berbeda.
3. Gateway outbound memakai `net/http` client dengan timeout eksplisit per provider.
4. Webhook gateway masuk `POST /api/webhook/{provider}`, raw body dibaca lebih dulu, signature diverifikasi, baru body di-parse.
5. Push MikroTik billing selalu async: enqueue ke `retry_queue` dalam transaksi bisnis yang sama, worker goroutine yang mengeksekusi. Handler tidak menunggu MikroTik.
6. Apply burst adalah satu-satunya operasi MikroTik sinkron dari handler, karena admin menunggu hasil read-back. Timeout-nya pendek dan kegagalannya tidak masuk `retry_queue`, admin yang memutuskan coba lagi atau restore.
7. Container ZeroTier adalah satu-satunya komponen yang boleh `privileged=yes`, dan itu pun hanya jika spike §17.8.5 membuktikan TUN tidak jalan tanpanya. App, cloudflared, dan tailscale tidak pernah privileged.
8. Poller Nodara, hub SSE, dispatcher notifikasi, dan poller OLT adalah goroutine di binary yang sama dengan `context` sendiri. Poller yang macet, kanal notifikasi yang gagal, dan OLT yang timeout tidak boleh memblokir HTTP, worker retry billing, cron, atau apply burst.
9. Operasi RouterOS API ke 1 router diserialkan per router dengan semaphore kecil: polling baca, push billing, dan apply burst tidak saling menabrak koneksi. Apply burst dan push isolir/reaktivasi didahulukan dari polling; polling yang terlambat dilewati, bukan diantrekan menumpuk.
10. Nodara hanya membaca router dan OLT. Tidak ada jalur tulis Modul 11 ke RouterOS, jadi tidak ada flag apply, CIDR tepercaya, atau journal untuk Nodara.

**Alur captive portal RTRWNET**

1. Klien terhubung SSID `RTRWNET`, MikroTik hotspot mengarahkan browser ke `https://billing.example.id/wifi?router_id=1&ssid=RTRWNET&client_ip=...&client_mac=...`.
2. `GET /wifi` memvalidasi SSID, mencatat `captive_portal_sessions`, menerbitkan `session_token` HMAC, menampilkan paket `available_on_captive=1`.
3. Klien memilih paket, `POST /api/wifi/pay/create` memverifikasi token, rate limit IP dan MAC, membuat order captive dan transaksi pembayaran.
4. Halaman pembayaran menampilkan QR atau instruksi gateway, browser polling `GET /api/wifi/status/{orderId}`.
5. Webhook lunas masuk pipeline §14.5, voucher captive dibuat idempotent, push hotspot user masuk `retry_queue`.
6. Polling melihat status paid, browser diarahkan ke `GET /wifi/voucher/{orderId}`.
7. Password ditampilkan sekali dengan peringatan simpan, `password_shown_at` diisi dalam transaksi yang sama.
8. Klien login hotspot MikroTik dengan username dan password itu. Cron merevoke voucher setelah `expires_at` lewat.

**Alur cron**

2 pemicu, 1 pintu logika:

1. RouterOS Scheduler memanggil `POST /internal/cron/run` dengan header `X-Cron-Token`. Ini pemicu utama.
2. Ticker internal Go opsional, default OFF lewat `CRON_TICKER_ENABLED=false`. Jika dinyalakan, ticker memanggil fungsi cron yang sama.
3. Keduanya memeriksa `job_state` per task: `invoices`, `isolir`, `vouchers`, `order_expire`, `invoice_expire`, `backup`, `logs`, `captive_sessions`. Task yang belum waktunya tidak jalan. Inilah yang mencegah dobel jalan jika 2 pemicu aktif.
4. Ringkasan JSON dikembalikan untuk pemicu HTTP, dicatat ke log untuk ticker. Format JSON di Lampiran A.

**Alur retry**

Worker goroutine loop dengan interval `RETRY_INTERVAL`, claim atomik baris `retry_queue`, push MikroTik, backoff eksponensial dari `RETRY_BACKOFF_BASE`, berhenti di `RETRY_MAX_ATTEMPTS`. Claim atomik artinya update status bersyarat dalam transaksi, bukan select lalu update terpisah yang bisa diambil 2 goroutine. Jenis job: `hotspot_create`, `hotspot_disable`, `hotspot_remove`, `pppoe_enable`, `pppoe_disable`, `pppoe_kick`, `hotspot_kick`.

**Alur Modul 8**

1. Admin mengisi `QRIS_STATIC_PAYLOAD` di env, restart, cek `/ready` status `qris_static` sehat dan NMID ter-mask benar.
2. Admin assign kode tetap per pelanggan, atau menjalankan `billas qris-assign-fixed-codes --dry-run` lebih dulu untuk melihat rencana dan tabrakan tanpa menulis database.
3. Invoice terbit: payable = base + kode tetap, `qr_string` dari `qris.WithAmount`, poster tampil di portal pelanggan.
4. Pelanggan scan QR, nominal terkunci, membayar. Uang masuk BRImerchant dengan nominal gross persis payable.
5. Pelanggan klik sudah bayar, claim menunggu verifikasi, tempo belum berubah.
6. Admin membuka antrean rekonsiliasi, mencari nominal dan waktu di riwayat BRImerchant, lalu konfirmasi atau tolak.
7. Konfirmasi yang cocok melunasi invoice, memajukan tempo 1 kali, mencatat audit, dan mengantrekan reaktivasi jika pelanggan sedang isolir.
8. Pembayaran tanpa claim dicatat admin sebagai unmatched lalu dicocokkan manual. Nominal ambigu tetap unmatched sampai jelas.

**Alur Modul 9**

1. Admin membuka `/admin/burst`, mengubah upload, download, rasio, threshold, limit-at, burst-time, atau priority.
2. Browser menunggu 150 ms lalu mengirim input ke `POST /api/admin/burst/calc` dengan CSRF header.
3. Server memvalidasi rentang, menghitung `CalcResult`, mengembalikan ringkasan, peringatan, dan 6 snippet.
4. Admin menyimpan preset, menyalin snippet, mengunduh `.rsc`, atau membuka panel apply.
5. Panel apply meminta daftar target dari router terpilih, admin memilih target, modal diff tampil, admin konfirmasi.
6. Server memeriksa flag, CIDR tepercaya, idempotensi, lalu membaca target, mencocokkan nilai lama, meng-set, membaca ulang, menulis journal dan audit.
7. Jika hasil tidak cocok, UI menawarkan restore nilai lama dari journal.

**Alur Modul 10**

1. Admin di LAN membuka `http://192.168.88.1:8081/admin`, paket di-DNAT ke `172.29.18.2:8080`.
2. Admin di luar mengaktifkan WireGuard HP, handshake ke `wg-admin` terbukti, lalu membuka `http://10.99.0.1:8081/admin`.
3. Jika WAN di belakang CGNAT dan WireGuard tidak handshake, admin mengaktifkan ZeroTier di HP dan membuka `http://<ip-zerotier-container>:8080/admin`, selama spike §17.8.5 sudah lulus. Sebelum lulus, jalur ini berstatus test dan kegagalannya bukan insiden billing.
4. Login, hitung burst, dan preset jalan dari jalur mana pun. Apply hanya lolos jika alamat sumber masuk `BURST_APPLY_TRUSTED_CIDRS`.

**Alur Modul 11 Nodara**

1. Poller membaca sesi aktif tiap 5 detik, diff username terhadap `customers.online`, menulis event online/offline hanya untuk yang berubah, dalam 1 transaksi tulis serial yang sama dengan billing.
2. Mesin status menghitung ulang ODP terdampak lalu agregasi ODC, PON, OLT dari pelanggan eligible di bawahnya §12.10.
3. Delta dikirim ke browser lewat SSE. Event yang memenuhi severity, cooldown, dan tidak dalam mode perawatan masuk outbox notifikasi per kanal.
4. Secret dibaca tiap 300 detik: secret baru tanpa pelanggan dan pelanggan tanpa secret masuk antrean Belum Terpetakan, bukan auto-membuat data billing.
5. Provider OLT memperkaya status ONU tiap 60 detik dan daya optik tiap 300 detik, tanpa mengubah mapping pelanggan.
6. Polling gagal: status lama dipertahankan, banner sync putus tampil, retry jeda 5, 10, 30 detik, dan tidak ada pelanggan yang dinyatakan offline hanya karena Billas gagal bertanya.

**Shutdown bersih**

SIGTERM dari container runtime: HTTP server berhenti menerima request baru, request berjalan diberi waktu selesai, poller Nodara dan dispatcher notifikasi berhenti mengambil kerja baru, koneksi SSE ditutup, worker menyelesaikan item yang sedang diklaim atau mengembalikannya ke antrean, koneksi SQLite ditutup, proses keluar. Target di bawah 10 detik.

---

## 7. Kontrak Infra v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): compose 2 service linux/amd64 env_file .env, healthcheck binary; ukur nyata di perangkat ⬜.

| Kebutuhan | Kontrak |
|---|---|
| Runtime container | OCI-compatible `linux/amd64`: Docker amd64 dan MikroTik RouterOS x86_64 container |
| Container app | `billas`, binary langsung PID 1, listen 8080, non-root UID 1000, tidak privileged |
| Container tunnel | `cloudflare/cloudflared`, token dari `CLOUDFLARE_TUNNEL_TOKEN`, tidak privileged |
| Container remote test | `billas-zerotier` rakitan sendiri, identity di volume persisten, `privileged=yes` hanya jika spike membuktikan wajib |
| Container testing | `tailscale/tailscale` khusus Funnel testing, dimatikan saat tidak dipakai |
| Network MikroTik | Bridge manual `bridge-billas` subnet `172.29.18.0/24`, IP tetap per container §17.6.4 |
| Public ingress | Tunnel menuju app port 8080, `http://billas:8080` di Compose, `http://172.29.18.2:8080` di MikroTik |
| Admin ingress privat | DNAT LAN dan WireGuard ke port 8081 router, ZeroTier test DNAT di dalam container zerotier §17.8 |
| Mount database | `billas-data` ke `/data`, writable oleh UID 1000 |
| Mount identity ZeroTier | `billas-zerotier-data` ke `/var/lib/zerotier-one`, tidak boleh hanya hidup di root-dir hasil ekstrak image |
| Log | stdout container, format text atau JSON dari `LOG_FORMAT` |
| Outbound HTTPS | Gateway dan Cloudflare, CA certificate wajib ada di image app |
| Outbound RouterOS API | 8728 atau 8729 dari container `billas` ke router |
| Outbound ZeroTier | UDP 9993 dan fallback TCP dari container `billas-zerotier` saja, pengecualian firewall tertulis §17.8.4 |
| DNS | Container app wajib bisa resolve hostname gateway dari dalam RouterOS |
| NTP | Host dan container tersinkron, kritis untuk signature dan tempo |
| Backup | `/data/backups/`, dibuat subcommand `billas backup` dan cron `backup` |
| Arsitektur | Hanya `linux/amd64`, `GOAMD64=v1`, dibuild dan ditest native amd64 di CI. RouterOS wajib `architecture-name: x86_64` §0.2 |
| Cron trigger | RouterOS Scheduler tiap 1 menit, ticker internal opsional default OFF |
| Internal endpoint | `/internal/*` hanya lewat tunnel dan token, tidak pernah publik tanpa token |
| Hotspot SSID RTRWNET | Redirect ke HTTPS billing dengan parameter router, SSID, IP, MAC |
| Healthcheck | Subcommand `billas healthcheck`, karena image scratch tidak punya shell dan wget |
| Batas RAM dan CPU | `GOMEMLIMIT=96MiB` di bawah `memory-high` 128 MiB, `GOMAXPROCS=2` di MikroTik §0.5 |
| Polling Nodara | Container app boleh mencapai RouterOS API 8728/8729 router yang dimonitor, user polling read-only dibatasi dari IP container `172.29.18.2` |
| Akses OLT | Container app boleh mencapai IP manajemen OLT hanya jika provider OLT aktif, SNMP 161/UDP atau file import tanpa jaringan |
| Outbound Nodara | Hanya ke endpoint aktif: Nominatim, Telegram, SMTP, webhook notifikasi, gateway WhatsApp operator, ntfy, dengan timeout eksplisit |
| Tiles dan GPS browser | Browser admin boleh mencapai provider tiles; GPS hanya di HTTPS hostname publik atau Tailscale, bukan LAN/WireGuard HTTP |
| SSE | Koneksi `GET /api/admin/nodara/stream` berumur panjang, heartbeat 25 detik, maksimal 5 per sesi, tidak tunduk write timeout HTTP biasa §16 |

Kontrak Modul 8: `QRIS_STATIC_PAYLOAD` wajib di production jika `qris_static` dipakai. Payload kosong membuat `/ready` tidak sehat untuk `qris_static` dan pembuatan QR gagal, gateway lain tetap jalan. Aset poster `rnet.png` di-embed ke binary, fallback teks R.NET WIFI jika aset tidak ada tidak boleh menghasilkan 500.

Kontrak Modul 9: apply tidak pernah menyala hanya karena container restart. Flag `FEATURE_BURST_APPLY` default `false` di semua contoh env, dan menyalakannya adalah langkah deploy tersendiri sesudah verifikasi §17.6.6.

Kontrak Modul 10: container ZeroTier boleh mati, gagal TUN, atau belum terotorisasi tanpa membuat billing ikut mati. `/ready` tidak memeriksa ZeroTier, karena remote test bukan syarat billing sehat.

Kontrak Modul 11: poller mati, OLT tidak terjangkau, geocoder gagal, tiles mati, dan kanal notifikasi gagal tidak membuat billing ikut mati dan tidak membuat `/ready` gagal. `/ready` hanya melaporkan label konfigurasi Nodara dan umur polling terakhir. Topologi dan daftar pelanggan tetap jalan saat tiles internet mati.

**Catatan image scratch, 5 hal yang sering dilupakan:**

1. **CA certificate.** Tanpa ini HTTPS ke Tripay, Midtrans, Xendit, dan Duitku gagal verifikasi. Copy `ca-certificates.crt` ke image. Wajib ditest dari dalam container, bukan dari mesin build.
2. **tzdata.** Import `_ "time/tzdata"` supaya Asia/Jakarta dikenal tanpa file zona waktu di image. Tambahan size sekitar 0,5 MB.
3. **Tidak ada shell.** Debug dari dalam container produksi tidak bisa. Karena itu disediakan varian image Alpine dengan tag akhiran `-alpine`, isinya binary yang sama. Produksi pakai scratch, debug pakai Alpine.
4. **DNS dan `/etc/resolv.conf`.** Resolver pure Go membaca file itu dari runtime container. Wajib diuji resolve hostname gateway dari dalam container di RouterOS x86, bukan hanya di Docker desktop.
5. **Bukti arsitektur di dalam image.** Subcommand `billas version` mencetak versi, commit, dan `linux/amd64`. Cek ini wajib sesudah container dibuat di RouterOS, karena nama file tar bisa saja diganti orang.

---

## 8. Stack & Dependensi v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): 4 dependensi langsung (modernc.org/sqlite, x/crypto, skip2/go-qrcode, gosnmp/gosnmp); klien RouterOS API tulis sendiri di internal/rosapi.

### 8.1 Stack final

| Komponen | Pilihan | Catatan |
|---|---|---|
| Runtime | Binary Go statis amd64, `CGO_ENABLED=0`, `GOAMD64=v1` | Versi Go dipin di `go.mod` dan Dockerfile, tidak floating. `v2` dan `v3` dilarang §0.4 |
| Web server | `net/http` server | Timeout baca, tulis, idle wajib diset eksplisit |
| Init | Binary sebagai PID 1 | Tangani SIGTERM, tidak ada child process |
| Base image app | `scratch` produksi, Alpine varian debug | Lihat Bab 7 |
| Base image ZeroTier | Alpine atau Debian slim, rakitan sendiri | Butuh shell, `iproute2`, `iptables` untuk entrypoint §17.8.3. Ini satu-satunya image non-scratch yang dirancang |
| Routing | `net/http` ServeMux pattern modern | Tanpa framework eksternal |
| Dependency injection | Wiring manual di `main` | Constructor eksplisit, mudah diaudit |
| Database | `database/sql` + `modernc.org/sqlite` | Keputusan di §8.2 |
| Logger | `log/slog` ke stdout | Rotasi urusan runtime container |
| HTTP client | `net/http` client | Timeout per provider, redirect policy eksplisit |
| QR | `github.com/skip2/go-qrcode` | PNG data URI untuk template |
| RouterOS client | `internal/rosapi` tulis sendiri | Keputusan di §8.3 |
| Kalkulator burst | `internal/burst` fungsi murni | Tanpa dependensi baru, §12.9 |
| Mesin status Nodara | `internal/nodara` fungsi murni + service polling | Aturan warna §12.10 bisa ditest tanpa router dan database |
| Peta | Leaflet + markercluster di-embed lokal, vanilla JS | Tanpa CDN, tanpa framework; tiles dari env |
| SNMP OLT | `github.com/gosnmp/gosnmp` | Alasan §8.4, hanya dipakai provider OLT SNMP |
| Notifikasi | `net/http` client + SMTP stdlib `net/smtp` | Kanal adalah pelanggan outbox §12.10 |
| Session | Store SQLite tabel `sessions` | Cookie hanya membawa token acak, format di Bab 16 |
| Password | `golang.org/x/crypto/bcrypt` | Cost 12, format di Bab 16 |
| Enkripsi router | `crypto/aes` + `crypto/cipher` AES-256-GCM | Format simpan dikunci di Bab 16 |
| Templating | `html/template` + `embed.FS` | Aturan Bab 15 |
| Static asset | `embed.FS` + handler static | CSS, JS, logo masuk binary |
| Test | `go test`, table-driven, `httptest` | Fixture dari contoh normatif dokumen ini |
| Static analysis | `go vet` wajib CI, `staticcheck` opsional |  |
| CI/CD | GitHub Actions native amd64 menuju GHCR | 1 platform `linux/amd64`, tanpa emulasi QEMU, `go test -race` jalan native |

### 8.2 Keputusan driver SQLite

| Driver | CGO | Binary amd64 | Build di edisi x86 | Keputusan |
|---|---|---|---|---|
| `modernc.org/sqlite` | Tidak | Lebih besar dari driver CGO, selisih beberapa MB | Bersih, `CGO_ENABLED=0`, scratch tanpa libc | **Dipakai** |
| `mattn/go-sqlite3` | Ya | Terkecil dan tercepat | Butuh toolchain C dan static musl supaya aman di scratch | **Tidak dipakai**, lihat alasan di bawah |
| `ncruces/go-sqlite3` | Tidak, WASM | Paling besar | Bersih | Tidak dipakai |

Syarat lama untuk mempertimbangkan `mattn/go-sqlite3` memang sekarang terpenuhi, targetnya hanya x86. Keputusan versi ini tetap **tidak** memakainya. Alasannya: selisih size beberapa MB tidak berarti di disk x86 16 GiB, performa SQLite bukan bottleneck billing, sedangkan CGO membawa toolchain C, risiko static linking, dan perbedaan perilaku build yang harus dibuktikan ulang di scratch. Mengganti driver demi beberapa MB adalah risiko uang yang tidak dibayar keuntungan apa pun. Keputusan ini ditutup di Bab 24.

Konsekuensi modernc yang diterima sadar: waktu compile lebih lama, performa di bawah driver CGO, DSN pragma memakai format `_pragma=...`. Untuk traffic billing amd64, performa bukan masalah. Yang wajib ditest: WAL, `busy_timeout`, `foreign_keys`, backup, dan perilaku saat database dikunci proses lain.

DSN normatif:

```text
file:/data/billas.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(FULL)&_pragma=journal_size_limit(67108864)
```

Nilai pragma ini adalah keputusan v1.2, bukan contoh. `synchronous(FULL)` dipilih sadar: di CHR, database hidup di disk virtual yang host-nya bisa mati, di-suspend, atau di-restore dari snapshot. `NORMAL` di WAL tidak merusak database saat listrik mati, tetapi transaksi terakhir bisa hilang. Untuk database uang dengan traffic sekecil Billas, biaya `FULL` tidak terasa dan kehilangan transaksi lunas jauh lebih mahal. Mengubahnya wajib lewat perubahan dokumen dan test konkurensi Bab 18.

File database SQLite sendiri portabel antar arsitektur. Backup dari versi ini bisa di-restore ke binary amd64 lain yang skemanya sama. Yang tidak portabel adalah image dan binary, bukan datanya.

### 8.3 Keputusan klien RouterOS API

Library pure Go untuk RouterOS API memang ada, misalnya `go-routeros/routeros` v3, tetapi kebutuhan Billas sempit dan kritis, jadi keputusannya **tulis `internal/rosapi` sendiri**:

- Protokol API binary RouterOS: kata length-prefixed, kalimat diakhiri kata kosong, reply `!re`, `!done`, `!trap`, `!fatal`.
- Login RouterOS v7: plain login dalam 1 kalimat, dan dukungan challenge lama jika router target membutuhkannya. Wajib diuji ke CHR atau PC x86 lab dengan versi RouterOS yang sama persis dengan produksi.
- TLS 8729 opsional sesuai `routers.use_tls`, verifikasi sertifikat tidak boleh dimatikan diam-diam. Jika sertifikat self-signed dipakai, pilihan `tls_insecure` wajib eksplisit di data router dan dicatat di log saat boot. Pin fingerprint SHA-256 boleh diisi di `routers.tls_pin_sha256`, dan jika terisi wajib cocok.
- Operasi yang didukung hanya yang dipakai Billas: hotspot user add, set, remove, print dengan query; PPP secret set enable/disable, print; PPP active print untuk polling Nodara dan remove untuk kick; hotspot active remove untuk kick; PPP profile print dan set `rate-limit`; Hotspot user profile print dan set `rate-limit`; Simple Queue print dan set field limit dan burst. Di luar itu tidak diimplementasikan.
- 1 koneksi per operasi atau pool kecil dengan tag, jangan 1 koneksi dibagi goroutine tanpa tag. Timeout dial, baca, tulis eksplisit. Error `!trap` diterjemahkan jadi error Go dengan pesan router utuh untuk log.
- REST API RouterOS v7 tidak dipakai, termasuk untuk polling Nodara, karena butuh www-ssl dan sertifikat, dan perilaku error-nya beda. Rencana Nodara lama yang memakai REST diganti keputusan ini saat integrasi: 1 klien API, 1 kredensial per router, 1 jalur firewall. REST hanya boleh ditinjau ulang sebagai keputusan terpisah setelah v1.2 stabil.

Operasi MikroTik yang wajib dipetakan di `domain/mikrotik.go` dan `domain/burst_apply.go`:

| Job atau aksi | Perintah RouterOS API | Kunci idempotency |
|---|---|---|
| `hotspot_create` | `/ip/hotspot/user/add` name, password, profile, limit-uptime bila ada, comment berisi order id | Username voucher unik, add yang sudah ada dianggap sukses jika password dan profile sama |
| `hotspot_disable` | `/ip/hotspot/user/set` disabled=yes berdasarkan `.id` hasil print name | Username |
| `hotspot_remove` | `/ip/hotspot/user/remove` berdasarkan `.id` | Username, tidak ditemukan dianggap sukses |
| `hotspot_kick` | `/ip/hotspot/active/remove` berdasarkan `.id` hasil print user | Username |
| `pppoe_enable` | `/ppp/secret/set` disabled=no berdasarkan `.id` hasil print name | PPPoE username pelanggan |
| `pppoe_disable` | `/ppp/secret/set` disabled=yes | PPPoE username pelanggan |
| `pppoe_kick` | `/ppp/active/remove` berdasarkan `.id` hasil print name | PPPoE username pelanggan |
| `nodara_poll_active` | `/ppp/active/print` field name, address, caller-id, uptime | Router + username, diff terhadap status tersimpan |
| `nodara_poll_secret` | `/ppp/secret/print` field name, profile, disabled, comment, last-logged-out | Router + username, temuan masuk antrean jika belum terhubung |
| `burst.apply` PPP | `/ppp/profile/print`, lalu `/ppp/profile/set` `.id` dan `rate-limit` saja | Nama + `.id` + nilai lama + `clientRequestId` |
| `burst.apply` Hotspot | `/ip/hotspot/user/profile/print`, lalu `set` `.id` dan `rate-limit` saja | Nama + `.id` + nilai lama + `clientRequestId` |
| `burst.apply` Queue | `/queue/simple/print`, lalu `set` `.id`, `max-limit`, `burst-limit`, `burst-threshold`, `burst-time`, `limit-at`, `priority` | Nama + `.id` + nilai lama + `clientRequestId` |

### 8.4 Dependensi eksternal final v1.2

Hanya 4 kelompok: `modernc.org/sqlite`, `golang.org/x/crypto`, `github.com/skip2/go-qrcode`, dan `github.com/gosnmp/gosnmp` khusus provider OLT SNMP Modul 11. Alasan gosnmp: SNMPv2c/v3 dengan walk tabel ONU adalah protokol biner yang salah jika ditulis sendiri untuk fitur baca status; stdlib tidak punya klien SNMP. Tambahan size wajib diukur dan dicatat, dan build tanpa provider OLT tetap memuatnya karena 1 binary. Leaflet dan markercluster adalah aset JS/CSS vendored yang di-embed, bukan dependensi Go, versinya dipin dan lisensinya disimpan di repo. BurstCalc tidak menambah dependensi, ZeroTier tidak masuk binary Go sama sekali. Dependensi transitif modernc banyak, itu diterima dan dicatat di `go.sum`. Menambah dependensi baru wajib alasan tertulis: masalah apa, kenapa stdlib tidak cukup, tambahan size berapa.

Build flags normatif:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
  go build -trimpath -ldflags="-s -w" -o billas ./cmd/billas
```

CI wajib gagal jika hasil build bukan amd64: cek `go version -m billas` memuat `GOARCH=amd64` dan `GOAMD64=v1`, dan `docker image inspect` image final memuat `Architecture` = `amd64`.

UPX dilarang.

---

## 9. Struktur Repo Final Billas Go v1.2

> **Status implementasi v1.2.0:** SELESAI (kode) dengan adaptasi nama file: service Nodara di domain dibagi nodara.go / nodara_hub.go / nodara_notify.go / nodara_olt.go / nodara_import.go (isi sama dengan rancangan nodara_poll/status/points/notify/olt/import); sisanya persis.

```text
billas-go/
├── cmd/
│   └── billas/
│       └── main.go                 # Subcommand: serve|migrate|healthcheck|version|admin-create|nodara-import-onu|nodara-rebuild-status|
│                                   # qris-inspect|qris-assign-fixed-codes|backup|cron-run
├── internal/
│   ├── config/
│   │   ├── env.go                  # Loader env + Validate()
│   │   └── settings.go             # Env-first, database fallback, flag features.*
│   ├── store/
│   │   ├── db.go                   # Buka SQLite, pragma, pool baca/tulis
│   │   ├── migrate.go              # Skema awal idempotent, cek PRAGMA table_info
│   │   ├── schema.sql              # DDL Bab 11, embed
│   │   └── repo_*.go               # Query per tabel, tanpa ORM
│   ├── burst/
│   │   ├── burst.go                # Fungsi murni hitung, validasi, format rate-limit
│   │   ├── snippet.go              # Snippet PPP/Hotspot/Queue/RADIUS/Static IP
│   │   └── burst_test.go           # Contoh normatif 5M/10M dan tabel batas
│   ├── domain/
│   │   ├── payment.go              # PaymentService: fallback chain, pilih gateway
│   │   ├── order.go                # OrderService + captive order
│   │   ├── invoice.go              # markPaid, periode, garansi monoton, reaktivasi
│   │   ├── voucher.go              # persist + persistCaptive, password unik
│   │   ├── customer.go             # isolirDue, cek garansi, saldo
│   │   ├── payment_account.go      # getOrCreate, getOrCreateQris idempotent
│   │   ├── package.go              # CRUD paket, available_on_captive, tautan burst
│   │   ├── router.go               # CRUD router, enkripsi password
│   │   ├── mikrotik.go             # Job hotspot dan PPPoE, kick
│   │   ├── burst.go                # Preset, journal, export/import Modul 9
│   │   ├── burst_apply.go          # Apply dan restore profil, diff, read-back
│   │   ├── captive.go              # Session HMAC, validate, expire
│   │   ├── webhook.go              # Pipeline verify, idempotency, dispatch, simulated
│   │   ├── simulator.go            # Modul 6
│   │   ├── apitester.go            # Modul 7, SSRF-safe
│   │   ├── reconciliation.go       # Rekonsiliasi umum + manual QRIS
│   │   ├── analytics.go            # Agregasi dashboard + CSV
│   │   ├── backup.go               # Copy database + wal_checkpoint
│   │   ├── audit.go                # audit_trail, daftar aksi Lampiran A
│   │   ├── cron.go                 # Task invoices, isolir, vouchers, expire, backup, logs
│   │   ├── nodara_poll.go          # Polling secret dan active, diff, temuan secret
│   │   │   ├── nodara_status.go        # Mesin status ODP sampai OLT §12.10
│   │   │   ├── nodara_points.go        # Mentitik, waris wilayah, suffix, geocode cache
│   │   │   ├── nodara_notify.go        # Outbox, cooldown, dedup, dispatcher kanal
│   │   │   ├── nodara_olt.go           # Sinkron ONU, pencocokan serial dan MAC
│   │   │   └── nodara_import.go        # CSV titik dan mapping, laporan per baris
│   │   └── retry.go                # Claim atomik, backoff
│   ├── gateway/
│   │   ├── provider.go             # Interface Provider Bab 12
│   │   ├── factory.go              # Map nama ke provider
│   │   ├── tripay.go
│   │   ├── midtrans.go
│   │   ├── xendit.go
│   │   ├── duitku.go
│   │   └── qris_static.go          # QRIS statis + kode tetap + poster data
│   ├── qris/│   ├── nodara/
│   │   ├── status.go               # Fungsi murni warna node dan agregasi
│   │   ├── geo.go                  # Haversine, suffix, kode tampil
│   │   ├── notify.go               # Interface kanal dan pesan kanonik
│   │   ├── channels.go             # Telegram, webhook, email, WhatsApp, ntfy
│   │   ├── olt.go                  # Interface provider OLT dan model ONU
│   │   ├── olt_snmp.go             # Profil vendor SNMP, walk status dan optik
│   │   ├── olt_file.go             # Import CSV/JSON daftar ONU
│   │   └── nodara_test.go          # Tabel kasus §12.10 dan Lampiran B.3

│   │   ├── qris.go                 # Parse TLV, WithAmount, CRC16, DecodeNMID
│   │   ├── qris_test.go            # Test 150015, regresi CRC dan urutan tag
│   │   └── poster.go               # PosterData, mask payload
│   ├── rosapi/
│   │   ├── client.go               # Dial, login, kalimat API, TLS opsional
│   │   ├── encode.go               # Length-prefixed word encoding
│   │   └── client_test.go          # Test melawan fake server
│   ├── httpapi/
│   │   ├── server.go               # Wiring route, middleware chain
│   │   ├── middleware.go           # Auth, CSRF, rate limit, security header, flag guard, CIDR tepercaya
│   │   ├── handlers_public.go      # Portal hotspot, voucher, health, ready
│   │   ├── handlers_payment.go     # Pay create/status, webhook
│   │   ├── handlers_wifi.go        # Captive portal RTRWNET
│   │   ├── handlers_admin.go       # Dashboard, CRUD, analytics, settings, remote
│   │   ├── handlers_customer.go    # Portal pelanggan, claim-paid, QR tetap
│   │   ├── handlers_qris_admin.go  # Antrean rekonsiliasi, assign kode tetap
│   │   ├── handlers_burst.go       # Modul 9 UI, calc, preset, journal, apply
│   │   ├── handlers_debug.go       # Simulator + API tester
│   │   ├── handlers_nodara.go      # Modul 11 halaman, snapshot, SSE, titik, assign, kanal
│   │   └── handlers_internal.go    # Cron endpoint, notification listener
│   ├── web/
│   │   ├── templates/              # Daftar file Bab 15
│   │   ├── static/                 # css/style.css, js/app.js, js/wifi.js, js/burst.js,
│   │   │                           # js/api-tester.js, js/nodara-map.js, js/nodara-topology.js,
│   │   │                           # js/vendor/leaflet.js, css/vendor/leaflet.css, assets/rnet.png, img/logo.png
│   │   └── render.go               # FuncMap: rupiah, tanggal, tanggalWaktu, csrfField, poster
│   ├── session/
│   │   └── session.go              # Store tabel sessions, cookie, token hash
│   └── support/
│       ├── crypto.go               # AES-256-GCM format Bab 16, HMAC helper
│       ├── password.go             # bcrypt cost 12
│       ├── timeutil.go             # Asia/Jakarta, format tanggal Indonesia
│       └── httputil.go             # IP klien, CIDR tepercaya, raw body, header, MAC
├── docker/
│   ├── Dockerfile                  # Multi-stage: build Go, runtime scratch
│   ├── Dockerfile.alpine           # Varian debug, binary sama
│   └── zerotier/
│       ├── Dockerfile              # zerotier-one resmi + iproute2 + iptables, amd64
│       └── entrypoint.sh           # Join network, tunggu TUN, aturan DNAT idempotent
├── deploy/
│   ├── mikrotik/                   # Contoh .rsc x86 §17.6 dan §17.8, tanpa secret
│   └── tailscale/                  # serve.json + serve-mikrotik.json §17.7
├── docker-compose.yml              # 2 service produksi: billas, billas-cloudflared
├── docker-compose.test.yml         # Tailscale Funnel dan ZeroTier test, profile terpisah
├── .env.example                    # Bab 10
├── go.mod / go.sum                 # Versi Go dan dependensi dipin
├── .github/workflows/build-push.yml  # Native amd64 saja, tanpa QEMU
└── README.md                       # Quickstart, deploy, backup, SOP BRImerchant, remote
```

Aturan struktur: `internal/domain` tidak mengimpor `internal/httpapi`. `internal/burst` tidak mengimpor apa pun dari repo ini selain stdlib. `internal/nodara` fungsi murni tidak mengimpor domain, store, atau HTTP. Handler tipis, logika di domain. Store tidak tahu HTTP. Gateway tidak tahu template. Pelanggaran arah impor adalah bug arsitektur.

Tidak ada folder contoh YAML app di repo. Jika suatu hari YAML app dipertimbangkan lagi, itu perancangan versi baru, bukan folder yang disiapkan diam-diam di versi ini.

---

## 10. Environment Variables v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): seluruh env NODARA_* dimuat + divalidasi boot (interval < 3 dtk ditolak, persen merah/massal dijaga, koordinat dijaga), terdokumentasi di .env.example.

Prinsip: 1 file `.env` untuk app, token tunnel dan env sidecar dibaca compose atau env list container dari file yang sama. Env tidak dikenal diabaikan. Env dikenal tapi nilai invalid adalah error boot dengan pesan menyebut nama env, bukan panic tanpa konteks.

```text
# ── Core ─────────────────────────────────────────
APP_ENV=production
APP_DEBUG=false
APP_URL=https://billing.example.id
TZ=Asia/Jakarta
LOG_LEVEL=info
LOG_FORMAT=text
DB_PATH=/data/billas.db
APP_LISTEN_PORT=8080
HTTP_READ_TIMEOUT=15s
HTTP_WRITE_TIMEOUT=30s
HTTP_IDLE_TIMEOUT=60s
AUTO_MIGRATE=0
WORKER_ENABLED=true

# ── Mode produk ──────────────────────────────────
HOTSPOT_ENABLED=true
PPPOE_ENABLED=true

# ── Modul 2 ──────────────────────────────────────
FEATURE_PERSISTENT_ACCOUNT=false

# ── Modul 4 ──────────────────────────────────────
FEATURE_PPPOE_QRIS_UNIQUE=true
PPPOE_QRIS_UNIQUE_AUTO_CREATE=true
PPPOE_QRIS_UNIQUE_PROVIDERS=midtrans,xendit,duitku
PPPOE_SERVICE_GUARANTEE_DAYS=0

# ── Modul 5 ──────────────────────────────────────
FEATURE_WIFI_CAPTIVE_PORTAL=true
WIFI_SSID=RTRWNET
WIFI_ALLOWED_SSIDS=RTRWNET
WIFI_BRAND_NAME=RTRWNET
WIFI_LOGO_URL=
WIFI_TERMS_URL=
WIFI_SESSION_TOKEN_TTL=1800
WIFI_PASSWORD_LENGTH=8
WIFI_MAX_PENDING_ORDERS_PER_MAC=2
WIFI_RATE_LIMIT_CREATE_PER_IP=5
WIFI_RATE_LIMIT_CREATE_PER_MAC=3

# ── Modul 6, default OFF ─────────────────────────
FEATURE_WEBHOOK_SIMULATOR=false
WEBHOOK_SIMULATOR_MODE=sign
WEBHOOK_SIMULATOR_ALLOW_IN_PRODUCTION=false

# ── Modul 7, default OFF ─────────────────────────
FEATURE_API_TESTER=false
API_TESTER_MODE=sandbox
API_TESTER_ALLOW_PRODUCTION_REQUESTS=false
API_TESTER_TIMEOUT_SECONDS=10
API_TESTER_MAX_BODY_BYTES=65536
API_TESTER_RATE_LIMIT_PER_MIN=20
API_TESTER_ALLOWED_METHODS=GET,POST,DELETE

# ── Modul 9 BurstCalc ────────────────────────────
FEATURE_BURSTCALC=true
FEATURE_BURST_APPLY=false
BURST_APPLY_TRUSTED_CIDRS=192.168.88.0/24,10.99.0.2/32,172.29.18.5/32
BURST_MAX_BODY_BYTES=16384
BURST_TARGET_CACHE_SECONDS=30
BURST_RATE_LIMIT_CALC_PER_MIN=120
BURST_RATE_LIMIT_APPLY_PER_MIN=10

# ── Modul 10 Remote admin ────────────────────────
FEATURE_ZEROTIER_REMOTE_TEST=false
ADMIN_LAN_URL=http://192.168.88.1:8081
ADMIN_WIREGUARD_URL=http://10.99.0.1:8081
ADMIN_ZEROTIER_URL=

# ── Modul 11 Nodara ──────────────────────────────
FEATURE_NODARA=true
FEATURE_NODARA_NOTIFY=false
FEATURE_NODARA_OLT=false
NODARA_POLL_ACTIVE_SECONDS=5
NODARA_POLL_SECRET_SECONDS=300
NODARA_POLL_TIMEOUT_SECONDS=4
NODARA_RED_MIN_CUSTOMERS=3
NODARA_RED_OFFLINE_PERCENT=75
NODARA_RED_BURST_SECONDS=60
NODARA_RED_HOLD_SECONDS=30
NODARA_MASS_OUTAGE_PERCENT=80
NODARA_NOTIFY_COOLDOWN_SECONDS=900
NODARA_WILAYAH_RADIUS_METERS=300
NODARA_SUFFIX_RADIUS_METERS=30
NODARA_CENTER_LAT=-5.45
NODARA_CENTER_LNG=105.27
NODARA_CENTER_ZOOM=13
NODARA_TILE_URL=https://tile.openstreetmap.org/{z}/{x}/{y}.png
NODARA_TILE_ATTRIBUTION=© OpenStreetMap contributors
NODARA_TILE_SATELLITE_URL=https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}
NODARA_TILE_SATELLITE_ATTRIBUTION=Esri, Maxar, Earthstar Geographics
NODARA_GEOCODER=nominatim
NODARA_GEOCODER_URL=https://nominatim.openstreetmap.org
NODARA_GEOCODER_USER_AGENT=Billas-Nodara/1.2 (admin@example.id)
NODARA_EVENT_RETENTION_DAYS=180
# Secret kanal notifikasi: nama env yang dirujuk secret_ref kanal.
# Kanal tidak menyimpan secret di database.
NODARA_SECRET_TELEGRAM=
NODARA_SECRET_WEBHOOK=
NODARA_SECRET_SMTP=
NODARA_SECRET_WHATSAPP=
NODARA_SECRET_NTFY=
# Community SNMP OLT tidak ditulis di database, dirujuk secret_ref sumber OLT.
NODARA_SECRET_OLT_SNMP=

# ── Cron ─────────────────────────────────────────
CRON_ENABLED=true
CRON_TOKEN=
CRON_HMAC_ENABLED=false
CRON_TICKER_ENABLED=false
CRON_INTERVAL_INVOICES=86400
CRON_INTERVAL_ISOLIR=86400
CRON_INTERVAL_VOUCHERS=300
CRON_INTERVAL_ORDER_EXPIRE=900
CRON_INTERVAL_INVOICE_EXPIRE=900
CRON_INTERVAL_BACKUP=86400
CRON_INTERVAL_LOGS=86400
CRON_INTERVAL_CAPTIVE_SESSIONS=900
CRON_INTERVAL_NODARA_CLEANUP=86400
CRON_GRACE_ISOLIR_DAYS=3

# ── Retry ────────────────────────────────────────
RETRY_INTERVAL=60
RETRY_MAX_ATTEMPTS=10
RETRY_BACKOFF_BASE=60

# ── MikroTik default ─────────────────────────────
MIKROTIK_HOST=172.29.18.1
MIKROTIK_PORT=8728
MIKROTIK_USER=billing-api
MIKROTIK_PASS=
MIKROTIK_TLS=false

# ── Routing gateway ──────────────────────────────
PAYMENT_DEFAULT_GATEWAY=tripay
PAYMENT_FALLBACK_CHAIN=tripay,midtrans,xendit,duitku,qris_static
PAYMENT_PERSISTENT_PROVIDERS=midtrans,xendit,duitku

# ── Tripay / Midtrans / Xendit / Duitku ──────────
TRIPAY_MODE=sandbox
TRIPAY_API_KEY=
TRIPAY_PRIVATE_KEY=
TRIPAY_MERCHANT_CODE=
MIDTRANS_MODE=sandbox
MIDTRANS_SERVER_KEY=
MIDTRANS_CLIENT_KEY=
MIDTRANS_SIGNATURE_SECRET_KEY=
XENDIT_MODE=sandbox
XENDIT_SECRET_KEY=
XENDIT_WEBHOOK_TOKEN=
DUITKU_MODE=sandbox
DUITKU_MERCHANT_CODE=
DUITKU_API_KEY=

# ── QRIS statis + Modul 8 ────────────────────────
QRIS_STATIC_ENABLED=true
QRIS_STATIC_PAYLOAD=
QRIS_STATIC_UNIQUE_CODE=true
FEATURE_QRIS_DYNAMIC_POSTER=true
QRIS_DYNAMIC_POSTER_BRAND=R.NET WIFI
QRIS_DYNAMIC_POSTER_SHOW_NMID=true
QRIS_DYNAMIC_POSTER_SHOW_BASE=true
QRIS_DYNAMIC_POSTER_SHOW_UNIQUE=true
QRIS_DYNAMIC_POSTER_LOGO=/assets/rnet.png
QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION=true
QRIS_FIXED_CODE_ENABLED=true
QRIS_FIXED_CODE_MIN=1
QRIS_FIXED_CODE_MAX=999
QRIS_FIXED_CODE_QUARANTINE_DAYS=90
QRIS_CLAIM_ENABLED=true
FEATURE_QRIS_NOTIFICATION_LISTENER=false
QRIS_NOTIFICATION_HMAC_SECRET=

# ── Security ─────────────────────────────────────
ENCRYPTION_KEY=
SESSION_SECRET=

# ── Ingress dan sidecar, tidak dibaca app ────────
CLOUDFLARE_TUNNEL_TOKEN=
# Testing saja §17.7, hanya container Tailscale
TS_AUTHKEY=
# Remote test saja §17.8, hanya container ZeroTier
ZT_NETWORK_ID=
ZT_ALLOWED_MEMBER_IP=
ZT_FORWARD_WINBOX=false

# ── Runtime Go ───────────────────────────────────
# Nilai MikroTik x86 §0.5. Di Docker dev boleh GOMAXPROCS dikosongkan.
GOMEMLIMIT=96MiB
GOMAXPROCS=2
GOGC=100
```

Aturan `config.Validate()`:

- `APP_ENV` hanya `production`, `staging`, atau `development`. `APP_DEBUG=true` di production membuat boot gagal.
- `ENCRYPTION_KEY` wajib base64 yang ter-decode tepat 32 byte. `SESSION_SECRET` dan `CRON_TOKEN` wajib minimal 32 karakter di production.
- Modul 5 ON mewajibkan `WIFI_SSID` tidak kosong, `WIFI_ALLOWED_SSIDS` memuat `WIFI_SSID`, dan minimal 1 gateway QRIS terkonfigurasi.
- Modul 4 ON mewajibkan minimal 1 provider di `PPPOE_QRIS_UNIQUE_PROVIDERS` terkonfigurasi.
- `FEATURE_PERSISTENT_ACCOUNT=true` mewajibkan minimal 1 provider di `PAYMENT_PERSISTENT_PROVIDERS` terkonfigurasi.
- Modul 6 ON di production tanpa izin eksplisit: boot gagal. Mode harus `sign` atau `bypass`. Mode `sign` mewajibkan minimal 1 secret gateway.
- Modul 7 ON di production tanpa izin eksplisit: boot gagal. Mode harus `sandbox` atau `production`. Method whitelist subset dari GET, POST, DELETE. Timeout 1-60 detik. Body cap 1-1048576 byte.
- `FEATURE_BURST_APPLY=true` mewajibkan `FEATURE_BURSTCALC=true` dan `BURST_APPLY_TRUSTED_CIDRS` tidak kosong dan semua entri CIDR valid. CIDR `0.0.0.0/0` atau `::/0` di daftar tepercaya membuat boot gagal, karena itu sama dengan mematikan pagar apply.
- `FEATURE_ZEROTIER_REMOTE_TEST=true` tidak mewajibkan app bisa menjangkau ZeroTier. Flag ini hanya mengendalikan tampilan bagian Remote dan label remote test di UI. Boot tidak boleh gagal hanya karena sidecar test mati.
- Payload QRIS kosong atau invalid: boot tetap lulus, `/ready` tidak sehat untuk `qris_static`, pembuatan QR gagal dengan pesan jelas. Ini fail-safe, bukan fail-boot. Jika `QRIS_DYNAMIC_REQUIRE_PAYLOAD_IN_PRODUCTION=true` dan `QRIS_STATIC_ENABLED=true` di production, payload kosong membuat `/ready` gagal dan admin dashboard menampilkan peringatan merah.
- Notification listener ON mewajibkan `QRIS_NOTIFICATION_HMAC_SECRET` minimal 32 karakter, jika tidak boot gagal.
- `FEATURE_NODARA_NOTIFY=true` mewajibkan `FEATURE_NODARA=true`. Kanal aktif yang `secret_ref`-nya menunjuk env kosong tidak menggagalkan boot, tetapi kanal itu ditandai tidak sehat di UI dan outbox-nya tidak dikirim sampai env diisi. `secret_ref` hanya boleh nama env berawalan `NODARA_SECRET_`.
- `FEATURE_NODARA_OLT=true` mewajibkan `FEATURE_NODARA=true`. Sumber OLT SNMP aktif tanpa host atau tanpa community di env ditandai tidak sehat, bukan boot gagal, supaya billing dan status PPPoE tetap jalan.
- Interval polling Nodara di bawah 3 detik ditolak boot. `NODARA_RED_OFFLINE_PERCENT` hanya 50-100, `NODARA_MASS_OUTAGE_PERCENT` hanya 50-100 dan wajib lebih besar dari persen merah. Koordinat tengah peta wajib latitude -90 sampai 90 dan longitude -180 sampai 180.
- `NODARA_GEOCODER=nominatim` mewajibkan `NODARA_GEOCODER_USER_AGENT` terisi dengan kontak operator. Geocoder `manual` dan `none` tidak melakukan request keluar.
- `QRIS_FIXED_CODE_ENABLED=false` tidak boleh membuat invoice PPPoE diam-diam kembali ke kode acak. Invoice PPPoE tanpa kode tetap wajib menampilkan peringatan admin dan payable sama dengan base hanya jika admin menyetujui di settings.
- Provider di fallback chain yang tidak dikenal adalah error boot. Provider dikenal tapi secret kosong dilewati saat pemilihan gateway dan dicatat di `/ready` sebagai tidak terkonfigurasi.
- `MIDTRANS_SIGNATURE_SECRET_KEY` kosong berarti verifikasi notifikasi Midtrans memakai `MIDTRANS_SERVER_KEY`. Jika keduanya terisi dan berbeda, yang dipakai adalah signature secret key.

Perilaku env yang tidak boleh ditebak:

- `HOTSPOT_ENABLED` dan `PPPOE_ENABLED`: minimal 1 wajib `true`. Nilai `false` menyembunyikan menu dan route publik modul itu dengan 403, data admin lama tetap bisa dilihat. Modul 5 butuh `HOTSPOT_ENABLED=true`, Modul 2, 3, 4, dan 8 butuh `PPPOE_ENABLED=true`. Modul 9 tidak bergantung keduanya, karena Simple Queue tetap berguna saat salah satu mode mati.
- `PPPOE_QRIS_UNIQUE_AUTO_CREATE=true`: QRIS unik dibuat otomatis saat customer PPPoE baru dibuat dan saat customer lama pertama kali membuka portal, idempotent. Nilai `false` berarti hanya admin yang membuat dari tombol customer.
- `PAYMENT_DEFAULT_GATEWAY` adalah gateway pertama yang dicoba. `PAYMENT_FALLBACK_CHAIN` adalah urutan lengkap sesudahnya. Default gateway wajib ada di fallback chain. Pilihan gateway eksplisit dari pelanggan tidak fallback diam-diam ke gateway lain jika gagal.
- `QRIS_STATIC_UNIQUE_CODE=false`: order sekali memakai payable sama dengan base. Hanya boleh jika admin sadar risiko tabrakan nominal, dan cek tabrakan payable aktif tetap jalan.
- `WIFI_LOGO_URL` dan `WIFI_TERMS_URL` opsional. Kosong berarti logo teks brand dan tautan syarat tidak tampil. URL wajib https jika terisi.
- `WIFI_PASSWORD_LENGTH` 8-16, default 8. Password voucher hotspot biasa tetap 8 karakter.
- `CRON_ENABLED=false`: endpoint cron menjawab 403 dan ticker tidak jalan. Task cron tidak jalan sama sekali, dashboard menampilkan peringatan.
- `MIKROTIK_HOST=172.29.18.1` di contoh env adalah alamat gateway bridge container saat Billas jalan di dalam MikroTik x86 yang sama §17.6.4. Di Docker di luar router, nilai ini wajib diganti IP router nyata. `MIKROTIK_HOST`, `MIKROTIK_PORT`, `MIKROTIK_USER`, `MIKROTIK_PASS`, `MIKROTIK_TLS` adalah bootstrap router default: jika tabel `routers` kosong dan `MIKROTIK_PASS` terisi, boot pertama membuat 1 router default dengan password terenkripsi. Jika tabel sudah berisi, env ini diabaikan dan router dikelola dari admin.
- `BURST_APPLY_TRUSTED_CIDRS` contoh memuat LAN admin, HP WireGuard, dan IP container ZeroTier. Entri container ZeroTier ada karena sesudah DNAT dan masquerade di container itu, alamat sumber yang dilihat Billas adalah `172.29.18.5`. Konsekuensinya pagar CIDR untuk jalur ZeroTier sekuat pagar di dalam container ZeroTier dan flow rules network-nya §17.8.4, bukan sekuat identitas member per HP. Itu alasan tambahan apply lewat ZeroTier tetap berstatus test.
- `ZT_NETWORK_ID`, `ZT_ALLOWED_MEMBER_IP`, dan `ZT_FORWARD_WINBOX` hanya dibaca entrypoint container ZeroTier. App tidak pernah membaca dan tidak pernah menampilkan nilainya.
- `FEATURE_NODARA=false`: poller, SSE, dispatcher, dan provider OLT berhenti, route Modul 11 menjawab 403, data titik dan node lama tetap tersimpan dan terbaca kembali saat dinyalakan. Billing tidak berubah.
- Kredensial polling Nodara tidak punya env sendiri. Ia hidup di tabel `routers` terenkripsi seperti kredensial billing, supaya router kedua tidak butuh env baru.
- `LOG_LEVEL` hanya `debug`, `info`, `warn`, `error`. Mode provider `*_MODE` hanya `sandbox` atau `production`.

`GOMEMLIMIT` dan `GOMAXPROCS` dibaca runtime Go, bukan `config.Validate()`. Keduanya tetap kontrak deploy: contoh env, Compose, dan env list MikroTik wajib memuat angka yang sama dengan §0.5.

Settings database menang untuk feature flag yang ditoggle dari Admin Pengaturan. Urutannya: nilai settings `features.*` jika ada, jika tidak ada nilai env. Mengubah env dan settings ke nilai berlawanan tanpa menyamakan keduanya adalah kesalahan operasional yang wajib terlihat di halaman settings sebagai peringatan beda nilai. Pengecualian: `FEATURE_BURST_APPLY` tidak bisa dinyalakan dari settings saja jika env-nya `false`, settings hanya boleh mematikannya. `FEATURE_NODARA_NOTIFY` dan `FEATURE_NODARA_OLT` mengikuti pola yang sama: settings hanya boleh mematikan, menyalakan wajib lewat env dan restart, karena keduanya membuka koneksi keluar ke kanal dan OLT. Menyalakan apply wajib mengubah env dan restart, supaya tidak ada klik UI yang diam-diam membuka jalur tulis ke router.

Daftar settings key resmi ada di §11.6.

---

## 11. Skema Database v1.2 (Lengkap)

> **Status implementasi v1.2.0:** SELESAI (kode): 33 tabel persis §11.2, referensi maju customers.odp_id tertest, migrate idempotent v1→v3 + seed, user_version=3.

### 11.1 Konvensi tipe data

- Uang INTEGER rupiah, tidak pernah float, tidak pernah sen.
- Tanggal bisnis TEXT `YYYY-MM-DD`, timestamp TEXT `YYYY-MM-DD HH:MM:SS` Asia/Jakarta.
- Boolean INTEGER 0 atau 1 dengan `CHECK`.
- Password admin dan portal hash bcrypt, password router dan voucher aktif terenkripsi AES-256-GCM format Bab 16.
- JSON kecil boleh TEXT, misalnya input burst preset, selama divalidasi schema di domain sebelum simpan dan sesudah baca.
- Koordinat Nodara REAL latitude dan longitude WGS84, NULL berarti belum dimentitik, bukan 0,0. Status online boolean INTEGER. Daya optik REAL dBm. Semua timestamp Nodara mengikuti konvensi Asia/Jakarta yang sama, tidak ada format UTC kedua di database yang sama.
- Semua tabel bisnis punya `created_at` dan `updated_at`, kecuali tabel log dan antrean yang cukup `created_at`.

### 11.2 DDL 33 tabel

```sql
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_by INTEGER REFERENCES users(id),
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  display_name TEXT NOT NULL DEFAULT '',
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'admin' CHECK (role IN ('admin','viewer')),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_login_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS routers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  host TEXT NOT NULL,
  api_port INTEGER NOT NULL DEFAULT 8728 CHECK (api_port BETWEEN 1 AND 65535),
  api_username TEXT NOT NULL,
  api_password_encrypted TEXT NOT NULL,
  use_tls INTEGER NOT NULL DEFAULT 0 CHECK (use_tls IN (0,1)),
  tls_insecure INTEGER NOT NULL DEFAULT 0 CHECK (tls_insecure IN (0,1)),
  tls_pin_sha256 TEXT,
  is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  monitor_enabled INTEGER NOT NULL DEFAULT 1 CHECK (monitor_enabled IN (0,1)),
  monitor_username TEXT NOT NULL DEFAULT '',
  monitor_password_encrypted TEXT,
  last_poll_at TEXT,
  last_poll_ok_at TEXT,
  last_poll_error TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_routers_one_default
  ON routers(is_default) WHERE is_default = 1;
CREATE TABLE IF NOT EXISTS packages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  service_type TEXT NOT NULL CHECK (service_type IN ('hotspot','pppoe')),
  price_idr INTEGER NOT NULL CHECK (price_idr > 0),
  duration_days INTEGER CHECK (duration_days IS NULL OR duration_days > 0),
  billing_period_months INTEGER CHECK (billing_period_months IS NULL OR billing_period_months > 0),
  profile_name TEXT NOT NULL DEFAULT '',
  rate_limit TEXT NOT NULL DEFAULT '',
  available_on_captive INTEGER NOT NULL DEFAULT 0 CHECK (available_on_captive IN (0,1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  description TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (
    (service_type = 'hotspot' AND duration_days IS NOT NULL) OR
    (service_type = 'pppoe' AND billing_period_months IS NOT NULL)
  )
);
CREATE TABLE IF NOT EXISTS customers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_code TEXT NOT NULL UNIQUE,
  full_name TEXT NOT NULL,
  phone TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  pppoe_username TEXT UNIQUE,
  pppoe_password_encrypted TEXT,
  portal_password_hash TEXT,
  package_id INTEGER REFERENCES packages(id),
  router_id INTEGER REFERENCES routers(id),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','isolated','stopped')),
  billing_anchor_day INTEGER CHECK (billing_anchor_day BETWEEN 1 AND 31),
  paid_until TEXT,
  service_guaranteed_until TEXT,
  balance_idr INTEGER NOT NULL DEFAULT 0 CHECK (balance_idr >= 0),
  odp_id INTEGER REFERENCES nodara_nodes(id),
  wilayah TEXT NOT NULL DEFAULT '',
  wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1)),
  suffix TEXT NOT NULL DEFAULT '',
  alamat_auto TEXT NOT NULL DEFAULT '',
  latitude REAL CHECK (latitude IS NULL OR latitude BETWEEN -90 AND 90),
  longitude REAL CHECK (longitude IS NULL OR longitude BETWEEN -180 AND 180),
  point_updated_at TEXT,
  point_updated_by INTEGER REFERENCES users(id),
  monitor_enabled INTEGER NOT NULL DEFAULT 1 CHECK (monitor_enabled IN (0,1)),
  ikut_hitung INTEGER NOT NULL DEFAULT 1 CHECK (ikut_hitung IN (0,1)),
  secret_present INTEGER NOT NULL DEFAULT 0 CHECK (secret_present IN (0,1)),
  secret_disabled INTEGER NOT NULL DEFAULT 0 CHECK (secret_disabled IN (0,1)),
  secret_profile TEXT NOT NULL DEFAULT '',
  secret_comment TEXT NOT NULL DEFAULT '',
  secret_last_seen_at TEXT,
  online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1)),
  last_ip TEXT NOT NULL DEFAULT '',
  last_caller_id TEXT NOT NULL DEFAULT '',
  last_online_at TEXT,
  last_offline_at TEXT,
  last_seen_at TEXT,
  onu_serial TEXT NOT NULL DEFAULT '',
  onu_mac TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  stopped_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_customers_status_paid_until
  ON customers(status, paid_until);
CREATE INDEX IF NOT EXISTS idx_customers_odp ON customers(odp_id, online);
CREATE INDEX IF NOT EXISTS idx_customers_wilayah ON customers(wilayah);
CREATE UNIQUE INDEX IF NOT EXISTS idx_customers_onu_serial
  ON customers(onu_serial) WHERE onu_serial <> '';
CREATE TABLE IF NOT EXISTS invoices (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  invoice_number TEXT NOT NULL UNIQUE,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  package_id INTEGER REFERENCES packages(id),
  period_start TEXT NOT NULL,
  period_end TEXT NOT NULL,
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  unique_code INTEGER NOT NULL DEFAULT 0 CHECK (unique_code >= 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  paid_amount INTEGER NOT NULL DEFAULT 0 CHECK (paid_amount >= 0),
  status TEXT NOT NULL DEFAULT 'unpaid'
    CHECK (status IN ('unpaid','paid','expired','cancelled')),
  qr_string TEXT,
  due_at TEXT,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_invoices_customer_status
  ON invoices(customer_id, status, period_start);
CREATE TABLE IF NOT EXISTS orders (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  public_token TEXT NOT NULL UNIQUE,
  source TEXT NOT NULL DEFAULT 'hotspot'
    CHECK (source IN ('hotspot','captive_portal','pppoe')),
  package_id INTEGER REFERENCES packages(id),
  customer_id INTEGER REFERENCES customers(id),
  invoice_id INTEGER REFERENCES invoices(id),
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  unique_code INTEGER NOT NULL DEFAULT 0 CHECK (unique_code >= 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','paid','expired','cancelled','failed')),
  expires_at TEXT,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS vouchers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  order_id INTEGER NOT NULL UNIQUE REFERENCES orders(id),
  username TEXT NOT NULL UNIQUE,
  password_encrypted TEXT NOT NULL,
  profile_name TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT 'hotspot'
    CHECK (source IN ('hotspot','captive_portal','manual')),
  expires_at TEXT NOT NULL,
  revoked_at TEXT,
  password_shown_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS customer_payment_accounts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  provider TEXT NOT NULL,
  account_ref TEXT NOT NULL DEFAULT '',
  qris_unique_ref TEXT,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (customer_id, provider)
);
CREATE TABLE IF NOT EXISTS payment_transactions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  merchant_ref TEXT NOT NULL UNIQUE,
  provider_ref TEXT NOT NULL DEFAULT '',
  order_id INTEGER REFERENCES orders(id),
  invoice_id INTEGER REFERENCES invoices(id),
  customer_id INTEGER REFERENCES customers(id),
  amount INTEGER NOT NULL CHECK (amount > 0),
  paid_amount INTEGER,
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','paid','expired','failed','mismatch','unmatched')),
  payment_url TEXT,
  qr_string TEXT,
  expires_at TEXT,
  paid_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS webhook_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  event_key TEXT NOT NULL,
  merchant_ref TEXT NOT NULL DEFAULT '',
  amount INTEGER,
  status TEXT NOT NULL DEFAULT 'received'
    CHECK (status IN ('received','processed','duplicate','mismatch','unmatched','simulated')),
  raw_body_hash TEXT NOT NULL,
  processed_at TEXT,
  created_at TEXT NOT NULL,
  UNIQUE (provider, event_key)
);
CREATE TABLE IF NOT EXISTS captive_portal_sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER REFERENCES routers(id),
  ssid TEXT NOT NULL,
  client_ip TEXT NOT NULL DEFAULT '',
  client_mac TEXT NOT NULL DEFAULT '',
  session_token_hash TEXT NOT NULL UNIQUE,
  order_id INTEGER REFERENCES orders(id),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','ordered','paid','expired')),
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS customer_qris_codes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER NOT NULL REFERENCES customers(id),
  fixed_code INTEGER NOT NULL CHECK (fixed_code BETWEEN 1 AND 999),
  base_amount INTEGER NOT NULL CHECK (base_amount > 0),
  payable_amount INTEGER NOT NULL CHECK (payable_amount > 0),
  status TEXT NOT NULL DEFAULT 'active'
    CHECK (status IN ('active','quarantine','released')),
  quarantine_until TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_qris_codes_active_payable
  ON customer_qris_codes(payable_amount) WHERE status = 'active';
CREATE TABLE IF NOT EXISTS manual_qris_payments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  customer_id INTEGER REFERENCES customers(id),
  invoice_id INTEGER REFERENCES invoices(id),
  amount INTEGER NOT NULL CHECK (amount > 0),
  paid_at TEXT,
  reference TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'claim'
    CHECK (status IN ('claim','confirmed','rejected','unmatched')),
  confirmed_by INTEGER REFERENCES users(id),
  confirmed_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS simulator_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('sign','bypass')),
  target_ref TEXT NOT NULL DEFAULT '',
  signature_masked TEXT NOT NULL DEFAULT '',
  result TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS api_tester_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  provider TEXT NOT NULL,
  method TEXT NOT NULL,
  path TEXT NOT NULL,
  status_code INTEGER,
  request_masked TEXT NOT NULL DEFAULT '',
  response_masked TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS burst_presets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  package_id INTEGER REFERENCES packages(id),
  name TEXT NOT NULL,
  name_key TEXT NOT NULL,
  input_json TEXT NOT NULL,
  rate_limit TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE (admin_user_id, name_key)
);
CREATE TABLE IF NOT EXISTS burst_journal (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  admin_user_id INTEGER NOT NULL REFERENCES users(id),
  router_id INTEGER REFERENCES routers(id),
  kind TEXT NOT NULL CHECK (kind IN ('calc','apply','restore')),
  target_kind TEXT CHECK (target_kind IN ('ppp_profile','hotspot_profile','simple_queue')),
  target_name TEXT NOT NULL DEFAULT '',
  target_id TEXT NOT NULL DEFAULT '',
  input_json TEXT NOT NULL DEFAULT '{}',
  old_value TEXT NOT NULL DEFAULT '',
  new_value TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'ok'
    CHECK (status IN ('ok','failed','conflict')),
  client_request_id TEXT,
  message TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_burst_journal_client_request
  ON burst_journal(client_request_id) WHERE client_request_id IS NOT NULL;
CREATE TABLE IF NOT EXISTS retry_queue (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_type TEXT NOT NULL,
  router_id INTEGER REFERENCES routers(id),
  payload_json TEXT NOT NULL DEFAULT '{}',
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','running','done','dead')),
  attempts INTEGER NOT NULL DEFAULT 0,
  next_run_at TEXT NOT NULL,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_retry_due ON retry_queue(status, next_run_at);
CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  token_hash TEXT NOT NULL UNIQUE,
  user_type TEXT NOT NULL CHECK (user_type IN ('admin','viewer','customer')),
  user_id INTEGER NOT NULL,
  csrf_hash TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS rate_limits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  bucket_key TEXT NOT NULL,
  window_start TEXT NOT NULL,
  count INTEGER NOT NULL DEFAULT 0,
  UNIQUE (bucket_key, window_start)
);
CREATE TABLE IF NOT EXISTS job_state (
  task_name TEXT PRIMARY KEY,
  last_started_at TEXT,
  last_finished_at TEXT,
  last_status TEXT NOT NULL DEFAULT 'never',
  next_run_at TEXT
);
CREATE TABLE IF NOT EXISTS audit_trail (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  actor_type TEXT NOT NULL CHECK (actor_type IN ('admin','customer','system','provider')),
  actor_id INTEGER,
  action TEXT NOT NULL,
  entity TEXT NOT NULL DEFAULT '',
  entity_id TEXT NOT NULL DEFAULT '',
  detail_json TEXT NOT NULL DEFAULT '{}',
  ip_address TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_action_created
  ON audit_trail(action, created_at);
CREATE TABLE IF NOT EXISTS nodara_nodes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  parent_id INTEGER REFERENCES nodara_nodes(id),
  type TEXT NOT NULL CHECK (type IN ('olt','pon','odc','odp')),
  kode TEXT NOT NULL DEFAULT '',
  display_code TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL,
  wilayah TEXT NOT NULL DEFAULT '',
  wilayah_manual INTEGER NOT NULL DEFAULT 0 CHECK (wilayah_manual IN (0,1)),
  suffix TEXT NOT NULL DEFAULT '',
  alamat_auto TEXT NOT NULL DEFAULT '',
  latitude REAL CHECK (latitude IS NULL OR latitude BETWEEN -90 AND 90),
  longitude REAL CHECK (longitude IS NULL OR longitude BETWEEN -180 AND 180),
  point_updated_at TEXT,
  point_updated_by INTEGER REFERENCES users(id),
  kapasitas_port INTEGER CHECK (kapasitas_port IS NULL OR kapasitas_port > 0),
  status TEXT NOT NULL DEFAULT 'abu'
    CHECK (status IN ('hijau','kuning','kuning_tua','merah','abu')),
  status_since TEXT,
  eligible_count INTEGER NOT NULL DEFAULT 0,
  online_count INTEGER NOT NULL DEFAULT 0,
  offline_count INTEGER NOT NULL DEFAULT 0,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_nodara_nodes_display_code
  ON nodara_nodes(router_id, type, display_code) WHERE display_code <> '';
CREATE INDEX IF NOT EXISTS idx_nodara_nodes_parent ON nodara_nodes(parent_id);
CREATE INDEX IF NOT EXISTS idx_nodara_nodes_status ON nodara_nodes(status);
CREATE TABLE IF NOT EXISTS nodara_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER REFERENCES routers(id),
  node_id INTEGER REFERENCES nodara_nodes(id),
  customer_id INTEGER REFERENCES customers(id),
  type TEXT NOT NULL,
  severity TEXT NOT NULL DEFAULT 'info'
    CHECK (severity IN ('info','warning','critical')),
  title TEXT NOT NULL,
  detail TEXT NOT NULL DEFAULT '',
  detail_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_nodara_events_created ON nodara_events(created_at);
CREATE INDEX IF NOT EXISTS idx_nodara_events_node ON nodara_events(node_id, created_at);
CREATE TABLE IF NOT EXISTS nodara_discovered_secrets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER NOT NULL REFERENCES routers(id),
  pppoe_username TEXT NOT NULL,
  secret_profile TEXT NOT NULL DEFAULT '',
  secret_disabled INTEGER NOT NULL DEFAULT 0 CHECK (secret_disabled IN (0,1)),
  secret_comment TEXT NOT NULL DEFAULT '',
  online INTEGER NOT NULL DEFAULT 0 CHECK (online IN (0,1)),
  last_ip TEXT NOT NULL DEFAULT '',
  last_caller_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'baru'
    CHECK (status IN ('baru','terhubung','diabaikan')),
  customer_id INTEGER REFERENCES customers(id),
  first_seen_at TEXT NOT NULL,
  last_seen_at TEXT NOT NULL,
  resolved_at TEXT,
  resolved_by INTEGER REFERENCES users(id),
  UNIQUE (router_id, pppoe_username)
);
CREATE TABLE IF NOT EXISTS nodara_olt_sources (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  router_id INTEGER REFERENCES routers(id),
  node_id INTEGER REFERENCES nodara_nodes(id),
  name TEXT NOT NULL,
  provider TEXT NOT NULL DEFAULT 'none'
    CHECK (provider IN ('none','snmp','file-import')),
  vendor_profile TEXT NOT NULL DEFAULT '',
  host TEXT NOT NULL DEFAULT '',
  port INTEGER NOT NULL DEFAULT 161 CHECK (port BETWEEN 1 AND 65535),
  secret_ref TEXT NOT NULL DEFAULT '',
  config_json TEXT NOT NULL DEFAULT '{}',
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
  last_sync_at TEXT,
  last_sync_ok_at TEXT,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS nodara_onu_status (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_id INTEGER NOT NULL REFERENCES nodara_olt_sources(id),
  node_id INTEGER REFERENCES nodara_nodes(id),
  customer_id INTEGER REFERENCES customers(id),
  onu_key TEXT NOT NULL,
  pon_label TEXT NOT NULL DEFAULT '',
  serial TEXT NOT NULL DEFAULT '',
  mac TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'unknown'
    CHECK (status IN ('online','offline','los','dying_gasp','unknown')),
  rx_dbm REAL,
  tx_dbm REAL,
  last_change_at TEXT,
  last_seen_at TEXT NOT NULL,
  UNIQUE (source_id, onu_key)
);
CREATE INDEX IF NOT EXISTS idx_nodara_onu_customer ON nodara_onu_status(customer_id);
CREATE TABLE IF NOT EXISTS nodara_sync_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source TEXT NOT NULL,
  kind TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('ok','gagal','sebagian')),
  total INTEGER NOT NULL DEFAULT 0,
  changed INTEGER NOT NULL DEFAULT 0,
  message TEXT NOT NULL DEFAULT '',
  started_at TEXT NOT NULL,
  finished_at TEXT
);
CREATE TABLE IF NOT EXISTS nodara_notification_channels (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  type TEXT NOT NULL
    CHECK (type IN ('telegram','webhook','email','whatsapp','ntfy')),
  config_json TEXT NOT NULL DEFAULT '{}',
  secret_ref TEXT NOT NULL DEFAULT '',
  min_severity TEXT NOT NULL DEFAULT 'critical'
    CHECK (min_severity IN ('info','warning','critical')),
  is_active INTEGER NOT NULL DEFAULT 0 CHECK (is_active IN (0,1)),
  last_test_at TEXT,
  last_test_ok INTEGER CHECK (last_test_ok IS NULL OR last_test_ok IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS nodara_notification_outbox (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  channel_id INTEGER NOT NULL REFERENCES nodara_notification_channels(id),
  event_id INTEGER REFERENCES nodara_events(id),
  node_id INTEGER REFERENCES nodara_nodes(id),
  router_id INTEGER REFERENCES routers(id),
  dedup_key TEXT NOT NULL,
  title TEXT NOT NULL,
  body TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','sending','sent','failed','expired')),
  attempts INTEGER NOT NULL DEFAULT 0,
  next_attempt_at TEXT NOT NULL,
  last_error TEXT NOT NULL DEFAULT '',
  sent_at TEXT,
  created_at TEXT NOT NULL,
  UNIQUE (channel_id, dedup_key)
);
CREATE INDEX IF NOT EXISTS idx_nodara_outbox_due
  ON nodara_notification_outbox(status, next_attempt_at);
CREATE TABLE IF NOT EXISTS nodara_geocode_cache (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  lat_key TEXT NOT NULL,
  lng_key TEXT NOT NULL,
  provider TEXT NOT NULL,
  wilayah TEXT NOT NULL DEFAULT '',
  alamat TEXT NOT NULL DEFAULT '',
  raw_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL,
  UNIQUE (provider, lat_key, lng_key)
);
CREATE TABLE IF NOT EXISTS nodara_maintenance_windows (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id INTEGER NOT NULL REFERENCES nodara_nodes(id),
  starts_at TEXT NOT NULL,
  ends_at TEXT NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  created_by INTEGER REFERENCES users(id),
  created_at TEXT NOT NULL,
  CHECK (ends_at > starts_at)
);
```

`burst_presets.name_key` adalah nama huruf kecil hasil trim, dipakai constraint unik supaya `Paket 20M` dan `paket 20m` dianggap tabrakan. `burst_journal.client_request_id` unik hanya untuk apply dan restore, entri calc boleh kosong. Journal tidak menyimpan password router, token, atau payload QRIS.

Catatan skema Modul 11: `customers.odp_id` menunjuk `nodara_nodes` yang DDL-nya sesudah `customers`; SQLite menerima referensi maju ini dan migrasi wajib membuktikannya di test. `pppoe_username` tetap unik global mengikuti skema Billas, jadi username yang sama di 2 router tidak didukung v1.2 dan temuan secret-nya ditandai konflik untuk admin. Hierarki node dijaga service: induk `pon` wajib `olt`, `odc` wajib `pon`, `odp` wajib `odc`, router anak wajib sama dengan induk, dan siklus ditolak. `display_code` tersimpan dan unik per router dan tipe, contoh `HJB-ODP-03`, tidak dihitung ulang dari wilayah setiap tampil. Outbox menyimpan `node_id` dan `router_id` supaya cooldown bisa dihitung tanpa menebak dari teks pesan.

### 11.3 Skema awal dan `billas migrate`

- `billas migrate` menjalankan DDL §11.2 dalam 1 transaksi, mengisi seed §11.6, lalu menyetel `PRAGMA user_version = 2`. Database v1.1 dengan `user_version = 1` dimigrasi additive: tambah kolom `users`, `routers`, `customers`, `sessions`, tambah 10 tabel `nodara_*`, tanpa mengubah data uang. Database kosong langsung lahir sebagai skema v1.2.
- Runner idempotent: menjalankan `billas migrate` 2 kali menghasilkan skema yang sama dan tidak mengubah data bisnis. Dibuktikan test Bab 18.
- `AUTO_MIGRATE=1` menjalankan migrate saat boot 1 kali. Default `0`, migrate dijalankan eksplisit sebelum `serve` pertama.
- Jika `user_version` lebih besar dari yang dikenal binary, boot gagal dengan pesan versi. Binary lama tidak boleh menulis database skema lebih baru.
- Perubahan skema setelah v1.2 memakai file migrasi bernomor di `internal/store/migrations/`, additive, dan menaikkan `user_version` 1 angka per migrasi.

### 11.4 Konkurensi: tulis serial, baca bebas

- 1 pool tulis dengan `SetMaxOpenConns(1)`, atau mutex tulis global di store. Semua `INSERT`, `UPDATE`, `DELETE` lewat jalur ini.
- Pool baca terpisah boleh lebih dari 1 koneksi, memanfaatkan WAL.
- Transaksi bisnis yang mengubah lebih dari 1 tabel, misalnya konfirmasi claim QRIS yang mengubah `manual_qris_payments`, `invoices`, `customers`, `retry_queue`, dan `audit_trail`, wajib 1 transaksi. Gagal di tengah berarti rollback penuh.
- Claim atomik `retry_queue` dan `job_state` memakai update bersyarat dalam transaksi.
- Poller Nodara menulis lewat jalur tulis serial yang sama, 1 transaksi per polling per router, hanya baris yang berubah. Polling yang tidak ada perubahan tidak menulis apa pun selain umur sync di memori dan `routers.last_poll_ok_at` yang diperbarui maksimal 1 kali per menit. Ini syarat supaya `synchronous(FULL)` tidak menjadi beban tulis tiap 5 detik.
- `busy_timeout` 5000 ms sesuai DSN §8.2.
- Error `database is locked` yang lolos ke pengguna adalah bug. Di log wajib tercatat dengan konteks operasi dan request ID.

### 11.5 Backup dan restore

- `billas backup` menyalin database dengan cara aman WAL: checkpoint, lalu copy, atau `VACUUM INTO` file tujuan. Copy file mentah saat WAL aktif tanpa checkpoint dilarang.
- Nama file: `billas-<YYYYMMDD-HHMMSS>.db` di `/data/backups/`. Cron `backup` menghapus backup lebih tua dari 30 hari, menyisakan minimal 7 file terakhir.
- Restore: hentikan container app, salin file backup menjadi `/data/billas.db`, hapus file `-wal` dan `-shm` lama, jalankan `billas migrate`, nyalakan app, cek `/ready`. Drill restore masuk checklist Bab 18, bukan teori.
- Backup tidak berisi env dan secret. Restore tanpa `.env` yang benar tidak akan membuat gateway dan QRIS jalan, dan itu memang disengaja.
- Backup database ikut membawa preset dan journal burst, node, titik GPS, wilayah, event, kanal, dan outbox Nodara. Secret kanal dan community OLT tidak ikut karena hidup di env. Identity ZeroTier tidak ikut backup database, ia hidup di volume `billas-zerotier-data` dan dicadangkan terpisah §17.8.3.

### 11.6 Seed settings dan job_state

Seed `settings` saat migrate pertama, hanya jika key belum ada:

| Key | Nilai awal |
|---|---|
| `features.persistent_account` | `false` |
| `features.pppoe_qris_unique` | `true` |
| `features.wifi_captive_portal` | `true` |
| `features.webhook_simulator` | `false` |
| `features.api_tester` | `false` |
| `features.qris_dynamic_poster` | `true` |
| `features.qris_notification_listener` | `false` |
| `features.burstcalc` | `true` |
| `features.burst_apply` | `false` |
| `features.zerotier_remote_test` | `false` |
| `features.nodara` | `true` |
| `features.nodara_notify` | `false` |
| `features.nodara_olt` | `false` |
| `qris.fixed_code_enabled` | `true` |
| `qris.claim_enabled` | `true` |
| `site.brand_name` | `R.NET WIFI` |
| `site.wifi_brand_name` | `RTRWNET` |
| `remote.zerotier_last_spike` | kosong, diisi admin sesudah spike §17.8.5 |
| `remote.wireguard_last_handshake` | kosong, catatan manual admin |

Pemetaan settings ke env: `features.persistent_account` ke `FEATURE_PERSISTENT_ACCOUNT`, `features.pppoe_qris_unique` ke `FEATURE_PPPOE_QRIS_UNIQUE`, `features.wifi_captive_portal` ke `FEATURE_WIFI_CAPTIVE_PORTAL`, `features.webhook_simulator` ke `FEATURE_WEBHOOK_SIMULATOR`, `features.api_tester` ke `FEATURE_API_TESTER`, `features.qris_dynamic_poster` ke `FEATURE_QRIS_DYNAMIC_POSTER`, `features.qris_notification_listener` ke `FEATURE_QRIS_NOTIFICATION_LISTENER`, `features.burstcalc` ke `FEATURE_BURSTCALC`, `features.burst_apply` ke `FEATURE_BURST_APPLY` dengan aturan khusus Bab 10, `features.zerotier_remote_test` ke `FEATURE_ZEROTIER_REMOTE_TEST`, `qris.fixed_code_enabled` ke `QRIS_FIXED_CODE_ENABLED`, `qris.claim_enabled` ke `QRIS_CLAIM_ENABLED`, `features.nodara` ke `FEATURE_NODARA`, `features.nodara_notify` ke `FEATURE_NODARA_NOTIFY`, `features.nodara_olt` ke `FEATURE_NODARA_OLT`.

Seed `job_state` 9 baris: `invoices`, `isolir`, `vouchers`, `order_expire`, `invoice_expire`, `backup`, `logs`, `captive_sessions`, `nodara_cleanup`, semua `last_status='never'`, `next_run_at` kosong yang berarti boleh jalan pada pemicu pertama.

Admin pertama tidak di-seed dari env. Dibuat dengan subcommand:

```bash
BILLAS_ADMIN_PASSWORD='ganti-dengan-password-kuat' billas admin-create --username admin --display-name Admin
```

Subcommand menolak jalan jika username sudah ada, password kurang dari 12 karakter, atau env password kosong. Opsi `--role viewer` membuat akun viewer Nodara baca-saja; tanpa opsi itu peran tetap admin. Password tidak pernah diterima sebagai argumen command line karena terlihat di daftar proses.

---

## 12. Kontrak Service Layer v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): kontrak §12.1-12.9 dari v1.1 tertest; §12.10 Nodara normatif lengkap (mesin status, wilayah/suffix, notifikasi kanonik, OLT, import) dengan test kasus Lampiran B.

### 12.1 Payment Gateway Abstraction

```go
type Provider interface {
    Name() string
    CreateTransaction(ctx context.Context, req CreateTxRequest) (CreateTxResult, error)
    VerifyWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error)
    CreatePersistentAccount(ctx context.Context, req CreateAccountRequest) (AccountResult, error)
    CreateQrisUnique(ctx context.Context, req CreateQrisRequest) (QrisResult, error)
}
```

Provider yang tidak mendukung kemampuan tertentu mengembalikan `ErrNotSupported`. Factory memetakan nama ke provider dan menolak nama tidak dikenal saat boot. `CreateTxRequest` memuat `merchant_ref`, nominal payable, nama pelanggan, dan callback URL dari `APP_URL`. `WebhookEvent` memuat `merchant_ref`, `provider_ref`, nominal terbayar, status ternormalisasi, dan `event_key` untuk idempotency.

### 12.2 Kemampuan dan verifikasi signature per provider

| Provider | Transaksi | Akun persisten | QRIS unik | Verifikasi webhook |
|---|---|---|---|---|
| Tripay | Ya | Tidak | Tidak | HMAC-SHA256 raw body dengan private key, header `X-Callback-Signature` |
| Midtrans | Ya | Ya | Ya | SHA512 dari `order_id + status_code + gross_amount + server key` |
| Xendit | Ya | Ya | Ya | Token callback header `x-callback-token` dibandingkan constant-time |
| Duitku | Ya | Ya | Ya | MD5 atau SHA256 sesuai mode provider dari merchant code, amount, merchant ref, api key |
| QRIS statis | Ya, QR nominal terkunci | Tidak | Tidak, kode tetap Modul 8 | Tidak ada webhook, rekonsiliasi manual |

Detail field per provider mengikuti dokumentasi provider saat implementasi dan wajib dibuktikan webhook sandbox. Yang dikunci dokumen ini: raw body dibaca lebih dulu, signature diverifikasi constant-time sebelum parse bisnis, nominal dibandingkan persis, dan event dobel tidak memberi efek dobel.

### 12.3 Algoritma periode, `paid_until`, dan garansi (normatif)

Fungsi murni di `domain/invoice.go`, ditest tabel kasus:

1. Periode invoice berikutnya mulai 1 hari sesudah `paid_until` lama. Jika pelanggan baru, periode mulai tanggal aktivasi.
2. `period_end` adalah `period_start` ditambah `billing_period_months` bulan dikurangi 1 hari, dengan anchor `billing_anchor_day` dipertahankan dan di-clamp ke akhir bulan. Contoh anchor 31: periode mulai 31 Januari, `period_end` 27 Februari pada tahun bukan kabisat, periode berikutnya mulai 28 Februari dan anchor kembali ke 31 pada bulan yang punya tanggal 31.
3. Bayar awal tidak menggeser anchor.
4. Bayar telat dalam tenggang isolir tidak menggeser anchor.
5. Bayar telat lewat tenggang dan status sudah `isolated` menggeser anchor ke tanggal bayar, dan periode baru mulai tanggal bayar.
6. `markPaid` memajukan `paid_until` menjadi `MAX(paid_until_lama, period_end)` dalam query update yang sama.
7. Garansi: `service_guaranteed_until = MAX(nilai_lama, paid_until_baru + PPPOE_SERVICE_GUARANTEE_DAYS hari)`.
8. Double-pay tanpa invoice unpaid membuat invoice prepaid 1 periode berikutnya langsung lunas.

Contoh normatif: Budi anchor 22, `paid_until` 22 Desember 2026 inklusif, paket 1 bulan. Invoice berikutnya periode 23 Desember 2026 sampai 22 Januari 2027. Bayar 20 Desember 2026, `paid_until` menjadi 22 Januari 2027. Bayar lagi tanpa invoice unpaid, invoice prepaid periode 23 Januari sampai 22 Februari 2027 langsung lunas.

### 12.4 Algoritma alokasi akun persisten dan saldo (normatif)

1. Pembayaran masuk menambah `balance_idr` pelanggan dalam transaksi.
2. Selama ada invoice unpaid tertua dan saldo cukup membayar payable-nya, invoice itu dilunasi, saldo dikurangi, `markPaid` jalan.
3. Sisa saldo yang cukup untuk 1 periode paket dan tidak ada invoice unpaid menjadi invoice prepaid lunas.
4. Sisa di bawah itu tetap saldo prepaid.
5. Setiap kredit dan debit saldo menulis audit. Saldo tidak pernah negatif, dijaga `CHECK` dan transaksi serial.

### 12.5 Kontrak domain yang tidak boleh bergeser

1. **`markPaid` monoton.** `paid_until` dan `service_guaranteed_until` tidak pernah mundur.
2. **`isolirDue` menghormati garansi.** Garansi aktif berarti skip.
3. **`getOrCreate` akun persisten dan QRIS unik idempotent.** 2 panggilan, 1 baris.
4. **Voucher captive idempotent per order.** Webhook dobel menghasilkan 1 voucher, password sama.
5. **Webhook idempotency.** Event sama 2 kali, efek bisnis 1 kali. Kunci di `webhook_events(provider, event_key)`.
6. **Amount mismatch tidak auto-lunas.** Masuk mismatch atau unmatched, audit tercatat.
7. **Claim QRIS tidak mengubah tempo.** Hanya konfirmasi admin yang melunasi, 1 kali.
8. **Assign kode tetap anti-tabrakan.** Payable tabrakan lintas base ditolak, karantina 90 hari dihormati.
9. **Password voucher tidak masuk log.** Redaksi di titik log, ditest dengan grep log hasil integration test.
10. **Saldo tidak negatif dan tidak hilang.** Setiap kredit dan debit saldo punya audit.
11. **Hitung burst murni dan deterministik.** Input sama menghasilkan rate-limit sama persis, di server, tanpa bergantung browser.
12. **Apply burst tidak menulis tanpa diff dan read-back.** Nilai lama beda berarti 409, read-back beda berarti gagal tercatat.
13. **Remote test tidak mengklaim sehat.** ZeroTier mati tidak membuat `/ready` gagal, dan ZeroTier hidup tidak ditulis sebagai bukti Winbox tembus.

### 12.6 `qris.WithAmount` dan kode tetap (normatif)

```go
// WithAmount mengembalikan payload QRIS nominal terkunci.
// Aturan: parse TLV, hapus tag 63, 55, 56, 57, set 01="12",
// set 54=amount, urut tag numerik, build, tambah "6304"+CRC16(body+"6304").
// Error jika amount <= 0, CRC payload asal rusak, tag 53 bukan "360",
// atau NMID tag 51 sub 02 kosong.
func WithAmount(payload string, amount int64) (string, error)
```

Test wajib: payload contoh merchant dengan amount 150015 menghasilkan Tag 01 `12`, Tag 54 `5406150015`, Tag 54 di antara Tag 53 dan 58, CRC valid. Test regresi: CRC yang dihitung tanpa `6304` wajib invalid, payload ber-Tag 55, 56, 57 hasil akhirnya tidak punya tag itu. Tabel uji lengkap Lampiran B.

Assign kode tetap:

1. Kandidat kode dari `QRIS_FIXED_CODE_MIN` sampai `QRIS_FIXED_CODE_MAX`, default 1-999.
2. Kode dipilih terkecil yang payable-nya, yaitu base paket pelanggan + kode, tidak sama dengan payable aktif pelanggan lain, tidak sama dengan payable karantina yang belum lewat, dan tidak sama dengan payable order pending aktif.
3. Admin boleh meminta kode tertentu. Permintaan yang tabrakan ditolak dengan pesan menyebut payable yang tabrakan, bukan digeser diam-diam.
4. Regenerate kode: baris lama masuk karantina, baris baru aktif, dalam 1 transaksi. Invoice unpaid yang sudah terbit mempertahankan payable dan `qr_string` lamanya sampai invoice itu lunas, expire, atau dibatalkan admin.
5. `billas qris-assign-fixed-codes --dry-run` menampilkan rencana, kode, base, payable, dan tabrakan tanpa menulis database. Tanpa `--dry-run` menulis dalam 1 transaksi per pelanggan dan melaporkan yang gagal.

Order sekali kode acak: kode 101-999 dari `crypto/rand`, payable hasil tidak boleh tabrakan dengan payable aktif kode tetap dan order pending lain. Maksimal 20 percobaan, jika gagal order ditolak dengan pesan coba lagi. Order expire 15 menit untuk QRIS statis.

### 12.7 Poster QRIS

`qris.PosterData` hanya menyiapkan data tampil: brand, logo, merchant, NMID ter-mask sesuai flag, base, kode unik, payable, `qr_data_uri`. Poster tidak mengubah QR, tidak membaca payload penuh ke template, tidak hardcode NMID atau merchant. Template poster 1 partial dipakai invoice PPPoE, QR tetap pelanggan, order hotspot, dan captive. Layout poster dikunci di §15.3.

### 12.8 Analytics dan CSV

Dashboard admin menampilkan: pendapatan hari ini, 7 hari, 30 hari dari invoice paid dan order paid; jumlah pelanggan aktif, isolir, berhenti; invoice unpaid dan lewat tempo; voucher aktif; order captive hari ini; antrean claim pending; retry queue gagal; apply burst gagal 7 hari terakhir; dan kartu Nodara berisi pelanggan online dari eligible, ODP merah tertinggi, umur polling terakhir, dan secret temuan yang belum terhubung. Semua angka dari query agregasi, bukan hitung di template.

Export CSV `GET /admin/analytics/export.csv` dengan parameter `from` dan `to` tanggal. Kolom persis, urutan persis:

```text
tanggal,jenis,referensi,pelanggan,paket,base_amount,unique_code,payable_amount,paid_amount,metode,provider,status
```

`jenis` hanya `invoice` atau `order`. File diawali BOM UTF-8 supaya Excel membaca benar. Nilai yang diawali `=`, `+`, `-`, `@` di-prefix apostrof untuk mencegah formula injection.

### 12.9 BurstCalc: rumus, rentang, snippet, dan apply (normatif)

Fungsi murni di `internal/burst`, tanpa HTTP dan tanpa database:

```go
type Input struct {
    UploadKbps   int64 `json:"uploadKbps"`
    DownloadKbps int64 `json:"downloadKbps"`
    BurstPercent int   `json:"burstPercent"`   // persen dari max
    ThresholdPct int   `json:"thresholdPercent"`
    LimitAtPct   int   `json:"limitAtPercent"`
    BurstTimeSec int   `json:"burstTimeSeconds"`
    Priority     int   `json:"priority"`
    ProfileName  string `json:"profileName"`
}
type CalcResult struct {
    RateLimit string   // rx/tx, upload dulu
    Snippets  map[string]string
    Warnings  []string
}
func Calc(in Input) (CalcResult, error)
```

Rentang input yang ditolak HTTP 422 jika dilanggar:

| Field | Rentang | Default |
|---|---|---|
| `uploadKbps`, `downloadKbps` | 64 sampai 10000000 | 5120 dan 10240 |
| `burstPercent` | 100 sampai 1000 | 200 |
| `thresholdPercent` | 1 sampai 100 | 75 |
| `limitAtPercent` | 1 sampai 100 | 50 |
| `burstTimeSeconds` | 1 sampai 3600 | 8 |
| `priority` | 1 sampai 8 | 8 |
| `profileName` | 1-64 karakter, tanpa spasi dan tanpa kutip | `PROFILE` |

Rumus per arah, integer, pembulatan ke bawah:

```text
burst     = max * burstPercent / 100
threshold = burst * thresholdPercent / 100
limitAt   = max * limitAtPercent / 100
```

Format nilai: kelipatan 1024 kbps ditulis `M`, contoh 5120 menjadi `5M`. Selain itu ditulis `k`, contoh 3750 menjadi `3750k`. Nilai di bawah 1024 ditulis `k` juga. Format ini wajib, karena string rate-limit dibandingkan persis saat read-back apply.

String rate-limit RouterOS, urutan upload/download:

```text
<maxUp>/<maxDown> <burstUp>/<burstDown> <thrUp>/<thrDown> <time>/<time> <priority> <limitUp>/<limitDown>
```

Contoh normatif yang wajib jadi test: upload 5120, download 10240, burst 200, threshold 75, limit-at 50, burst-time 8, priority 8 menghasilkan persis:

```text
5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k
```

Snippet dari `CalcResult` yang sama, nama profil dari `profileName`:

```routeros
/ppp/profile/set [find name="PROFILE"] rate-limit="5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k"
/ip/hotspot/user/profile/set [find name="PROFILE"] rate-limit="5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k"
/queue/simple/set [find name="PROFILE"] max-limit=5M/10M burst-limit=10M/20M burst-threshold=3750k/7500k burst-time=8s/8s limit-at=2500k/5000k priority=8/8
```

Snippet RADIUS adalah nilai atribut `Mikrotik-Rate-Limit` sama dengan string rate-limit. Snippet Static IP adalah perintah Simple Queue dengan `target=<IP_PELANGGAN>/32` dan nama profil sebagai nama queue. Snippet tidak pernah memuat password, token, atau alamat router.

Peringatan yang wajib dihasilkan, bukan penolakan:

- `burstPercent` 100, burst sama dengan max, burst tidak memberi efek.
- Threshold hasil hitung tidak di bawah burst.
- Limit-at hasil hitung sama dengan max, tidak ada ruang burst yang dijamin.
- Burst-time di atas 60 detik, burst terasa seperti paket yang lebih besar permanen.

Apply dan restore di `domain/burst_apply.go`:

1. Cek flag `FEATURE_BURST_APPLY`, sesi admin, CSRF, rate limit apply, dan alamat sumber masuk `BURST_APPLY_TRUSTED_CIDRS`. Gagal 1 saja: 403, tidak ada koneksi ke router.
2. Cek `clientRequestId`: sudah ada di cache atau `burst_journal` dengan payload sama berarti kembalikan hasil lama. Payload beda berarti 409.
3. Hitung ulang `CalcResult` dari input. Nilai dari browser selain input mentah tidak dipercaya.
4. Ambil router dari tabel `routers`, dekripsi password, dial API dengan timeout dial 5 detik dan operasi 10 detik.
5. Print target berdasarkan kind dan nama. Target tidak ditemukan: 404. Target dynamic atau nama kosong: 422. Profil `default` tanpa konfirmasi tambahan: 422.
6. Cocokkan `.id` dan nilai lama yang dikirim modal diff dengan hasil print. Beda: 409, journal status `conflict`, tidak menulis.
7. Set hanya field rate-limit atau field queue yang dikunci §8.3. Field lain target tidak disentuh.
8. Print ulang target. Nilai terbaca wajib sama persis dengan nilai baru hasil hitung. Beda: journal status `failed`, audit tercatat, UI menawarkan restore.
9. Set yang timeout: print ulang 1 kali. Nilai baru terbukti terpasang berarti sukses, selain itu gagal dengan pesan timeout dan instruksi cek manual.
10. Sukses: journal status `ok`, audit `burst.apply`, cache idempotensi diisi.
11. Restore membaca journal apply asal, memeriksa nilai sekarang sama dengan `new_value` jurnal itu, lalu set kembali `old_value` dan read-back dengan aturan yang sama. Nilai sekarang sudah berubah di luar Billas: 409, tidak menulis.

Daftar target untuk panel apply di-cache 30 detik per router dan kind, cache dibuang sesudah apply atau restore sukses. Cache tidak pernah dipakai untuk keputusan tulis, apply selalu print ulang.

Preset dan journal di `domain/burst.go`: batas 100 preset dan 200 journal per admin ditegakkan di domain dalam transaksi tulis, bukan hanya di UI. Export JSON memuat `schemaVersion: 1`, daftar preset, dan daftar journal. Import menolak schema version tidak dikenal, entri di atas batas, input di luar rentang §12.9, dan nama preset tabrakan.


### 12.10 Nodara: polling, mesin status, wilayah, notifikasi, dan OLT (normatif)

Fungsi murni di `internal/nodara`, tanpa HTTP, database, dan router:

```go
type Counts struct { Eligible, Online, Offline int }
type NodeInput struct {
    Counts
    BurstOffline int  // pelanggan yang putus dalam jendela burst terakhir
    HeldSeconds  int  // lama pola merah bertahan
    HasData      bool // pernah ada polling sukses untuk router ini
}
func NodeStatus(in NodeInput, cfg StatusConfig) string // hijau|kuning|kuning_tua|merah|abu
func HaversineMeters(lat1, lng1, lat2, lng2 float64) float64
func NextSuffix(used []string) string // "", "A", "B", ..., "Z", "AA"
```

**Eligible.** Pelanggan masuk hitungan node jika `status='active'`, `secret_present=1`, `secret_disabled=0`, `monitor_enabled=1`, `ikut_hitung=1`, dan `odp_id` terisi untuk hitungan ODP. Pelanggan isolir hasil cron billing, berhenti, secret disabled manual, dan belum terpetakan tidak masuk denominator. Jika pelanggan isolir kembali aktif sesudah bayar, ia masuk denominator lagi pada polling berikutnya.

**Warna node.** Urutan evaluasi persis ini:

| Warna | Syarat |
|---|---|
| `abu` | `HasData=false`, atau eligible 0 |
| `hijau` | Offline 0 |
| `merah` | Offline minimal `NODARA_RED_MIN_CUSTOMERS` default 3, offline minimal `NODARA_RED_OFFLINE_PERCENT` default 75 persen eligible, burst offline minimal sama dengan offline yang dihitung dalam `NODARA_RED_BURST_SECONDS` default 60 detik, dan pola bertahan minimal `NODARA_RED_HOLD_SECONDS` default 30 detik |
| `kuning_tua` | Offline minimal 50 persen eligible, tetapi syarat merah belum lengkap |
| `kuning` | Ada offline, di bawah 50 persen eligible |

Contoh normatif: ODP eligible 4, offline 4 serentak dan bertahan 30 detik menjadi merah. Eligible 4, offline 3 serentak menjadi merah karena 75 persen. Eligible 2, offline 2 tetap kuning tua, tidak pernah merah, karena di bawah minimum 3; dashboard tetap menampilkannya sebagai perhatian. Eligible 10, offline 6 menjadi kuning tua. Pelanggan putus bergantian dalam 10 menit sampai offline 8 dari 10 tidak menjadi merah sampai burst-nya memenuhi jendela, karena pola itu lebih mirip gangguan menyebar daripada 1 titik putus.

**Agregasi dan titik tertinggi.** Status ODC, PON, dan OLT dihitung dari seluruh pelanggan eligible di bawahnya dengan aturan warna yang sama, bukan dari warna anak. Daftar perhatian dashboard hanya memuat node merah yang induknya tidak merah, diurutkan eligible terbanyak. Node merah di bawah induk merah tidak ditampilkan sebagai insiden terpisah dan tidak dinotifikasi terpisah.

**Gangguan massal.** Jika offline minimal `NODARA_MASS_OUTAGE_PERCENT` default 80 persen eligible 1 router dalam jendela burst, event-nya `router_mass_outage` severity critical dan notifikasi node di router itu ditekan selama pola massal aktif. Ini menampung router reboot, uplink putus, dan listrik wilayah. Event pulih massal dikirim saat online kembali minimal 80 persen eligible.

**Baseline dan sync putus.** Polling sukses pertama sesudah boot atau sesudah sync putus lebih dari 10 menit menetapkan baseline tanpa event online massal dan tanpa notifikasi pulih massal. Polling gagal tidak mengubah `online` pelanggan mana pun. Umur data tampil di semua halaman Nodara: `Data 3 detik lalu` atau banner `Sync putus sejak ...`.

**Wilayah, suffix, kode tampil.** Mentitik mencari titik pelanggan dan node berwilayah tidak kosong terdekat dalam `NODARA_WILAYAH_RADIUS_METERS` default 300 meter, wilayah manual didahulukan jika jaraknya sama-sama dalam radius. Tidak ketemu, reverse geocoding dipanggil dengan koordinat dibulatkan 5 desimal untuk kunci cache, antrean serial 1 request per detik, `User-Agent` dari env, timeout 5 detik. Hasil geocoder dinormalisasi menjadi nama desa atau kelurahan yang terbaca manusia; hasil kosong atau gagal menyimpan titik tanpa wilayah dan menandai perlu isi manual. Suffix dicari dari titik sejenis, berwilayah sama persis, dalam `NODARA_SUFFIX_RADIUS_METERS` default 30 meter: urutan kosong, A, B, sampai Z, lalu AA, AB. Suffix yang sudah tersimpan tidak dihitung ulang. `display_code` node dibuat dari singkatan wilayah dan nomor urut per router dan tipe, contoh wilayah Hujung Barat menjadi `HJB-ODP-03`; admin boleh mengubahnya selama unik.

**Notifikasi.** Pesan kanonik berisi judul, node dan wilayah, eligible, online, offline, sejak kapan, dugaan penyebab, dan tautan `APP_URL/admin/nodara/map?node=<id>`. Dedup key format `node-down:<node_id>:<status_since>`, `node-up:<node_id>:<status_since>`, `router-down:<router_id>:<sejak>`. Cooldown dihitung per kanal dan node dari outbox terakhir yang terkirim. Kanal Telegram memakai Bot API `sendMessage`, webhook POST JSON dengan header `X-Billas-Signature: sha256=<hmac>`, email SMTP dengan STARTTLS atau TLS sesuai config, WhatsApp POST ke gateway operator dengan template pesan yang sama, ntfy POST ke topic. Secret semua kanal dibaca dari env yang dirujuk `secret_ref`, tidak pernah dari `config_json`. Dispatcher mengklaim outbox secara atomik, timeout kirim 10 detik, dan kegagalan 1 kanal tidak menahan kanal lain.

**OLT.** Interface provider mengembalikan daftar ONU: kunci, label PON, serial, MAC, status, Rx, Tx, waktu berubah. Profil SNMP vendor adalah data OID di kode dengan test fixture hasil walk perangkat nyata, bukan tebakan dari internet. Pencocokan ke pelanggan berurutan: serial sama, MAC sama, ikatan manual admin. ONU yang tidak cocok tetap tersimpan sebagai temuan OLT, tidak membuat pelanggan. Label kepastian di UI: `Diduga down dari PPPoE`, `ONU LOS serentak, dugaan kuat fiber putus`, `ONU online, cek router pelanggan`, `ONU dying gasp, dugaan listrik padam`. Daya optik di bawah ambang profil vendor tampil sebagai peringatan, bukan mengubah warna node.

**Import CSV Nodara.** Header wajib `pppoe_username`, kolom lapangan opsional `odp_display_code`, `latitude`, `longitude`, `wilayah`, `suffix`, `onu_serial`, `onu_mac`, `ikut_hitung`. Baris dengan username tidak dikenal, ODP tidak dikenal, koordinat di luar rentang, atau kolom uang ditolak dan dilaporkan per nomor baris. Import berjalan dalam 1 transaksi untuk baris yang sah, dan ringkasan sah, ditolak, tidak berubah dikembalikan. Export memakai BOM UTF-8 dan netralisasi formula yang sama dengan §12.8.

---

## 13. Routes & API v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): 102 method-route (73 lama + 29 Nodara) terdaftar 1 kali; kontrak status code tertest; SSE header + batas 5 koneksi tertest; viewer 403 tulis/export tertest; flag OFF 403 tertest.

Total **102 method-route**, 73 route lama ditambah 29 route Modul 11 Nodara. Setiap route didaftarkan 1 kali. `{orderId}` adalah `orders.public_token` 32 karakter hex. `{id}` pada route admin dan portal adalah ID numerik.

| Route | Perilaku | Akses |
|---|---|---|
| `GET /` | Portal paket hotspot aktif | Publik |
| `GET /voucher/{orderId}` | Voucher + countdown kalender + poster order sekali | Publik pemilik token |
| `GET /health` | Liveness | Publik internal |
| `GET /ready` | Database + config + gateway + status `qris_static` NMID ter-mask | Internal |
| `POST /api/pay/create` | Buat order hotspot + transaksi | Publik, rate limit |
| `GET /api/pay/status/{orderId}` | Polling status order | Publik pemilik token |
| `POST /api/webhook/{provider}` | Webhook multi-provider, raw body | Provider, signature |
| `POST /internal/cron/run` | Cron, header `X-Cron-Token` atau HMAC | Internal |
| `GET /wifi` | Captive portal RTRWNET | Publik WiFi |
| `POST /api/wifi/pay/create` | Order captive portal | Session token, rate limit IP dan MAC |
| `GET /api/wifi/status/{orderId}` | Polling status captive | Publik pemilik token |
| `GET /wifi/voucher/{orderId}` | Password WiFi ditampilkan sekali | Pemilik token |
| `GET/POST /admin/login` | Login admin | Publik, rate limit |
| `POST /admin/logout` | Logout admin | Admin + CSRF |
| `GET /admin/dashboard` | Ringkasan §12.8 | Admin |
| `GET/POST /admin/customers` | CRUD customer, kolom kode tetap, saldo, garansi | Admin |
| `POST /admin/customers/{id}/qris-unique` | Buat QRIS unik Modul 4 | Admin + CSRF |
| `POST /admin/customers/{id}/qris-unique/deactivate` | Nonaktifkan QRIS unik | Admin + CSRF |
| `POST /admin/customers/{id}/payment-account` | Buat akun persisten | Admin + CSRF |
| `POST /admin/customers/{id}/qris-fixed-code` | Assign atau regenerate kode tetap | Admin + CSRF |
| `GET/POST /admin/packages` | CRUD paket, `available_on_captive`, tombol Hitung burst | Admin |
| `GET/POST /admin/routers` | CRUD router | Admin |
| `GET/POST /admin/invoices` | Invoice, buat manual, batalkan | Admin |
| `GET/POST /admin/vouchers` | Daftar voucher filter `source`, buat manual | Admin |
| `POST /admin/vouchers/{id}/revoke` | Revoke manual | Admin + CSRF |
| `GET /admin/wifi/sessions` | Captive portal sessions | Admin |
| `GET /admin/analytics` | Analitik termasuk captive | Admin |
| `GET /admin/analytics/export.csv` | Export CSV §12.8 | Admin |
| `GET /admin/reconciliation` | Papan rekonsiliasi umum | Admin |
| `POST /admin/reconciliation/confirm` | Konfirmasi manual umum | Admin + CSRF |
| `POST /admin/reconciliation/batch` | Pratinjau dan terapkan batch | Admin + CSRF |
| `GET /admin/qris-reconciliation` | Antrean claim dan unmatched Modul 8 | Admin |
| `POST /admin/qris-reconciliation/{id}/confirm` | Konfirmasi dari BRImerchant | Admin + CSRF |
| `POST /admin/qris-reconciliation/{id}/reject` | Tolak claim | Admin + CSRF |
| `POST /admin/qris-reconciliation/unmatched` | Catat pembayaran tanpa claim | Admin + CSRF |
| `GET/POST /admin/settings` | Settings, toggle fitur, status payload, bagian Remote Modul 10 | Admin |
| `POST /admin/test-gateway` | Test koneksi gateway | Admin + CSRF |
| `GET /admin/burst` | Modul 9 UI kalkulator, preset, journal, panel apply | Admin, flag |
| `GET /api/admin/burst/meta` | Default input, status flag apply, router terpilih | Admin, flag |
| `POST /api/admin/burst/calc` | Hitung ulang di server, snippet dan peringatan | Admin + CSRF + flag + rate limit |
| `GET /api/admin/burst/presets` | Daftar preset admin | Admin, flag |
| `POST /api/admin/burst/presets` | Buat, ubah, hapus preset lewat field `action` | Admin + CSRF + flag |
| `POST /api/admin/burst/presets/import` | Import preset dan journal JSON | Admin + CSRF + flag |
| `GET /api/admin/burst/journal` | Journal calc, apply, restore admin | Admin, flag |
| `GET /api/admin/burst/export` | Export preset dan journal JSON | Admin, flag |
| `GET /api/admin/burst/router/status` | Status koneksi API router terpilih, tanpa secret | Admin, flag |
| `GET /api/admin/burst/router/targets` | Daftar target `kind=ppp_profile\|hotspot_profile\|simple_queue` | Admin, flag |
| `POST /api/admin/burst/apply` | Apply update target existing, diff dan read-back | Admin + CSRF + flag apply + CIDR tepercaya + rate limit |
| `POST /api/admin/burst/restore` | Restore nilai lama dari journal | Admin + CSRF + flag apply + CIDR tepercaya + rate limit |
| `GET /admin/simulator` | Modul 6 form + 20 run | Admin, flag |
| `POST /admin/simulator/webhook` | Modul 6 dispatch | Admin + CSRF + flag + rate limit |
| `GET /admin/simulator/runs` | Modul 6 riwayat masked | Admin, flag |
| `GET /admin/api-tester` | Modul 7 form + 20 run | Admin, flag |
| `POST /admin/api-tester/send` | Modul 7 kirim request | Admin + CSRF + flag + rate limit |
| `GET /admin/api-tester/runs` | Modul 7 riwayat masked | Admin, flag |
| `GET/POST /portal/login` | Login pelanggan | Publik, rate limit |
| `POST /portal/logout` | Logout pelanggan | Pelanggan + CSRF |
| `GET /portal/check` | Cek tagihan + saldo + garansi | Pelanggan |
| `GET /portal/invoice/{id}` | Detail invoice milik sendiri | Pelanggan |
| `POST /portal/pay/{id}` | Pilih metode bayar | Pelanggan + CSRF |
| `GET /portal/payment-status/{id}` | Status + poster QR tetap | Pelanggan |
| `GET /portal/account` | Akun persisten dan saldo | Pelanggan |
| `GET /portal/qris-unique` | QRIS unik dan QR tetap + poster + tempo | Pelanggan |
| `POST /portal/invoice/{id}/claim-paid` | Saya sudah bayar, claim menunggu | Pelanggan + CSRF + rate limit 5 per jam |
| `POST /api/internal/qris-notification` | Notification listener fase 2 | Flag OFF default, HMAC |
| `GET /admin/nodara` | Dashboard Nodara: online eligible, node merah tertinggi, sync, temuan | Admin/viewer, flag |
| `GET /admin/nodara/map` | Peta GPS ODP dan pelanggan, mentitik, assign | Admin/viewer, flag |
| `GET /admin/nodara/topology` | Pohon OLT-PON-ODC-ODP dan status agregat | Admin/viewer, flag |
| `GET /admin/nodara/nodes` | Daftar dan form node, kode tampil, kapasitas | Admin/viewer baca, admin tulis |
| `GET /admin/nodara/unmapped` | Pelanggan belum terpetakan dan secret temuan | Admin/viewer baca, admin tulis |
| `GET /admin/nodara/events` | Riwayat event online, node, router, OLT | Admin/viewer, flag |
| `GET /admin/nodara/integrations` | Kanal notifikasi, sumber OLT, perawatan, CSV | Admin, flag |
| `GET /api/admin/nodara/summary` | Angka dashboard Nodara | Admin/viewer, flag |
| `GET /api/admin/nodara/snapshot` | Snapshot node dan pelanggan untuk peta dan topologi | Admin/viewer, flag |
| `GET /api/admin/nodara/stream` | SSE delta status, heartbeat 25 detik | Admin/viewer, flag |
| `GET /api/admin/nodara/customers` | Daftar pelanggan monitoring dengan filter | Admin/viewer, flag |
| `POST /api/admin/nodara/customers/{id}/point` | Simpan titik, wilayah, suffix pelanggan | Admin + CSRF + flag |
| `POST /api/admin/nodara/customers/{id}/assign` | Assign atau lepas ODP pelanggan | Admin + CSRF + flag |
| `POST /api/admin/nodara/nodes` | Node action `create`, `update`, `deactivate` | Admin + CSRF + flag |
| `POST /api/admin/nodara/nodes/{id}/point` | Simpan titik, wilayah, suffix node | Admin + CSRF + flag |
| `POST /api/admin/nodara/assign` | Assign massal pelanggan ke 1 ODP | Admin + CSRF + flag |
| `POST /api/admin/nodara/points/suggest-wilayah` | Usulan wilayah dan suffix sebelum simpan | Admin + CSRF + flag |
| `GET /api/admin/nodara/events` | Event JSON untuk halaman dan polling cadangan | Admin/viewer, flag |
| `GET /api/admin/nodara/unmapped` | Antrean belum terpetakan dan secret temuan JSON | Admin/viewer, flag |
| `POST /api/admin/nodara/discovered/{id}` | Secret temuan action `link`, `create_customer`, `ignore` | Admin + CSRF + flag |
| `POST /api/admin/nodara/import` | Import CSV titik dan mapping §12.10 | Admin + CSRF + flag |
| `GET /api/admin/nodara/export/customers.csv` | Export titik dan mapping pelanggan | Admin, flag |
| `GET /api/admin/nodara/export/nodes.csv` | Export node dan titik | Admin, flag |
| `GET /api/admin/nodara/channels` | Daftar kanal tanpa secret | Admin, flag |
| `POST /api/admin/nodara/channels` | Kanal action `create`, `update`, `deactivate` | Admin + CSRF + flag |
| `POST /api/admin/nodara/channels/{id}/test` | Kirim pesan uji 1 kanal | Admin + CSRF + flag + rate limit |
| `GET /api/admin/nodara/maintenance` | Jendela perawatan aktif dan berikut | Admin/viewer, flag |
| `POST /api/admin/nodara/maintenance` | Buat atau akhiri jendela perawatan node | Admin + CSRF + flag |
| `POST /api/admin/nodara/olt/sync` | Sinkron manual sumber OLT atau upload file ONU | Admin + CSRF + flag + rate limit |


Aturan route:

- Method salah menjawab 405, path tidak dikenal 404, flag OFF untuk Modul 6, Modul 7, Modul 9, dan listener menjawab 403, token cron salah 401, HMAC listener salah 401, CSRF gagal 403, rate limit 429 dengan header `Retry-After`, input burst di luar rentang 422, konflik nilai lama burst 409. Status code ini kontrak.
- Data milik pelanggan lain menjawab **404**, bukan 403, supaya keberadaan data tidak bocor. Berlaku untuk invoice, payment-status, dan claim-paid pelanggan lain. Preset dan journal burst milik admin lain juga 404.
- JSON response formatnya dikunci Lampiran A. Mengganti key JSON berarti mengubah JS dan memperbesar risiko, jadi key hanya ditambah, tidak diganti nama.
- Static asset dilayani di path: `/css/style.css`, `/js/app.js`, `/js/wifi.js`, `/js/burst.js`, `/js/api-tester.js`, `/js/nodara-map.js`, `/js/nodara-topology.js`, `/js/vendor/leaflet.js`, `/css/vendor/leaflet.css`, `/assets/rnet.png`, `/img/logo.png`. Cache header static `public, max-age=86400`, halaman HTML `no-store`.
- Akses langsung ke template, config, database, dan source lewat HTTP wajib 404. Embed hanya mengekspos folder static, dan wajib dibuktikan test.
- Login pelanggan memakai `customer_code` atau `pppoe_username` + password portal. Pelanggan tanpa `portal_password_hash` tidak bisa login, admin yang menyetel password portal pertama kali.
- Peran `viewer` hanya lolos route GET Modul 11 dan logout. Route billing, route tulis Nodara, dan export CSV menjawab 403 untuk viewer, dan menu billing tidak ditampilkan. Snapshot viewer tidak memuat nomor HP, alamat, paket, tempo, saldo, dan IP sesi pelanggan.
- Flag `FEATURE_NODARA=false` membuat semua route Modul 11 menjawab 403 dan menu Nodara disembunyikan. Route tetap terdaftar sejak awal mengikuti pola Modul 6, 7, dan 9.
- SSE bukan polling: response `text/event-stream`, header `Cache-Control: no-store` dan `X-Accel-Buffering: no`, heartbeat komentar `: ping` tiap 25 detik, dan handler mematikan write deadline per koneksi supaya `HTTP_WRITE_TIMEOUT` tidak memutus stream. Maksimal 5 koneksi SSE per sesi, koneksi ke-6 menjawab 429.
- Form admin CRUD memakai 1 endpoint per resource dengan field `action`. Nilai sah: customers `create`, `update`, `stop`, `set_portal_password`; packages `create`, `update`, `deactivate`; routers `create`, `update`, `deactivate`, `test`; invoices `create`, `cancel`, `mark_paid`; vouchers `create_manual`; burst presets `create`, `update`, `delete`. Action tidak dikenal menjawab 400.
- Tidak ada hard delete untuk customer, package, router, invoice, dan voucher. Customer berhenti memakai status `stopped`, package dan router memakai `is_active=0`, invoice memakai `cancelled`. Data uang dan audit tidak hilang. Preset burst boleh hard delete karena bukan data uang.
- `invoice_number` format `INV-<YYYYMMDD>-<4 digit urut per hari>`, contoh `INV-20261222-0001`, digenerate dalam transaksi dengan retry jika tabrakan unik.
- `merchant_ref` transaksi gateway format `BLS-<YYYYMMDD>-<8 hex acak>` dan unik. Hubungan ke order, invoice, atau akun persisten disimpan di kolom `payment_transactions`, bukan ditebak dari `merchant_ref`.
- `customer_code` dan package `code` diinput admin, huruf besar, angka, dan tanda hubung, unik, tidak diubah setelah dipakai transaksi.
- Form POST yang gagal validasi menampilkan kembali nilai isian lama dan pesan error per field. Form yang gagal tidak boleh mengosongkan isian admin.

---

## 14. Alur Inti v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): alur §14.1-14.12 dari v1.1; alur §14.13 Nodara (baseline → diff → event → agregasi → outbox → SSE) diimplementasi dan tertest di level store/domain/handler.

### 14.1 Voucher hotspot, tempo kalender

1. Pelanggan memilih paket di `GET /`, `POST /api/pay/create` membuat order dan transaksi gateway terpilih dari fallback chain.
2. Browser polling `GET /api/pay/status/{orderId}`.
3. Webhook lunas membuat voucher idempotent, push hotspot user masuk `retry_queue`.
4. Halaman voucher menampilkan username, password, countdown sampai `expires_at`.
5. Cron `vouchers` merevoke voucher lewat tempo dan mengantrekan disable.

### 14.2 PPPoE billing, akun persisten, `paid_until`

1. Cron `invoices` menerbitkan invoice periode berikutnya untuk pelanggan aktif yang `paid_until`-nya masuk jendela terbit.
2. Pelanggan membayar lewat portal, akun persisten, QRIS unik, atau QR tetap.
3. Pembayaran terkonfirmasi menjalankan `markPaid`, alokasi saldo §12.4, dan reaktivasi jika isolir.
4. Cron `isolir` menonaktifkan PPP secret pelanggan lewat tempo dan tenggang, kecuali garansi aktif, lalu kick sesi aktif.

### 14.3 Modul 4, QRIS unik + garansi

1. QRIS unik pelanggan dibuat idempotent, `qris_unique_ref` tersimpan.
2. Webhook nominal cocok memajukan `paid_until` dan `service_guaranteed_until` monoton.
3. Nominal tidak cocok masuk mismatch, garansi tidak berubah, admin melihatnya di rekonsiliasi.

### 14.4 Modul 5, WiFi RTRWNET

Alur lengkap di Bab 6. Titik gagal yang wajib ditangani: session token expire sebelum bayar, MAC sama membuat order pending berulang, webhook lunas saat browser sudah tutup, password sudah ditampilkan lalu halaman di-refresh. Keempatnya punya perilaku tertulis di §4.5 dan test di Bab 18.

### 14.5 Webhook multi-provider

1. Baca raw body dengan batas 256 KiB. Lebih besar menjawab 413.
2. Verifikasi signature per provider §12.2. Gagal menjawab 401, tidak ada efek bisnis.
3. Insert `webhook_events` dengan kunci `(provider, event_key)`. Tabrakan unik berarti event dobel, jawab 200 tanpa efek kedua.
4. Cocokkan `merchant_ref` dan nominal. Nominal beda masuk mismatch, referensi tidak dikenal masuk unmatched.
5. Nominal cocok menjalankan 1 dari: buat voucher order, `markPaid` invoice, alokasi akun persisten. Semua dalam 1 transaksi bersama audit dan `retry_queue`.
6. Jawab 200 `{"status":"ok"}` sesudah transaksi commit. Provider yang retry karena timeout sesudah commit akan kena idempotency, bukan efek dobel.

### 14.6 Cron

| Task | Kerja | Interval default |
|---|---|---|
| `invoices` | Terbitkan invoice periode berikutnya | 86400 detik |
| `isolir` | Isolir lewat tempo dan tenggang, skip garansi, kick | 86400 detik |
| `vouchers` | Revoke voucher lewat `expires_at`, disable hotspot user | 300 detik |
| `order_expire` | Order pending lewat expire menjadi expired | 900 detik |
| `invoice_expire` | Invoice unpaid lewat due menjadi expired sesuai aturan paket | 900 detik |
| `backup` | Backup database, hapus backup lama | 86400 detik |
| `logs` | Bersihkan rate limit dan session expire | 86400 detik |
| `captive_sessions` | Session captive pending lewat TTL menjadi expired | 900 detik |
| `nodara_cleanup` | Hapus event dan outbox selesai lewat retensi, cache geocode lama | 86400 detik |

Setiap task memeriksa `job_state.next_run_at` sebelum jalan dan memperbaruinya sesudah jalan, dalam transaksi claim yang sama. Task yang gagal mencatat `last_status` gagal dan tidak memblokir task lain.

### 14.7 Modul 6, simulator

Admin memilih target dan provider, mode `sign` atau `bypass`, dispatch masuk pipeline webhook §14.5 dengan penanda simulated, hasil dan signature ter-mask tersimpan di `simulator_runs`. Simulator tidak punya jalur lunas sendiri.

### 14.8 Modul 7, API tester

Admin memilih provider, method whitelist, dan path whitelist. Server membangun URL dari base config, mengirim tanpa redirect, me-mask request dan response, menyimpan run. URL absolut dari input ditolak sebelum request dibuat.

### 14.9 Modul 8, alur lengkap

Alur lengkap di Bab 6. Subcommand pendukung:

```bash
billas qris-inspect
# Output: tag 01, tag 53, merchant tag 59, NMID tag 51 sub 02 ter-mask, CRC valid
# Payload penuh tidak pernah dicetak.

billas qris-assign-fixed-codes --dry-run
# Output: pelanggan, kode tetap, base, payable, tabrakan. Tanpa menulis database.
```

### 14.10 Rekonsiliasi umum, batch, dan test gateway

Papan `GET /admin/reconciliation` menampilkan `payment_transactions` dan `webhook_events` berstatus mismatch atau unmatched, urut terbaru, dengan nominal, provider, referensi, dan kandidat invoice atau order bernominal sama. Konfirmasi manual umum hanya boleh jika nominal persis sama dengan payable kandidat dan kandidat belum lunas. Konfirmasi menjalankan `markPaid` atau pembuatan voucher yang sama dengan webhook, mencatat audit, dan mengubah status transaksi menjadi paid. Nominal beda tidak bisa dipaksa dari papan ini.

Batch rekonsiliasi menerima tempelan teks maksimal 200 baris, format per baris `nominal,tanggal,referensi` dengan tanggal `YYYY-MM-DD`. Langkah pertama pratinjau: setiap baris ditandai cocok tepat 1, ambigu, atau tidak cocok, tanpa mengubah data. Langkah kedua terapkan: hanya baris cocok tepat 1 yang dikonfirmasi, baris lain menjadi unmatched. Menerapkan batch yang sama 2 kali tidak melunasi 2 kali karena invoice yang sudah paid dilewati.

`POST /admin/test-gateway` menguji provider terpilih dengan request baca yang aman per provider, memakai kredensial env dan timeout 10 detik. Untuk `qris_static`, test berarti parse payload, cek CRC, Tag 53, dan NMID. Hasil hanya sukses atau gagal beserta pesan umum, secret tidak ditampilkan.

Settings `POST /admin/settings` hanya menerima key daftar §11.6. Key tidak dikenal ditolak. Toggle Modul 6 dan Modul 7 dari settings tetap tunduk production guard Bab 10, menyalakan dari UI di production tanpa izin env ditolak dan dicatat audit. Toggle apply burst dari settings hanya boleh mematikan, menyalakan wajib lewat env.

### 14.11 Modul 9, hitung, preset, apply, restore

1. Admin membuka `/admin/burst` atau dari tombol Hitung burst di form paket dengan `package_id`.
2. Input berubah, browser debounce 150 ms, `POST /api/admin/burst/calc` mengembalikan hasil hitung server.
3. Admin menyimpan preset, preset terikat paket jika dibuka dari paket. Preset yang sama terbaca dari jalur remote mana pun.
4. Admin membuka panel apply, memilih router dan kind, daftar target dimuat dari `GET /api/admin/burst/router/targets`.
5. Admin memilih target, modal diff menampilkan nilai lama dari server dan nilai baru hasil hitung.
6. Konfirmasi mengirim `POST /api/admin/burst/apply` dengan `clientRequestId`. Server menjalankan urutan §12.9.
7. Sukses: journal dan audit tertulis, daftar target dimuat ulang, nilai baru tampil. Gagal konflik: pesan nilai lama sudah berubah, admin memuat ulang target. Gagal read-back: UI menawarkan restore.
8. Restore mengirim journal id apply asal. Server memeriksa nilai sekarang, mengembalikan nilai lama, read-back, menulis journal restore.

### 14.12 Modul 10, remote admin

1. Admin memilih jalur sesuai posisi: LAN, WireGuard, atau ZeroTier test jika sudah lulus spike.
2. Browser membuka alamat jalur itu, login admin yang sama, sesi yang sama.
3. Hitung burst dan preset jalan dari semua jalur. Apply diperiksa alamat sumbernya terhadap `BURST_APPLY_TRUSTED_CIDRS`.
4. Winbox dibuka terpisah ke alamat router jalur yang sama. Keberhasilan UI Billas dan Winbox dicatat sebagai 2 bukti berbeda di catatan spike.
5. Jika jalur privat gagal, admin tidak membuka port WAN. Kegagalan dicatat, billing publik tetap jalan lewat Cloudflare Tunnel.

### 14.13 Modul 11, Nodara dari polling sampai notifikasi

1. Boot dengan `FEATURE_NODARA=true`: poller mulai per router aktif, polling pertama menjadi baseline, dashboard menampilkan umur data.
2. Pelanggan PPPoE putus: polling berikutnya menandai offline, event tercatat, ODP dihitung ulang, browser menerima delta SSE, warna berubah mengikuti §12.10.
3. ODP memenuhi merah dan bertahan: event `node_down` critical, outbox per kanal aktif sesudah cooldown dan cek perawatan, pesan memuat jumlah terdampak dan tautan peta.
4. Pelanggan kembali online: event online, node dihitung ulang, event `node_up` dan notifikasi pulih jika down-nya pernah terkirim.
5. Cron isolir men-disable secret pelanggan lewat tempo: pelanggan keluar denominator, ODP tidak berubah merah karena isolir, dan event offline-nya beralasan isolir. Pelanggan bayar dan reaktivasi: secret enable, sesi naik, pelanggan masuk denominator lagi.
6. Secret baru muncul di router: masuk Belum Terpetakan. Admin menghubungkan ke pelanggan, membuat pelanggan billing, atau mengabaikan. Selama belum terhubung, secret itu tidak masuk hitungan ODP mana pun.
7. Router tidak terjangkau: banner sync putus, status lama dipertahankan, tidak ada badai offline. Router kembali: baseline baru, selisih nyata sesudah baseline yang menjadi event.
8. OLT sinkron: status ONU menempel ke pelanggan yang cocok, label kepastian node diperbarui, mapping dan titik tidak berubah.
9. Teknisi mentitik dari HP lewat HTTPS: GPS atau klik, usulan wilayah dan suffix tampil, admin konfirmasi, titik tersimpan dengan aktor dan waktu, peta admin lain menerima delta.

---

## 15. UI / Views v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): 7 halaman Nodara server-side terbaca tanpa JS (test render), peta Leaflet + cluster + panel, topologi lipat, badge antrean; menu flag-gated.

### 15.1 Sistem desain

UI dibangun dari nol dengan CSS sendiri, tanpa framework CSS dan tanpa JavaScript framework.

- Font: system font stack, tidak memuat font eksternal.
- Warna: latar `#f6f7f9`, permukaan `#ffffff`, teks `#17202a`, aksen utama `#0b6e4f`, peringatan `#b54708`, bahaya `#b42318`, garis `#d9dee6`.
- Radius kartu 12px, jarak dasar 8px, lebar konten maksimum 1100px, admin tabel boleh scroll horizontal di layar kecil.
- Komponen: header brand, kartu paket, tabel data, form field dengan label dan error, tombol primary dan danger, badge status, flash message, poster QRIS, countdown, slider dan angka burst, modal diff.
- Semua halaman responsif 360px sampai desktop. Tombol aksi utama minimal tinggi 44px untuk sentuh. Halaman burst wajib nyaman di HP, karena admin remote paling sering membuka dari HP.
- Status selalu ditampilkan teks, tidak hanya warna. Contoh badge: `Lunas`, `Belum bayar`, `Menunggu verifikasi`, `Isolir`, `Garansi aktif`, `Apply OFF`, `Remote test`.
- Nominal selalu format Rupiah Indonesia: 150015 menjadi `Rp150.015`. Tanggal format `22 Desember 2026`, tanggal waktu `22 Desember 2026 15.04`.
- `html/template` auto-escape konteks HTML, atribut, URL, dan JS. `template.HTML` hanya boleh untuk potongan yang sudah dibersihkan dan dicatat alasannya di kode.
- FuncMap wajib: `rupiah`, `tanggal`, `tanggalWaktu`, `csrfField`, `selected`, `checked`, `poster`. Format Rupiah dan tanggal ditest dengan tabel contoh termasuk 150015.
- Menu admin menyembunyikan Simulator, API Tester, dan BurstCalc saat flag OFF. Menyembunyikan menu bukan pengganti guard route 403.
- Menu admin menambah grup **Nodara**: Dashboard, Peta, Topologi, Node/ODP, Belum Terpetakan, Event, Integrasi. Grup disembunyikan saat `FEATURE_NODARA=false`. Viewer hanya melihat grup Nodara dan tombol logout.
- Warna status Nodara selalu disertai teks dan angka, contoh badge `Merah, diduga down, 0/4 online`, bukan hanya titik berwarna. Warna peta: hijau `#1a9850`, kuning `#e6b800`, kuning tua `#e07b00`, merah `#d32f2f`, abu `#8a94a6`.
- Halaman password captive menampilkan sekali dengan peringatan simpan, refresh tidak menampilkan lagi dan menampilkan pesan password sudah ditampilkan beserta kontak admin.
- JS hanya untuk polling status, countdown, konfirmasi aksi berbahaya, API tester, dan kalkulator burst. Alur uang tetap jalan tanpa JS lewat refresh manual, kecuali polling. BurstCalc tanpa JS menampilkan form server-side dengan tombol Hitung yang me-render ulang halaman, supaya hitung tidak bergantung JS.

### 15.2 Daftar view

| File template | Isi wajib |
|---|---|
| `public/portal.html` | Daftar paket hotspot aktif, harga, durasi, tombol beli |
| `public/voucher.html` | Username, password, countdown, poster order |
| `wifi/portal.html` | Brand RTRWNET, paket captive, syarat jika ada |
| `wifi/payment.html` | QR atau instruksi, nominal, countdown expire, status polling |
| `wifi/voucher.html` | Password sekali tampil, peringatan simpan |
| `customer/login.html` | Form login pelanggan |
| `customer/check.html` | Tagihan, `paid_until`, garansi, saldo |
| `customer/invoice.html` | Detail invoice, periode, payable, metode bayar |
| `customer/payment_status.html` | Status pembayaran, poster QR tetap, tombol sudah bayar |
| `customer/account.html` | Akun persisten, saldo, riwayat alokasi |
| `customer/qris_unique.html` | QRIS unik, QR tetap, poster, tempo |
| `admin/login.html` | Form login admin |
| `admin/dashboard.html` | Angka §12.8, peringatan payload QRIS, retry gagal, apply burst gagal |
| `admin/customers.html` | Tabel dan form customer, kode tetap, saldo, garansi |
| `admin/packages.html` | Tabel dan form paket, tombol Hitung burst per paket |
| `admin/routers.html` | Tabel dan form router, password tidak pernah ditampilkan kembali |
| `admin/invoices.html` | Tabel dan form invoice, filter status |
| `admin/vouchers.html` | Tabel voucher, filter source, revoke |
| `admin/wifi_sessions.html` | Session captive, MAC, IP, status |
| `admin/analytics.html` | Ringkasan dan form export CSV |
| `admin/reconciliation.html` | Papan rekonsiliasi umum dan batch |
| `admin/qris_reconciliation.html` | Antrean claim, unmatched, form catat unmatched |
| `admin/settings.html` | Toggle fitur, status payload ter-mask, peringatan beda env, bagian Remote Modul 10 |
| `admin/burst.html` | Kalkulator, snippet, preset, journal, panel apply, modal diff |
| `admin/simulator.html` | Form Modul 6 dan 20 run |
| `admin/api_tester.html` | Form Modul 7 dan 20 run |
| `admin/nodara_dashboard.html` | Kartu online eligible, node merah tertinggi, sync, temuan, event terakhir |
| `admin/nodara_map.html` | Peta Leaflet, layer jalan/satelit, filter, panel mentitik dan assign |
| `admin/nodara_topology.html` | Pohon OLT-PON-ODC-ODP, status dan hitungan per node |
| `admin/nodara_nodes.html` | Tabel dan form node, induk, kode tampil, kapasitas, titik |
| `admin/nodara_unmapped.html` | Pelanggan belum ODP, belum titik, secret temuan dan aksinya |
| `admin/nodara_events.html` | Riwayat event dengan filter router, node, severity |
| `admin/nodara_integrations.html` | Kanal notifikasi, sumber OLT, perawatan, import/export CSV |
| `partials/header.html` | Brand, navigasi sesuai peran |
| `partials/footer.html` | Nama brand dan tahun |
| `partials/admin_menu.html` | Menu admin, sembunyi saat flag OFF |
| `partials/qris_poster.html` | Poster §15.3 |
| `partials/flash.html` | Flash message sukses dan error |
| `partials/pagination.html` | Pagination tabel admin, 25 baris per halaman |

Bagian Nodara di `admin/settings.html` menampilkan flag modul, notifikasi, dan OLT, interval polling, ambang merah, umur polling per router, dan peringatan jika kredensial polling masih memakai kredensial billing. Bagian Remote di halaman yang sama menampilkan:  flag ZeroTier test ON atau OFF dengan label **Remote test, belum terbukti** selama catatan spike kosong, alamat LAN dan WireGuard dari env, daftar CIDR tepercaya apply, dan form catatan hasil spike serta handshake WireGuard. Form ini hanya menulis settings key `remote.*` §11.6.

### 15.3 Layout poster QRIS

Poster adalah kartu vertikal lebar maksimum 420px:

1. Baris brand: logo `rnet.png` tinggi 40px, teks brand `R.NET WIFI`. Jika logo tidak ada, teks saja.
2. Teks `QRIS` besar, nama merchant dari payload, NMID ter-mask jika flag tampil.
3. QR code PNG dari `qr_data_uri`, ukuran tampil 280x280px, quiet zone putih cukup.
4. Nominal terkunci besar: `Rp150.015`.
5. Rincian kecil jika flag tampil: `Tagihan Rp150.000` dan `Kode unik 15`.
6. Instruksi 1 baris: `Scan dan bayar sesuai nominal, jangan diubah.`
7. Tanpa logo bank, tanpa meniru poster bank, tanpa hardcode NMID dan merchant.

Flag poster OFF berarti halaman menampilkan QR polos dan nominal teks, alur pembayaran tidak berubah.

### 15.4 Layout BurstCalc

1. Panel input: upload dan download Mbps dengan slider dan kotak angka, rasio burst, threshold, limit-at, burst-time, priority, nama profil.
2. Panel hasil: string rate-limit besar, ringkasan per arah, peringatan kuning jika ada, 6 snippet dengan tombol salin, tombol unduh `.rsc`.
3. Panel preset: daftar preset, simpan, muat, hapus, export, import. Preset terikat paket menampilkan nama paketnya.
4. Panel journal: 200 entri terakhir, kind calc, apply, restore, status, target, nilai lama dan baru, tombol restore pada apply sukses.
5. Panel apply: pilihan router, kind, daftar target dengan nilai sekarang, badge `Apply OFF` atau `Alamat tidak tepercaya` jika apply tidak boleh jalan dari jalur ini, tombol apply yang membuka modal diff.
6. Modal diff: target, router, nilai lama, nilai baru, peringatan dampak profil, checkbox tambahan khusus profil `default`, tombol batal dan terapkan. Tombol terapkan nonaktif selama request berjalan, supaya klik ganda tidak terkirim 2 kali dari UI, dan server tetap menjaga idempotensi.

### 15.5 Layout Nodara: dashboard, peta, topologi

1. **Dashboard Nodara:** kartu pelanggan online dari eligible, ODP hijau/kuning/merah/abu, daftar perhatian node merah tertinggi, banner sync putus atau gangguan massal, secret temuan belum terhubung, dan 20 event terakhir. Kartu yang sama ringkasnya tampil di dashboard billing.
2. **Peta:** peta memenuhi sisa layar, kontrol layer jalan dan satelit, filter router, status, wilayah, dan hanya offline. Marker ODP kotak berlabel kode tampil dan hitungan online, pelanggan lingkaran kecil, cluster pada zoom jauh. Klik ODP membuka panel berisi pelanggan di bawahnya, garis ke pelanggan bertitik, tombol assign, mentitik ODP, dan mode perawatan.
3. **Mentitik:** mode mentitik memilih pelanggan atau node dari daftar belum bertitik, lalu klik peta, tombol GPS saya, atau paste `lat,lng`. Panel menampilkan koordinat, akurasi GPS, usulan wilayah dan suffix yang bisa diedit, lalu simpan. Di jalur HTTP privat, tombol GPS nonaktif dengan penjelasan perlu HTTPS, klik dan paste tetap aktif.
4. **Topologi:** pohon indentasi OLT, PON, ODC, ODP dengan badge status dan `online/eligible`, bisa dilipat, node merah tertinggi terbuka otomatis. Klik node membuka panel yang sama dengan peta.
5. **Belum Terpetakan:** 3 antrean terpisah, pelanggan aktif tanpa ODP, pelanggan atau node tanpa titik, dan secret temuan dari router, masing-masing dengan aksi langsungnya. Angka antrean tampil sebagai badge menu.
6. Peta dan topologi memperbarui warna dan hitungan dari SSE tanpa reload, dan menampilkan umur data. Tanpa JS, halaman dashboard, node, event, dan daftar belum terpetakan tetap terbaca sebagai tabel server-side; peta memang membutuhkan JS dan menyatakan itu.


---

## 16. Security & Reliability v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): rate limit, header, token captive, CIDR, rotasi secret dari v1.1 + Nodara: secret_ref env tanpa database, viewer terbatas, webhook kanal HMAC + anti-redirect.

| Area | Kontrak |
|---|---|
| Password admin dan pelanggan | bcrypt cost 12, hash format Go `$2a$`. Password admin minimal 12 karakter, password portal minimal 8 karakter. Login gagal menjawab pesan umum yang sama untuk username salah dan password salah. |
| Enkripsi password router dan voucher | AES-256-GCM, kunci `ENCRYPTION_KEY` base64 32 byte. Format simpan: `v1:` + base64 standar dari nonce 12 byte acak diikuti ciphertext dan tag. AAD tetap `billas-secret-v1`. Dekripsi format lain ditolak. |
| Session | Cookie `billas_session`, HttpOnly, SameSite=Lax, Path=/, Max-Age 86400, `Secure` mengikuti skema request §16.4. Token 32 byte `crypto/rand` base64url, database hanya menyimpan SHA-256 hex token. Session expire 24 jam, rotate token dan CSRF setelah login. |
| CSRF | Token 32 byte per session, database menyimpan hash-nya, form field `_csrf`, fetch header `X-CSRF-Token`. Semua POST form dan API admin wajib, perbandingan constant-time. Webhook, cron, dan listener dikecualikan karena signature dan token sendiri. |
| Rate limit | Tabel §16.1, jendela tetap, bucket di `rate_limits`. |
| Webhook | Raw body dulu, batas 256 KiB, signature constant-time, idempotency, amount mismatch tidak auto-lunas. |
| SSRF API tester | URL dari config + whitelist path, tanpa redirect, timeout, mask secret. |
| Apply burst | Flag default OFF, CIDR tepercaya, diff, read-back, idempotensi, audit §12.9. |
| Polling Nodara | Read-only ke router, user polling terpisah dianjurkan dan dibatasi alamat container, kredensial terenkripsi sama seperti router. Modul 11 tidak punya jalur tulis ke RouterOS atau OLT. |
| Data lokasi | Titik GPS hanya admin/viewer Nodara, tidak ke portal, JSON publik, log, atau notifikasi. Viewer tanpa HP, alamat detail, IP sesi, dan data uang. |
| Secret kanal dan OLT | Hanya env `NODARA_SECRET_*`, database menyimpan `secret_ref` dan config non-secret. Secret tidak ke UI, log, outbox body, dan `/ready`. |
| SSRF Nodara | URL webhook, gateway WhatsApp, ntfy, geocoder, dan tiles hanya dari config admin/env, skema http/https, timeout, tanpa redirect ke alamat metadata cloud. Host OLT SNMP hanya dari data sumber OLT admin. |
| Upload CSV dan file ONU | Batas 5 MB, parse ketat, tidak dieksekusi, formula dinetralkan, laporan per baris. |
| Security header | Nilai persis §16.2. |
| IP klien | §16.4. Header forwarded hanya dipercaya dari sumber tunnel yang dikenal. |
| Secret di log | Payload QRIS, secret gateway, password router, password voucher, signature, token cron: tidak pernah dicetak. Masking di titik simpan untuk `simulator_runs` dan `api_tester_runs`. Journal burst tidak menyimpan secret. |
| Error ke pengguna | Pesan umum, detail hanya di log dengan request ID. Stack trace tidak ke browser. `APP_DEBUG=true` di production ditolak boot. |
| Timeout outbound | Gateway 15 detik, RouterOS dial 5 detik dan operasi 10 detik, API tester dari env. Tidak ada request yang bisa menggantung worker selamanya. |
| Retry | Backoff `RETRY_BACKOFF_BASE * 2^attempts` dengan jitter, batas `RETRY_MAX_ATTEMPTS`, status `dead` terlihat admin. Apply burst tidak masuk retry queue. |
| Backup | §11.5, drill restore wajib. |
| Batas RAM dan CPU | `GOMEMLIMIT=96MiB` di bawah batas container, `GOMAXPROCS=2` di MikroTik. Soft limit runtime, bukan pengganti batas container. |
| Update dependensi | `go.mod` dipin, update terjadwal, changelog driver SQLite dibaca sebelum naik versi. |

Reliability: panic di 1 handler tidak boleh menjatuhkan proses. Middleware recover mencatat panic dengan request ID dan menjawab 500. Panic di worker atau cron ditangkap per item, item gagal dicatat, loop lanjut. Proses yang mati sendiri di produksi adalah insiden.

### 16.1 Rate limit normatif

| Aksi | Batas | Bucket |
|---|---|---|
| Login admin | 5 per 15 menit | IP + username |
| Login pelanggan | 5 per 15 menit | IP + username |
| `POST /api/pay/create` | 10 per menit | IP |
| `POST /api/wifi/pay/create` | `WIFI_RATE_LIMIT_CREATE_PER_IP` per menit dan `WIFI_RATE_LIMIT_CREATE_PER_MAC` per menit | IP, MAC |
| Claim-paid | 5 per jam | Pelanggan |
| Burst calc | `BURST_RATE_LIMIT_CALC_PER_MIN` per menit | Admin |
| Burst apply dan restore | `BURST_RATE_LIMIT_APPLY_PER_MIN` per menit | Admin |
| Simulator dispatch | 20 per menit | Admin |
| API tester send | `API_TESTER_RATE_LIMIT_PER_MIN` per menit | Admin |
| Nodara mentitik dan assign | 120 per menit | Admin |
| Nodara suggest wilayah | 30 per menit | Admin |
| Nodara test kanal dan sinkron OLT | 5 per menit | Admin |
| Nodara SSE | 5 koneksi bersamaan | Sesi |
| Webhook provider | Tanpa rate limit aplikasi, batas body dan signature yang menjaga | Provider |

Rate limit yang terlampaui menjawab 429 dan `Retry-After` detik sampai jendela berikutnya. Login sukses menghapus bucket login username itu.

### 16.2 Security header normatif

```text
Content-Security-Policy: default-src 'self'; img-src 'self' data: https://tile.openstreetmap.org https://server.arcgisonline.com; style-src 'self'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
Referrer-Policy: same-origin
Permissions-Policy: camera=(), microphone=(), geolocation=(self)
Strict-Transport-Security: max-age=31536000; includeSubDomains
```

HSTS hanya dikirim pada request HTTPS. QR data URI membutuhkan `img-src data:`, itu alasan satu-satunya `data:` diizinkan. Melonggarkan CSP wajib lewat perubahan dokumen. Dua host tiles di `img-src` adalah pengecualian Modul 11 untuk peta; jika `NODARA_TILE_URL` atau URL satelit diganti ke host lain, CSP wajib diubah mengikuti host itu di perubahan yang sama, tidak dibuka menjadi `https:` umum. `geolocation=(self)` hanya mengizinkan halaman Billas sendiri meminta GPS, dan browser tetap meminta izin pengguna di HTTPS. Leaflet dimuat dari origin sendiri supaya `script-src 'self'` tidak dilonggarkan.

### 16.3 Format token captive

`session_token` = `base64url(payload) + "." + base64url(signature)` tanpa padding. Payload JSON: `{"router_id":1,"ssid":"RTRWNET","mac":"AA:BB:CC:DD:EE:FF","ip":"10.0.0.2","exp":1766000000,"nonce":"<16 hex>"}`. Signature HMAC-SHA256 memakai `SESSION_SECRET`. Verifikasi: pisah token, hitung ulang signature, bandingkan constant-time, cek `exp`, cek baris `captive_portal_sessions` dengan hash token masih pending atau ordered, cek SSID di `WIFI_ALLOWED_SSIDS`.

### 16.4 IP klien, skema request, dan CIDR tepercaya

Ini bagian yang membuat remote privat bisa login dan apply bisa dibatasi. Aturannya:

- Alamat sumber request diambil dari koneksi TCP. Di belakang cloudflared, `CF-Connecting-IP` hanya dipercaya jika request datang dari IP container cloudflared `172.29.18.3`. Di belakang Tailscale Funnel §17.7, `X-Forwarded-For` hanya dipercaya jika request datang dari container atau host Tailscale. Header forwarded dari sumber lain tidak dipercaya untuk rate limit, log, dan keputusan CIDR.
- Request dari DNAT LAN dan WireGuard tiba dengan alamat sumber asli admin, misalnya `192.168.88.10` atau `10.99.0.2`, karena DNAT RouterOS mempertahankan alamat sumber. Request dari ZeroTier test tiba dengan alamat sumber `172.29.18.5` karena masquerade di container zerotier §17.8.4.
- Skema request dianggap HTTPS hanya jika datang dari cloudflared dengan header proto https, atau dari Tailscale Funnel. Alamat privat LAN, WireGuard, dan ZeroTier adalah HTTP di dalam jalur terenkripsi atau LAN.
- Cookie session `Secure` hanya diset pada request HTTPS. Pada request privat HTTP, cookie tetap HttpOnly dan SameSite=Lax tanpa `Secure`, supaya browser mau mengirimnya kembali. Tanpa aturan ini login admin dari WireGuard dan ZeroTier akan terlihat berhasil lalu langsung terlempar keluar.
- HSTS hanya pada request HTTPS, mengikuti aturan yang sama.
- `APP_URL` tetap alamat publik HTTPS untuk callback gateway dan tautan pelanggan. Halaman admin memakai URL relatif, supaya alamat LAN, WireGuard, ZeroTier, dan publik semuanya bekerja tanpa mengganti env.
- Keputusan apply memakai alamat sumber hasil aturan di atas, dicocokkan ke `BURST_APPLY_TRUSTED_CIDRS`. Header forwarded tidak pernah bisa membuat alamat tidak tepercaya menjadi tepercaya.

### 16.5 Rotasi secret

- `ENCRYPTION_KEY`: rotasi berarti dekripsi semua password router dan voucher aktif dengan kunci lama, enkripsi ulang kunci baru, dalam 1 transaksi, lalu ganti env. Subcommand rotasi tidak ada, prosedur manual ini wajib diuji di staging sebelum dilakukan di produksi.
- `SESSION_SECRET`: menggantinya membatalkan session token captive yang belum dipakai. Session login tidak terpengaruh karena tokennya acak dan tersimpan hash.
- `CRON_TOKEN`: ganti env dan RouterOS Scheduler dalam jendela yang sama.
- Secret gateway: ganti di dashboard provider dan env, uji sandbox atau transaksi kecil, catat audit manual di README operasional.
- Auth key Tailscale dan network ZeroTier: rotasi di panel masing-masing, lalu ganti env sidecar. Identity ZeroTier yang bocor berarti member baru harus diotorisasi ulang dan identity lama dikeluarkan dari network.
- Secret kanal Nodara dan community SNMP OLT: ganti di layanan asal dan env `NODARA_SECRET_*`, restart, kirim pesan uji kanal atau sinkron OLT 1 kali. Password user polling router dirotasi seperti password router §16.5.

---

## 17. Docker amd64, Compose, MikroTik RouterOS 7 x86_64, Remote Testing, Scratch, Cloudflared v1.2

> **Status implementasi v1.2.0:** SEBAGIAN (kode): compose/Dockerfile/rsc dinaikkan v1.2.0 dan env Nodara siap; smoke CHR/bare metal §17.6 dan spike ZeroTier §17.8.5 ⬜ butuh perangkat.

### 17.1 Dockerfile app amd64

```dockerfile
FROM --platform=linux/amd64 golang:<versi-dipin> AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
    go build -trimpath -ldflags="-s -w" -o /out/billas ./cmd/billas

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/billas /billas
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/billas"]
CMD ["serve"]
```

Varian Alpine memakai binary yang sama persis dari stage build yang sama, hanya base runtime berbeda untuk debug. Membangun ulang binary dengan flag berbeda untuk varian debug dilarang, karena yang di-debug harus binary yang sama dengan produksi.

### 17.2 Compose

```yaml
services:
  billas:
    image: ghcr.io/<org>/billas-go:v1.2.0-amd64
    platform: linux/amd64
    container_name: billas
    restart: unless-stopped
    env_file: .env
    expose: ["8080"]
    volumes:
      - billas-data:/data
    networks: [billas-net]
    healthcheck:
      test: ["CMD", "/billas", "healthcheck"]
      interval: 30s
      timeout: 5s
      retries: 3

  billas-cloudflared:
    image: cloudflare/cloudflared:<versi-dipin>
    platform: linux/amd64
    container_name: billas-cloudflared
    restart: unless-stopped
    command: tunnel --no-autoupdate run
    environment:
      - TUNNEL_TOKEN=${CLOUDFLARE_TUNNEL_TOKEN}
    depends_on: [billas]
    networks: [billas-net]

volumes: { billas-data: {} }
networks: { billas-net: { driver: bridge } }
```

Log ke stdout, tidak ada volume log. Nama service `billas` hanya berlaku di jaringan Compose. Deploy di MikroTik mengikuti §17.6, tunnel mengarah ke IP veth container, bukan nama service.

`platform: linux/amd64` ditulis eksplisit di kedua service dan versi cloudflared dipin, sama dengan versi tar MikroTik §17.6.3. Tag `latest` dilarang di semua jalur, termasuk Compose dev yang dipakai menguji webhook: versi tunnel yang berubah diam-diam membuat hasil test tidak bisa dipercaya. Di host dev bukan amd64, Compose ini berjalan lewat emulasi dan hasilnya tidak membuktikan apa pun soal performa atau perilaku di CHR.

ZeroTier di Docker di luar router memakai profile terpisah di `docker-compose.test.yml`, tidak ikut `docker compose up` produksi:

```yaml
services:
  billas-zerotier:
    image: ghcr.io/<org>/billas-zerotier:<versi-zerotier>-amd64
    platform: linux/amd64
    container_name: billas-zerotier
    profiles: ["remote-test"]
    restart: "no"
    cap_add: [NET_ADMIN]
    devices: ["/dev/net/tun:/dev/net/tun"]
    environment:
      - ZT_NETWORK_ID=${ZT_NETWORK_ID}
      - ZT_ALLOWED_MEMBER_IP=${ZT_ALLOWED_MEMBER_IP}
      - ZT_TARGET_HOST=billas
      - ZT_TARGET_PORT=8080
      - ZT_FORWARD_WINBOX=false
    volumes:
      - billas-zerotier-data:/var/lib/zerotier-one
    networks: [billas-net]
volumes: { billas-zerotier-data: {} }
```

### 17.3 Urutan deploy pertama di Docker amd64

1. Siapkan `.env` dari `.env.example`, isi secret, `APP_URL`, gateway sandbox lebih dulu.
2. Tarik image app dan cloudflared amd64 versi dipin, cek `docker image inspect` keduanya `Architecture` = `amd64`, buat volume `billas-data`, pastikan UID 1000 bisa menulis.
3. Jalankan `billas migrate`, lalu `billas admin-create`.
4. Nyalakan app, cek `billas version` mencetak `linux/amd64`, lalu `/health` dan `/ready`.
5. Nyalakan cloudflared, cek hostname publik membuka portal.
6. Buat router, paket, customer uji. Uji webhook sandbox 1 provider.
7. Isi payload QRIS, `billas qris-inspect`, assign kode tetap, scan QR uji.
8. Buka `/admin/burst`, cocokkan contoh normatif 5M/10M, simpan 1 preset. Apply tetap OFF.
9. Pasang RouterOS Scheduler cron, cek ringkasan cron jalan.
10. Ganti gateway ke production 1 provider, transaksi nominal kecil nyata, baru provider berikutnya.

### 17.4 Rebuild dan update

Fitur dan template masuk binary, jadi setiap perubahan adalah rebuild image. Langkahnya: commit, CI test dan build native amd64, tag semver baru berakhiran `-amd64`, hasilkan tar amd64 dan `SHA256SUMS`, backup database, deploy image atau tar baru, jalankan `billas migrate` jika ada migrasi skema, restart, cek `billas version` dan `/ready`. Update di MikroTik mengikuti §17.6.7, rollback versi ada di §23.3.

### 17.5 Lingkungan uji

`docker-compose.test.yml` di host amd64 menjalankan app dengan database uji terpisah, port lokal beda, `WORKER_ENABLED=false` untuk test HTTP murni atau worker nyala untuk test antrean, gateway sandbox, dan MikroTik lab. Remote testing memakai Tailscale Funnel §17.7 supaya `APP_URL` dan URL webhook sandbox tidak berubah tiap restart, dan profile ZeroTier §17.2 untuk uji remote test di luar router. Lingkungan uji tidak pernah menyentuh database produksi, tidak pernah push ke router produksi, tidak pernah apply burst ke router produksi, tidak pernah menerima webhook produksi. Ini pagar, bukan saran.

### 17.6 Deploy di MikroTik RouterOS 7 x86_64 sendiri (CHR dan bare metal)

Billas v1.2 resmi di-deploy langsung di MikroTik x86_64 yang sama dengan router yang dikelolanya. Jalur deploy-nya hanya container manual lewat menu `/container` dengan file tar amd64, bukan Docker Compose. Alasannya deterministik: IP container tetap, firewall jelas, secret tidak masuk file contoh, dan deploy tetap bisa jalan saat registry tidak terjangkau.

#### 17.6.1 Matriks target dan gerbang arsitektur

| Target | `architecture-name` | Paket `container` | Image dan tar | Status |
|---|---|---|---|---|
| CHR x86_64 di VMware, KVM, Hyper-V, VirtualBox | `x86_64` | Extra packages `x86`, versi sama dengan RouterOS | `linux/amd64`, `billas-v1.2.0-linux-amd64.tar` | **Resmi, target utama** |
| RouterOS x86_64 bare metal di PC atau server | `x86_64` | Extra packages `x86`, versi sama dengan RouterOS | `linux/amd64`, tar yang sama persis | **Resmi** |
| Router arm64 dan ARM 32-bit | `arm64` atau `arm` | Bukan paket versi ini | Tidak dibuat | Tidak didukung v1.2 |
| MIPS, PPC, TILE, x86 32-bit | Lainnya | Tidak ada jalur container versi ini | Tidak dibuat | Tidak bisa deploy |

Satu tar yang sama dipakai CHR dan bare metal. Tidak ada tar khusus VMware dan tidak ada tar khusus PC. Yang beda hanya persiapan perangkat §17.6.2.

Cek gerbang sebelum apa pun di-upload:

```routeros
/system/resource/print
/system/package/print
/system/device-mode/print
/disk/print
/ip/dns/print
/system/ntp/client/print
/system/clock/print
```

Syarat lolos semuanya:

- `architecture-name` terbaca `x86_64`. Selain itu berhenti, §0.2.
- RouterOS 7.24 atau lebih baru. Versi di bawah itu bukan target versi ini. Upgrade RouterOS dan deploy Billas pertama tidak dilakukan di jendela yang sama.
- Paket `container` dari extra packages `x86` dengan versi sama persis dengan RouterOS sudah terpasang.
- Profil CPU, RAM, dan disk memenuhi §0.5.
- DNS container ada, dari `/ip/dns` atau parameter `dns=` container. Tanpa DNS container bisa gagal start.
- Jam router sinkron NTP dan zona waktu benar. Webhook, session, invoice, dan isolir semuanya sensitif waktu.
- Hanya image Billas hasil CI sendiri, image resmi `cloudflare/cloudflared` amd64, dan image `billas-zerotier` rakitan sendiri dari binary resmi yang boleh jalan di produksi, ditambah image resmi `tailscale/tailscale` amd64 khusus node testing §17.7 yang dimatikan saat tidak dipakai. Container yang kompromi di RouterOS berarti router ikut kompromi, jadi image pihak ketiga lain dilarang di router produksi yang sama. Khusus ZeroTier, image komunitas siap pakai tidak dipakai, rakitan sendiri §17.8.3 supaya isi dan entrypoint-nya bisa diaudit.

#### 17.6.2 Persiapan perangkat: CHR, bare metal, disk, dan device-mode

**CHR.** Tiga hal yang paling sering membuat deploy CHR gagal sebelum container pertama dibuat:

1. **Disk bawaan 128 MiB.** Image CHR awal hanya sekitar 128 MiB. Itu disk sistem, bukan tempat container. Layout resmi versi ini adalah 2 disk virtual: disk sistem CHR dan disk virtual kedua khusus container dan data Billas, 16-32 GiB sesuai profil §0.5. Disk kedua ditambahkan dari hypervisor, lalu diformat ext4 lewat menu `/disk` di RouterOS dan diverifikasi ter-mount. Layout 1 disk hanya boleh jika disk sistem memang sudah diperbesar sebelum CHR pertama kali boot dan ruang bebasnya terbukti ≥ 16 GiB, dan risikonya dicatat: disk penuh oleh container ikut mengancam sistem router.
2. **Lisensi dan interface.** Cek level lisensi CHR sebelum produksi. Level free membatasi kecepatan upload per interface, dan tunnel billing ikut lewat interface WAN yang sama dengan traffic pelanggan. Billing tetap jalan di lab, tetapi klaim produksi di atas lisensi yang membatasi WAN adalah keputusan sadar yang wajib tercatat, bukan kejutan sesudah deploy.
3. **NIC virtual.** Interface CHR memakai adapter yang didukung baik RouterOS, misalnya vmxnet3 di VMware atau virtio-net di KVM, supaya CPU host tidak habis untuk emulasi NIC. Container Billas sendiri tidak butuh vNIC tambahan, veth-nya internal §17.6.4.

Host VM adalah bagian dari desain, bukan urusan di luar dokumen: VM wajib autostart sesudah host boot, host wajib punya UPS atau prosedur shutdown bersih, dan snapshot VM **bukan** backup Billas. Snapshot yang di-restore mengembalikan database, secret, token tunnel, identity ZeroTier, dan jam ke masa lalu sekaligus. Clone VM yang dinyalakan bersamaan dengan aslinya membuat 2 Billas dan 2 member ZeroTier dengan identitas yang sama. Keduanya dilarang sebagai prosedur operasional, §17.6.7.

**Bare metal.** PC atau server yang boot RouterOS x86_64 langsung. Syarat tambahannya: NIC terbaca dan stabil di RouterOS versi target, disk container sebaiknya SSD terpisah dari disk sistem, dan ada akses konsol lokal untuk cold reboot device-mode. USB flash disk bukan disk produksi untuk database uang: lambat, gampang tercabut, dan umur tulisnya pendek. Jika hanya ada 1 SSD, layout 1 disk mengikuti aturan ruang bebas yang sama seperti CHR.

**Disk container.** Contoh di dokumen ini memakai nama `disk2`, maksudnya disk kedua untuk container. Nama nyata wajib diambil dari `/disk/print`, bisa berbeda di CHR dan bare metal. Aturannya:

- Format ext4. Filesystem lain yang dikenal RouterOS tidak diuji versi ini dan tidak diklaim.
- Ruang bebas sebelum deploy ≥ 8 GiB, rekomendasi 16 GiB atau lebih. Hitungannya: tar dan root-dir container produksi, layer, `tmpdir` saat ekstrak, database, backup lokal, root-dir versi lama untuk rollback, dan ruang sidecar remote test saat dipakai.
- `root-dir`, `tmpdir`, `layer-dir`, mount `/data`, mount identity ZeroTier, dan file tar semuanya di disk container ini, bukan di disk sistem.
- Kecepatan disk diuji `/disk/test`. Acuan sehatnya sekitar 100 MB/s sequential dan 10K random IOPS. Di bawah itu SQLite WAL dan ekstrak tar terasa lambat, dan penyebabnya disk atau storage host, bukan Billas.
- Format disk hanya untuk disk baru atau disk yang memang boleh dihapus. Perintah format tidak ditulis sebagai langkah copy-paste di dokumen ini supaya tidak ada yang menjalankannya ke disk yang salah.

**Device-mode.** Jika `/system/device-mode/print` masih menunjukkan `container=no`, aktifkan:

```routeros
/system/device-mode/update container=yes
```

Di x86 tidak ada tombol reset fisik seperti router kecil. Konfirmasinya cold reboot: di CHR, stop VM lalu start lagi dari hypervisor. Di bare metal, matikan daya lalu nyalakan. Reboot lunak biasa membatalkan perubahan. Konfirmasi wajib dilakukan dalam jendela waktu yang diberikan RouterOS sesudah perintah, jadi perintah ini hanya dijalankan saat akses host atau konsol dan jendela downtime sudah siap. Export konfigurasi dan backup database router dibuat sebelum langkah ini.

#### 17.6.3 Build dan artifact amd64

CI native amd64 wajib menghasilkan dan memverifikasi 4 artifact pada setiap rilis, yang ketiga dan keempat khusus testing dan remote test:

```bash
docker buildx build --platform linux/amd64 \
  -t ghcr.io/<org>/billas-go:v1.2.0-amd64 \
  --output type=docker,dest=billas-v1.2.0-linux-amd64.tar .

docker pull --platform linux/amd64 cloudflare/cloudflared:<versi-dipin>
docker save cloudflare/cloudflared:<versi-dipin> \
  -o cloudflared-<versi>-linux-amd64.tar

docker pull --platform linux/amd64 tailscale/tailscale:<versi-dipin>
docker save tailscale/tailscale:<versi-dipin> \
  -o tailscale-<versi>-linux-amd64.tar

docker buildx build --platform linux/amd64 \
  -t ghcr.io/<org>/billas-zerotier:<versi-zerotier>-amd64 \
  --output type=docker,dest=billas-zerotier-<versi>-linux-amd64.tar \
  docker/zerotier

sha256sum *.tar > SHA256SUMS
```

Verifikasi artifact sebelum upload ke router: `docker image inspect` setiap image memuat `Architecture` = `amd64`, `billas version` dari image app mencetak `linux/amd64`, checksum tar cocok dengan `SHA256SUMS`. Tar yang checksum-nya tidak cocok tidak di-upload, titik.

#### 17.6.4 Topologi jaringan normatif

```text
bridge-billas 172.29.18.1/24 (gateway, alamat router dari container)
├── veth-billas      172.29.18.2/24  container billas, port 8080
├── veth-cloudflared 172.29.18.3/24  container billas-cloudflared
├── veth-tailscale   172.29.18.4/24  container billas-tailscale, testing
└── veth-zerotier    172.29.18.5/24  container billas-zerotier, remote test + TUN
```

Aturan topologi:

- Subnet `172.29.18.0/24` wajib tidak tabrakan dengan LAN, PPPoE pool, hotspot pool, WireGuard `10.99.0.0/24`, dan network ZeroTier. Jika tabrakan di perangkat nyata, subnet diganti 1 kali di semua tempat dan dicatat, bukan ditambal per container.
- App mengakses RouterOS API ke `172.29.18.1` port 8728 atau 8729. User API `billing-api` dibatasi `address=172.29.18.2/32`.
- Cloudflared mengarah ke `http://172.29.18.2:8080`. Tailscale Funnel mengarah ke alamat yang sama §17.7. ZeroTier test DNAT ke alamat yang sama §17.8.4.
- Container tidak boleh menjangkau LAN pelanggan, pool PPPoE, dan pool hotspot. Firewall forward dari `172.29.18.0/24` ke range privat lain di-drop, kecuali pengecualian tertulis ZeroTier §17.8.4 dan Winbox test jika dinyalakan.
- Container boleh outbound HTTPS ke gateway dan Cloudflare, DNS, dan NTP. Container ZeroTier boleh outbound UDP 9993 dan fallback TCP. Outbound lain dari subnet container di-drop dan di-log secukupnya.
- Port 8080 app tidak di-DNAT dari WAN. Satu-satunya DNAT masuk ke app adalah LAN admin dan WireGuard port 8081 §17.8.2.

#### 17.6.5 Persiapan jaringan RouterOS

Contoh normatif, sesuaikan nama interface LAN dan WAN dengan perangkat, jangan copy membabi buta:

```routeros
/interface/bridge/add name=bridge-billas comment="Billas container"
/ip/address/add address=172.29.18.1/24 interface=bridge-billas comment="Billas gateway"

/interface/veth/add name=veth-billas address=172.29.18.2/24 gateway=172.29.18.1
/interface/veth/add name=veth-cloudflared address=172.29.18.3/24 gateway=172.29.18.1
/interface/veth/add name=veth-tailscale address=172.29.18.4/24 gateway=172.29.18.1
/interface/veth/add name=veth-zerotier address=172.29.18.5/24 gateway=172.29.18.1

/interface/bridge/port/add bridge=bridge-billas interface=veth-billas
/interface/bridge/port/add bridge=bridge-billas interface=veth-cloudflared
/interface/bridge/port/add bridge=bridge-billas interface=veth-tailscale
/interface/bridge/port/add bridge=bridge-billas interface=veth-zerotier

/user/group/add name=billing-api policy=api,read,write,test
/user/add name=billing-api group=billing-api password="ganti-kuat" address=172.29.18.2/32
/ip/service/set api disabled=no port=8728 address=172.29.18.2/32
```

Policy user API sengaja sempit: `api,read,write,test`. Tidak ada `ftp`, `winbox`, `ssh`, `policy`, dan `sensitive`. Apply burst memakai user yang sama, karena write profil memang sudah dibutuhkan billing. Jika apply tidak pernah dinyalakan, policy tetap sama, tidak ada user API kedua yang lebih kuat yang menunggu dipakai.

Firewall input dan forward normatif ditulis lengkap di §17.8.4 bersama pengecualian remote, supaya tidak ada 2 daftar firewall yang berbeda di dokumen yang sama.

#### 17.6.6 Env, mount, dan membuat container

Env list dibuat dari terminal admin, secret tidak ditulis di dokumen dan repo:

```routeros
/container/envs/add list=billas-env key=APP_ENV value=production
/container/envs/add list=billas-env key=APP_URL value=https://billing.example.id
/container/envs/add list=billas-env key=TZ value=Asia/Jakarta
/container/envs/add list=billas-env key=DB_PATH value=/data/billas.db
/container/envs/add list=billas-env key=GOMEMLIMIT value=96MiB
/container/envs/add list=billas-env key=GOMAXPROCS value=2
/container/envs/add list=billas-env key=FEATURE_BURSTCALC value=true
/container/envs/add list=billas-env key=FEATURE_BURST_APPLY value=false
/container/envs/add list=billas-env key=FEATURE_NODARA value=true
/container/envs/add list=billas-env key=FEATURE_NODARA_NOTIFY value=false
/container/envs/add list=billas-env key=FEATURE_NODARA_OLT value=false
/container/envs/add list=billas-env key=BURST_APPLY_TRUSTED_CIDRS value="192.168.88.0/24,10.99.0.2/32,172.29.18.5/32"
# Secret Bab 10 ditambah dengan pola yang sama dari terminal admin:
# ENCRYPTION_KEY, SESSION_SECRET, CRON_TOKEN, kredensial gateway,
# payload QRIS, MIKROTIK_PASS, NODARA_SECRET_* jika kanal atau OLT aktif.
# Tidak ditulis di file contoh.
```

Mount dan container:

```routeros
/container/mounts/add list=billas-mounts src=disk2/billas-data dst=/data
/container/mounts/add list=zerotier-mounts src=disk2/billas/zerotier-data dst=/var/lib/zerotier-one

/container/add file=disk2/billas-v1.2.0-linux-amd64.tar interface=veth-billas \
  root-dir=disk2/billas-root tmpdir=disk2/tmp envlist=billas-env \
  mounts=billas-mounts logging=yes start-on-boot=yes \
  memory-high=128MiB memory-max=192MiB swap-max=0 comment=billas

/container/add file=disk2/cloudflared-<versi>-linux-amd64.tar interface=veth-cloudflared \
  root-dir=disk2/cloudflared-root tmpdir=disk2/tmp envlist=cloudflared-env \
  logging=yes start-on-boot=yes \
  memory-high=48MiB memory-max=96MiB swap-max=0 comment=billas-cloudflared
```

Container ZeroTier dan Tailscale dibuat dengan pola yang sama di §17.8.4 dan §17.7.4, `start-on-boot=no` untuk keduanya.

Urutan nyala pertama: buat container app dalam keadaan berhenti, jalankan `billas migrate` dan `billas admin-create` lewat shell container varian debug atau perintah container sekali jalan, nyalakan app, cek `billas version`, `/health`, `/ready`, baru nyalakan cloudflared. Apply burst dinyalakan paling akhir, sesudah verifikasi target dummy §18.3, dengan mengubah env `FEATURE_BURST_APPLY=true` dan restart container app. Menyalakan apply bukan bagian deploy pertama. Notifikasi dan OLT Nodara juga mati pada deploy pertama dan hanya menyala sesudah gerbang §21.5.

#### 17.6.7 Update, rollback, dan backup di MikroTik x86

Update: backup database, upload tar baru, buat container baru dengan root-dir baru dan veth yang sama dalam keadaan berhenti, hentikan container lama, jalankan migrate dari container baru, nyalakan container baru, cek version dan `/ready`, simpan container lama berhenti selama masa rollback. Rollback: hentikan container baru, nyalakan container lama, database hanya di-rollback dari backup jika migrasi skema tidak kompatibel mundur.

Snapshot VM bukan backup dan clone tidak boleh hidup bersamaan dengan aslinya §17.6.2. Backup yang sah adalah file database hasil `billas backup`, export konfigurasi RouterOS, dan salinan folder identity ZeroTier, disimpan di luar router.

#### 17.6.8 Scheduler cron, healthcheck, dan troubleshooting

```routeros
/system/scheduler/add name=billas-cron interval=1m \
  on-event="/tool/fetch url=\"http://172.29.18.2:8080/internal/cron/run\" http-method=post http-header-field=\"X-Cron-Token: ganti-token\" output=none" \
  comment="Billas cron"
```

Healthcheck container memakai subcommand `billas healthcheck` yang memanggil `/health` lokal dan keluar dengan kode non-nol jika gagal. Container yang healthcheck-nya gagal berulang tidak di-restart membabi buta, log-nya dibaca lebih dulu.

Troubleshooting urut dari yang paling sering: container tidak start karena DNS, root-dir penuh, tar salah arsitektur, env secret invalid, database terkunci proses lama, jam router melompat, cloudflared token salah, API user address tidak cocok, polling Nodara sync putus karena user monitoring belum dibuat atau address-nya salah, tiles peta tidak tampil karena CSP belum mengikuti host tiles env. Setiap gejala dicatat di README operasional dengan perintah ceknya.

---

### 17.7 Opsi testing remote: Tailscale Funnel (alamat tetap)

Tailscale Funnel adalah jalur testing webhook, bukan jalur produksi dan bukan jalur admin utama. Gunanya 1: alamat HTTPS tetap untuk callback sandbox saat `cloudflared` quick tunnel berganti alamat setiap restart. Quick tunnel `trycloudflare.com` tidak dipakai untuk webhook yang alamatnya harus didaftarkan di dashboard provider.

#### 17.7.1 Syarat tailnet, sekali saja

1. Buat tailnet, aktifkan MagicDNS dan HTTPS certificates.
2. Aktifkan Funnel untuk node testing lewat ACL `nodeAttrs` dengan `funnel` untuk target node itu.
3. Buat auth key sekali pakai atau reusable terbatas untuk node testing, simpan sebagai `TS_AUTHKEY` di env sidecar saja.
4. Catat hostname node, bentuknya `<node>.<tailnet>.ts.net`. Hostname ini yang didaftarkan sebagai callback sandbox.

#### 17.7.2 Syarat alamat tidak berubah

Alamat Funnel tetap selama nama node dan nama tailnet tidak berubah dan state Tailscale persisten. State wajib di volume atau folder mount persisten, bukan hanya root-dir hasil ekstrak image. Menghapus state berarti node baru dan hostname bisa berubah. `APP_URL` lingkungan uji diisi hostname Funnel ini, dan callback sandbox provider menunjuk ke `https://<node>.<tailnet>.ts.net/api/webhook/<provider>`.

#### 17.7.3 Jalur A: Funnel dari laptop atau PC dev, paling mudah

```bash
tailscale funnel --bg --https=443 http://127.0.0.1:8080
tailscale funnel status
```

App dev jalan lokal port 8080, Funnel meneruskan HTTPS publik ke port itu. Jalur ini untuk dev harian, tidak menyentuh router produksi.

#### 17.7.4 Jalur B: container Tailscale sidecar, Compose dan MikroTik

Di Compose test, service `tailscale` profile `testing`, image `tailscale/tailscale:<versi-dipin>` platform `linux/amd64`, state di volume `billas-tailscale-data`, serve config menunjuk `http://billas:8080`, Funnel dinyalakan dari serve config. Di MikroTik, container dari `tailscale-<versi>-linux-amd64.tar`, interface `veth-tailscale` `172.29.18.4`, root-dir dan state di `disk2`, `start-on-boot=no`, `memory-high=64MiB`, `memory-max=128MiB`, `swap-max=0`, serve config menunjuk `http://172.29.18.2:8080`.

Container Tailscale dimatikan saat tidak testing. Funnel yang dibiarkan menyala adalah pintu publik kedua ke billing yang tidak tercatat di desain produksi, dan itu dilarang.

#### 17.7.5 Aturan pakai dan batas Funnel

- Hanya database uji, gateway sandbox, router lab. Tidak pernah database produksi dan tidak pernah apply burst ke router produksi lewat Funnel.
- Alamat sumber request Funnel tidak masuk `BURST_APPLY_TRUSTED_CIDRS`. Apply dari Funnel wajib menjawab 403, dan itu ditest.
- Batas Funnel mengikuti kebijakan Tailscale saat dipakai, termasuk port dan bandwidth. Jika batas berubah, jalur testing ini ditinjau ulang, produksi tidak terpengaruh.

### 17.8 Remote admin terpadu: LAN, WireGuard native, ZeroTier test

#### 17.8.1 Peta jalur dan aturan main

| Kebutuhan | Jalur resmi | Yang dilarang |
|---|---|---|
| Pelanggan dan webhook produksi | Cloudflare Tunnel bernama §17.6 | Membuka port app ke WAN |
| Webhook sandbox alamat tetap | Tailscale Funnel §17.7 | Quick tunnel untuk callback terdaftar |
| Admin dari LAN | DNAT LAN port 8081 §17.8.2 | Login admin dari pool pelanggan |
| Admin dari luar, IP publik atau port forward bisa | WireGuard native `wg-admin` §17.8.2 | Winbox dan WebFig dibuka ke WAN |
| Admin dari luar, WAN di belakang CGNAT | ZeroTier container remote test §17.8.3 | Mengklaim jalan sebelum spike §17.8.5 lulus |
| Apply burst | LAN, WireGuard, atau ZeroTier test yang sudah lulus, semua lewat CIDR tepercaya | Apply dari hostname publik dan Funnel |

#### 17.8.2 LAN admin dan WireGuard native, jalur privat utama

WireGuard di RouterOS x86 adalah fitur native, tidak butuh package tambahan dan tidak butuh container. Ini jalur privat utama. ZeroTier test adalah cadangan untuk CGNAT, bukan pengganti WireGuard yang sudah handshake.

```routeros
/interface/wireguard/add name=wg-admin listen-port=13231 comment="Admin privat"
/ip/address/add address=10.99.0.1/24 interface=wg-admin
/interface/wireguard/peers/add interface=wg-admin \
  public-key="<public-key-hp>" allowed-address=10.99.0.2/32 \
  comment="HP admin"

/ip/firewall/nat/add chain=dstnat in-interface=wg-admin protocol=tcp \
  dst-port=8081 action=dst-nat to-addresses=172.29.18.2 to-ports=8080 \
  comment="Billas admin via WireGuard"
/ip/firewall/nat/add chain=dstnat in-interface=bridge-lan src-address=192.168.88.0/24 \
  protocol=tcp dst-port=8081 action=dst-nat \
  to-addresses=172.29.18.2 to-ports=8080 \
  comment="Billas admin via LAN"
```

Aturan WireGuard:

- Private key router dibuat RouterOS, private key HP tidak pernah masuk dokumen, repo, dan chat. Public key saja yang ditulis di konfigurasi.
- `allowed-address` per peer sesempit mungkin, HP admin `10.99.0.2/32`. Peer tidak boleh mengiklankan subnet LAN.
- Port UDP `13231` dibuka di firewall input hanya untuk WireGuard. Jika WAN di belakang CGNAT dan tidak ada port forward, handshake memang tidak akan terjadi, dan itu kondisi yang membuat ZeroTier test relevan, bukan alasan membuka port lain.
- Winbox lewat WireGuard membuka alamat `10.99.0.1`. WebFig dan Winbox tidak dibuka ke WAN.
- Bukti handshake adalah `latest-handshake` peer terisi dari data seluler, bukan dari WiFi LAN yang sama. Catatan tanggalnya boleh diisi di settings `remote.wireguard_last_handshake`.

#### 17.8.3 ZeroTier container rakitan sendiri, fitur remote test

Kenapa container: package `zerotier` RouterOS tidak tersedia untuk x86 §0.2, jadi tidak ada interface native. Kenapa rakitan sendiri: image komunitas siap pakai tidak bisa diaudit isinya, sedangkan container ini berpotensi `privileged=yes` dan memegang identity network. Rakitannya hanya binary resmi `zerotier-one` ditambah `iproute2` dan `iptables` untuk entrypoint.

`docker/zerotier/Dockerfile` normatif:

```dockerfile
FROM --platform=linux/amd64 debian:bookworm-slim
ARG ZEROTIER_VERSION=<versi-dipin>
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates curl gnupg iproute2 iptables \
 && curl -fsSL https://install.zerotier.com/ | bash \
 && apt-get purge -y curl gnupg \
 && rm -rf /var/lib/apt/lists/*
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
VOLUME ["/var/lib/zerotier-one"]
ENTRYPOINT ["/entrypoint.sh"]
```

Versi ZeroTier dipin dan dicatat di nama image. Script instalasi resmi yang di-pipe ke bash wajib diverifikasi checksum atau diganti paket `.deb` resmi versi dipin saat implementasi, dan pilihan itu dicatat di README. Image dibangun native amd64 di CI yang sama, tar-nya ikut `SHA256SUMS` §17.6.3.

`entrypoint.sh` normatif, perilaku yang wajib, bukan contoh yang boleh diubah diam-diam:

1. Baca `ZT_NETWORK_ID`, `ZT_ALLOWED_MEMBER_IP`, `ZT_TARGET_HOST` default `172.29.18.2`, `ZT_TARGET_PORT` default `8080`, `ZT_FORWARD_WINBOX` default `false`. `ZT_NETWORK_ID` kosong berarti keluar dengan error jelas, bukan jalan tanpa network.
2. Nyalakan `zerotier-one` dengan home `/var/lib/zerotier-one`, tunggu `zerotier-cli info` menjawab.
3. Join network `ZT_NETWORK_ID`. Join berulang saat identity sudah member harus idempotent.
4. Tunggu interface TUN ZeroTier muncul dan alamat member terpasang, batas tunggu 120 detik, log status tiap 10 detik tanpa mencetak secret.
5. Pasang aturan iptables idempotent, cek dulu dengan `-C` sebelum `-A`:
   - DNAT TCP port 8080 dari interface TUN ke `ZT_TARGET_HOST:ZT_TARGET_PORT`, hanya sumber `ZT_ALLOWED_MEMBER_IP` jika terisi.
   - DNAT TCP port 8291 ke `172.29.18.1:8291` hanya jika `ZT_FORWARD_WINBOX=true` dan sumber sama.
   - Masquerade keluar `veth-zerotier` supaya balasan app kembali lewat container.
   - Forward lain dari TUN di-drop.
6. Trap SIGTERM: hapus aturan yang dipasang, hentikan `zerotier-one`, keluar bersih.
7. Jika TUN tidak bisa dibuat, log error apa adanya dan keluar non-nol. Entrypoint tidak boleh menyembunyikan kegagalan TUN dengan tetap hidup tanpa forwarding.

Identity hidup di mount `disk2/billas/zerotier-data` ke `/var/lib/zerotier-one`. Folder ini dicadangkan terpisah dari backup database. Container dibuat ulang dengan mount yang sama wajib menghasilkan member ID yang sama. Member ID yang berubah setiap container dibuat ulang berarti mount salah dan spike gagal.

Di panel ZeroTier Central, network dibuat privat, member container dan HP diotorisasi manual, flow rules membatasi member HP hanya ke alamat member container port 8080 dan, jika Winbox test dinyalakan, port 8291. Member lain tidak boleh menjangkau container. `ZT_ALLOWED_MEMBER_IP` adalah pagar kedua di dalam container, bukan pengganti flow rules.

#### 17.8.4 Container, firewall, dan pengecualian tertulis

```routeros
/container/envs/add list=zerotier-env key=ZT_NETWORK_ID value=<network-id>
/container/envs/add list=zerotier-env key=ZT_ALLOWED_MEMBER_IP value=<ip-member-hp>
/container/envs/add list=zerotier-env key=ZT_TARGET_HOST value=172.29.18.2
/container/envs/add list=zerotier-env key=ZT_TARGET_PORT value=8080
/container/envs/add list=zerotier-env key=ZT_FORWARD_WINBOX value=false

/container/add file=disk2/billas-zerotier-<versi>-linux-amd64.tar \
  interface=veth-zerotier root-dir=disk2/zerotier-root tmpdir=disk2/tmp \
  envlist=zerotier-env mounts=zerotier-mounts logging=yes \
  start-on-boot=no memory-high=64MiB memory-max=128MiB swap-max=0 \
  comment=billas-zerotier
```

Parameter `privileged=yes` hanya ditambah jika spike §17.8.5 membuktikan TUN gagal tanpanya, dan penambahan itu dicatat di catatan spike serta README operasional. Urutan coba selalu tanpa privileged lebih dulu.

Firewall normatif subnet container dan remote, urutan rule dijaga:

```routeros
# Input ke router
/ip/firewall/filter/add chain=input in-interface=wg-admin protocol=udp \
  dst-port=13231 action=accept comment="WireGuard admin"
/ip/firewall/filter/add chain=input src-address=172.29.18.2 protocol=tcp \
  dst-port=8728,8729 action=accept comment="Billas API ke router"
/ip/firewall/filter/add chain=input src-address=172.29.18.0/24 \
  action=drop comment="Container tidak ke layanan router lain"

# Forward container keluar
/ip/firewall/filter/add chain=forward src-address=172.29.18.5 protocol=udp \
  dst-port=9993 action=accept comment="ZeroTier test UDP"
/ip/firewall/filter/add chain=forward src-address=172.29.18.0/24 \
  dst-address=192.168.88.0/24 action=drop comment="Container tidak ke LAN"
/ip/firewall/filter/add chain=forward src-address=172.29.18.0/24 \
  dst-address=10.99.0.0/24 action=drop comment="Container tidak ke WireGuard"
/ip/firewall/filter/add chain=forward src-address=172.29.18.0/24 \
  out-interface-list=WAN action=accept comment="Container outbound internet"
```

Range pool PPPoE dan hotspot nyata wajib ditambah sebagai drop yang sama polanya dengan LAN. Pengecualian tertulis satu-satunya: container ZeroTier ke app `172.29.18.2:8080` di dalam subnet container yang sama, dan Winbox test `172.29.18.1:8291` hanya saat `ZT_FORWARD_WINBOX=true`. Di luar itu tidak ada pengecualian diam-diam.

Nama VETH wajib `veth-zerotier`. Nama berawalan `zt` dilarang §2, karena interface seperti itu diabaikan ZeroTier dan member terlihat offline walaupun container jalan.

#### 17.8.5 Gerbang spike ZeroTier, syarat naik status

ZeroTier berstatus **remote test** sampai semua bukti berikut lulus di CHR atau PC lab dengan versi RouterOS yang sama persis dengan produksi, lalu diulang 1 kali di perangkat produksi. Hasilnya ditulis admin di settings `remote.zerotier_last_spike` dan README operasional, lengkap dengan tanggal, versi RouterOS, versi image, dan perlu privileged atau tidak.

1. Container start, log entrypoint bersih, `zerotier-cli info` online.
2. Member container muncul di panel, diotorisasi, dapat alamat member, status online.
3. Interface TUN muncul di dalam container, alamat member terpasang.
4. HP dari data seluler ping alamat member container, balasan terbukti.
5. Browser HP membuka `http://<ip-member-container>:8080/admin`, halaman login tampil.
6. Login admin berhasil dan sesi bertahan sesudah refresh, membuktikan aturan cookie §16.4.
7. `/admin/burst` terbuka, hitung contoh normatif benar, preset yang disimpan dari LAN terbaca dari ZeroTier.
8. Apply ke target dummy dari ZeroTier dengan flag apply ON di lab: diff tampil, apply sukses, read-back cocok, journal tercatat. Apply dari hostname publik pada saat yang sama tetap 403.
9. Jika Winbox test dinyalakan: Winbox dari HP tembus ke router lewat alamat member container. Bukti ini terpisah dari bukti UI.
10. Container di-restart: member ID sama, alamat member sama, UI tembus lagi tanpa otorisasi ulang.
11. Container dibuat ulang dari tar yang sama dengan mount identity yang sama: member ID tetap sama.
12. Container dimatikan: billing publik, webhook, portal, dan cron tetap jalan, `/ready` tetap sehat.
13. Member ZeroTier lain yang tidak diizinkan tidak bisa membuka port 8080 container, membuktikan flow rules dan `ZT_ALLOWED_MEMBER_IP`.
14. `memory-current` container zerotier tercatat dan di bawah `memory-max` 128 MiB sesudah 10 menit.

Satu saja gagal berarti status tetap remote test, kegagalan dan penyebabnya dicatat, dan jalur privat resmi tetap LAN dan WireGuard. Naik status menjadi jalur privat cadangan resmi hanya lewat revisi dokumen ini, bukan lewat catatan lisan.

### 17.9 Opsi masa depan: cloudflared 1 container

Menggabung cloudflared ke container app pernah dipertimbangkan untuk mengurangi 1 container. Keputusan v1.2: tidak dikerjakan. Alasannya coupling restart, token tunnel masuk proses billing, dan image app tidak lagi scratch murni. Opsi ini boleh ditinjau ulang sesudah v1.2 stabil, dengan bukti kebutuhan nyata, bukan karena terlihat lebih ringkas.

ZeroTier tidak masuk opsi masa depan ini. Menggabung ZeroTier ke container app dilarang permanen selama ia butuh TUN dan berpotensi privileged, karena itu memberi hak istimewa jaringan ke proses yang memegang database uang.


### 17.10 Deploy Modul 11 Nodara di topologi yang sama

Nodara tidak menambah container, tar, volume, VETH, atau port. Yang berubah hanya env app, user RouterOS polling, dan firewall keluar yang memang sudah ada:

1. Buat user RouterOS polling read-only, contoh `nodara-read`, group read, dibatasi `address=172.29.18.2/32`. Isi di form router Billas sebagai kredensial monitoring. User `billing-api` tetap untuk push billing dan apply burst.
2. Nyalakan `FEATURE_NODARA=true` lebih dulu dengan notifikasi dan OLT OFF. Cek dashboard Nodara: baseline terbentuk, umur data bergerak, CPU router tidak naik terasa selama 1 jam.
3. Buat node OLT, PON, ODC, ODP dan assign pelanggan. Pelanggan yang belum terpetakan tidak masuk hitungan, jadi angka awal yang kecil adalah benar, bukan bug.
4. Mentitik dari HP lewat hostname HTTPS publik atau Tailscale untuk GPS. Dari LAN dan WireGuard HTTP, pakai klik peta atau paste koordinat.
5. Nyalakan notifikasi hanya sesudah gerbang §21.5: 1 kanal uji terkirim, cooldown terbukti, dan mode perawatan dimengerti admin yang menerima pesan.
6. Nyalakan OLT hanya sesudah OID vendor diverifikasi di perangkat. IP manajemen OLT hanya boleh dijangkau dari container app, tidak dibuka ke LAN pelanggan.
7. Rollback Modul 11 adalah `FEATURE_NODARA=false` dan restart. Data titik, node, dan event tetap di database dan tidak mengganggu rollback billing.

---

## 18. Testing Checklist v1.2

> **Status implementasi v1.2.0:** SEBAGIAN: 149 fungsi test lulus (unit domain, integration HTTP, migrasi, kontrak route); smoke staging/lapangan §18.3 dan ukur size/RAM §18.4 ⬜ butuh perangkat.

Test adalah syarat rilis, bukan pelengkap. Setiap aturan normatif Bab 12 wajib punya test. `go test ./...` dan `go test -race ./...` wajib lulus di CI native amd64.

### 18.1 Unit test domain

- Periode: anchor 22, 29, 30, 31, Februari kabisat dan bukan, bayar awal, telat dalam tenggang, telat lewat tenggang isolir.
- Garansi monoton: pembayaran nominal cocok memajukan, mismatch tidak mengubah, nilai tidak pernah mundur.
- Alokasi saldo: invoice tertua dulu, sisa prepaid, saldo cukup 1 periode menjadi invoice prepaid lunas, saldo tidak negatif.
- Kode tetap: assign terkecil bebas, tabrakan lintas base ditolak, karantina 90 hari, regenerate, order acak tidak tabrakan payable aktif.
- QRIS TLV: Lampiran B, termasuk 150015, regresi CRC tanpa `6304`, Tag 55, 56, 57 dibuang, Tag 54 urutan benar.
- Password voucher dan captive: panjang, alfabet tanpa `0O1lI`, sumber `crypto/rand`.
- Token captive: signature benar, signature rusak, expire, SSID tidak diizinkan.
- Burst: contoh normatif 5M/10M persis, batas bawah dan atas setiap field, format `M` dan `k`, peringatan burst 100 persen, snippet 6 jenis dari hasil yang sama, nama profil invalid ditolak.
- Rupiah dan tanggal: 150015 menjadi `Rp150.015`, tanggal Indonesia benar.
- Enkripsi secret: format `v1:`, dekripsi benar, format lain ditolak, kunci salah ditolak.
- Mesin status Nodara: Lampiran B.3 persis, termasuk eligible 2 tidak merah, burst bergantian tidak merah, agregasi induk dari pelanggan, dan titik merah tertinggi.
- Wilayah dan suffix: waris radius 300 meter, wilayah manual menang, suffix kosong lalu A B C, suffix tidak bergeser sesudah hapus, geocode cache kunci 5 desimal.
- Eligible Nodara: isolir, berhenti, secret disabled, `ikut_hitung=0`, dan belum terpetakan tidak masuk denominator.

### 18.2 Integration test

- Webhook tiap provider sandbox: signature benar lunas, signature salah 401, event dobel efek 1 kali, nominal mismatch tidak lunas.
- Claim QRIS: claim tidak mengubah tempo, konfirmasi melunasi 1 kali, konfirmasi kedua tidak memajukan lagi, nominal salah ditolak, double-pay menjadi prepaid.
- Captive: session token, order, webhook lunas, voucher idempotent, password tampil sekali, refresh tidak menampilkan lagi.
- Cron: 2 pemicu bersamaan tidak menjalankan task dobel, isolir skip garansi, voucher revoke.
- Retry: claim atomik 2 worker, backoff, status dead sesudah batas attempt.
- Route kontrak: method salah 405, flag OFF 403, data pelanggan lain 404, CSRF gagal 403, rate limit 429.
- Burst preset dan journal: batas 100 dan 200, nama tabrakan case-insensitive, export lalu import kembali sama, import invalid ditolak tanpa menulis.
- Burst apply melawan fake RouterOS API: target tidak ada 404, nilai lama beda 409 tanpa set, set lalu read-back cocok sukses, read-back beda gagal tercatat, timeout lalu nilai baru terbukti sukses, klik ganda `clientRequestId` sama efek 1 kali, payload beda 409, profil default tanpa konfirmasi 422, alamat tidak tepercaya 403, flag OFF 403.
- Restore burst: nilai sekarang sama dengan journal berhasil, nilai sudah berubah di luar Billas 409.
- Login remote: request privat HTTP cookie tanpa `Secure` dan sesi bertahan, request HTTPS cookie `Secure`, header forwarded dari sumber tidak dikenal tidak mengubah alamat sumber.
- Log tidak memuat password voucher, payload QRIS, dan secret gateway: grep log integration test.
- Migrate 2 kali idempotent, backup lalu restore ke database kosong, `/ready` sehat sesudah restore.
- Polling Nodara melawan fake RouterOS API: baseline tanpa event massal, diff online/offline 1 kali, polling gagal tidak mengubah status, secret temuan masuk antrean tanpa membuat pelanggan, polling tidak tumpang tindih.
- Isolir dan Nodara: pelanggan isolir putus tidak memerahkan ODP, bayar dan reaktivasi mengembalikannya ke denominator.
- SSE: delta terkirim, heartbeat 25 detik, klien lambat diputus, koneksi ke-6 per sesi 429, write timeout tidak memutus stream.
- Notifikasi: dedup key sama 1 outbox per kanal, cooldown menahan down kedua, pulih terkirim, perawatan menekan, gangguan massal 80 persen menjadi 1 pesan, secret kanal tidak ada di database dan log.
- Viewer: route billing 403, route tulis Nodara 403, snapshot tanpa HP, alamat, IP sesi, dan data uang.
- Import CSV Nodara: kolom lapangan berubah, kolom uang ditolak per baris, formula dinetralkan, batas 5 MB dan 10.000 baris ditegakkan.
- OLT file import dan SNMP fixture: serial cocok, MAC cocok, tidak cocok menjadi temuan, provider gagal circuit breaker dan status PPPoE tetap jalan.
- CSP peta: tiles host env tampil, script CDN ditolak, GPS hanya diminta halaman sendiri di HTTPS.

### 18.3 Smoke staging dan lapangan

Di CHR atau PC x86 lab versi RouterOS sama dengan produksi, berurutan:

1. `architecture-name` terbaca `x86_64`, paket container x86 terpasang, disk container memenuhi §17.6.2.
2. Upload 4 tar, checksum cocok, container app dan cloudflared start, `billas version` mencetak `linux/amd64`.
3. `/health` dan `/ready` sehat, portal publik terbuka lewat tunnel.
4. Transaksi sandbox 1 provider, webhook masuk, voucher terbentuk, push hotspot ke router lab terbukti.
5. Payload QRIS uji, `qris-inspect` benar, QR 150015 ter-scan 2 aplikasi, nominal terkunci.
6. Captive portal SSID uji: redirect, bayar sandbox, password tampil sekali, login hotspot berhasil.
7. BurstCalc: contoh normatif benar di UI HP dan desktop, preset tersimpan, snippet tersalin, file `.rsc` terunduh.
8. Apply burst ke profil dummy lab dengan flag ON: diff, apply, read-back, journal, restore. Apply dari hostname publik 403.
9. WireGuard dari data seluler: handshake terbukti, login admin tembus, Winbox tembus.
10. Spike ZeroTier §17.8.5 lengkap, hasil tertulis. Gagal di langkah mana pun dicatat apa adanya.
11. Restart container app: sesi admin, preset burst, dan data uang utuh. Restart VM: container produksi naik sendiri, container test tidak naik sendiri.
12. Backup dan drill restore 1 kali.
13. Nodara: polling 1 jam CPU router tercatat, cabut 3 pelanggan uji 1 ODP menjadi merah dan notifikasi uji terkirim 1 kali, isolir pelanggan uji tidak memerahkan ODP, mentitik GPS dari HP HTTPS tersimpan dengan wilayah dan suffix benar, viewer tidak bisa membuka billing.

Smoke lapangan produksi: transaksi nominal kecil nyata 1 provider, QR tetap nominal kecil nyata muncul di BRImerchant, 1 pelanggan uji isolir dan reaktivasi, cron scheduler terbukti jalan 1 siklus.

### 18.4 Ukur size dan RAM

- `docker images` dan `docker image inspect` 4 image, arsitektur amd64 semua, size app tercatat.
- `memory-current` app, cloudflared, dan sidecar test sesudah 10 menit idle dan sesudah beban polling Nodara 1.000 pelanggan, webhook, cron, SSE 5 klien, dan apply burst.
- Startup sampai `/health` 200 dan shutdown bersih diukur timer.
- Hasil ukur menggantikan estimasi §0.5 di README rilis. Target yang tidak tercapai ditulis tidak tercapai beserta angkanya, bukan dibulatkan.

---

## 19. Timeline v1.2

> **Status implementasi v1.2.0:** SELESAI (pelaksanaan): fase inti 23 Des 2026 (v1.1), Modul 11 + integrasi 24 Des 2026 (v1.2).

Estimasi fase untuk 1 pengembang, urutan wajib karena ketergantungan uang dan bukti perangkat:

| Fase | Isi | Keluar fase jika |
|---|---|---|
| 0 | Verifikasi perangkat x86, disk, device-mode, API lab, payload QRIS | Gerbang §17.6.1 dan §3.3 tertulis lulus atau gagal |
| 1 | Skeleton repo, config, store, migrate, session, login admin | Migrate idempotent, login jalan, CI amd64 hijau |
| 2 | Paket, router, customer, invoice, `paid_until`, cron invoices dan isolir | Test periode dan isolir lulus |
| 3 | Gateway 5 provider, webhook pipeline, order hotspot, voucher | Webhook sandbox dan idempotency lulus |
| 4 | Modul 2, 3, 4: akun persisten, QRIS unik, garansi | Test alokasi dan garansi lulus |
| 5 | Modul 8: QRIS TLV, kode tetap, poster, claim, rekonsiliasi | QR 150015 ter-scan, claim dan konfirmasi lulus |
| 6 | Modul 5 captive portal RTRWNET | Alur SSID uji sampai login hotspot lulus |
| 7 | Portal pelanggan, analytics, CSV, rekonsiliasi umum dan batch | Kontrak route dan JSON lulus |
| 8 | Deploy MikroTik x86 tar manual, cloudflared, scheduler, backup drill | Smoke §18.3 langkah 1-6 dan 11-12 lulus |
| 9 | Modul 9 hitung, snippet, preset, journal, export import | Contoh normatif dan batas preset lulus |
| 10 | Modul 9 apply dan restore, CIDR tepercaya | Fake API test dan apply dummy lab lulus |
| 11 | Modul 11 inti: polling, secret temuan, node, assign, mesin status, event | Fake API polling, Lampiran B.3, dan isolir tidak memerahkan ODP lulus |
| 12 | Modul 11 peta, topologi, mentitik GPS, wilayah, suffix, SSE, viewer | Mentitik HP HTTPS dan delta SSE maksimal 7 detik terbukti |
| 13 | Modul 11 notifikasi outbox, perawatan, gangguan massal, CSV | Kanal uji, cooldown, dedup, dan import tanpa kolom uang lulus |
| 14 | Modul 11 OLT file import lalu SNMP profil vendor | Serial ONU cocok di perangkat nyata, provider gagal tidak menjatuhkan PPPoE |
| 15 | Modul 10 LAN dan WireGuard, catatan handshake | Login dan Winbox dari data seluler terbukti |
| 16 | Modul 10 ZeroTier container remote test, spike §17.8.5 | Hasil spike tertulis, lulus atau gagal apa adanya |
| 17 | Modul 6 simulator dan Modul 7 API tester | Flag OFF 403, production guard lulus |
| 18 | Hardening, ukur size dan RAM dengan polling menyala, checklist rilis Lampiran C | Semua gerbang rilis lulus |

Modul 6 dan 7 paling akhir karena keduanya alat admin berbahaya yang tidak dibutuhkan pelanggan. ZeroTier sesudah WireGuard karena jalur privat utama harus terbukti lebih dulu. Apply burst sesudah hitung karena rumus harus benar sebelum boleh menulis ke router. Nodara inti sesudah deploy dan burst karena ia menumpang router, pelanggan, dan sesi yang sudah terbukti; di dalam Nodara, status PPPoE lebih dulu dari peta, peta lebih dulu dari notifikasi, dan OLT paling akhir karena ia pengayaan, bukan syarat deteksi.

---

## 20. Definition of Done v1.2

> **Status implementasi v1.2.0:** SEBAGIAN: DoD kode + data + test penuh; DoD operasional (drill restore, smoke perangkat, ambang produksi §21) ⬜.

### Produk

- Modul 1-11 berperilaku sesuai Bab 4, route 102 sesuai Bab 13, status code kontrak terbukti test.
- BurstCalc contoh normatif benar, preset terbaca dari LAN, WireGuard, dan ZeroTier test.
- Bagian Remote settings menampilkan status jujur: WireGuard terbukti atau belum, ZeroTier remote test atau sudah lulus spike.
- Nodara menampilkan umur data dan label dugaan yang jujur, ODP merah tertinggi benar, isolir tidak dihitung gangguan, viewer hanya membaca Modul 11 tanpa data uang dan kontak.

### Data dan uang

- Tidak ada jalur lunas tanpa bukti: webhook terverifikasi, konfirmasi admin, atau mark paid manual teraudit.
- `paid_until` dan garansi monoton terbukti test, claim tidak mengubah tempo, kode tetap anti-tabrakan.
- Backup dan drill restore lulus, database hasil restore melayani `/ready` sehat.

### Operasional

- Deploy tar manual di CHR atau bare metal x86_64 terbukti smoke §18.3, checksum 4 tar tercatat.
- Apply burst hanya dari CIDR tepercaya, flag OFF secara default di contoh env produksi.
- Container test tidak `start-on-boot`, Funnel dan ZeroTier test mati saat tidak dipakai.
- Polling Nodara 1 jam tidak mengganggu routing dan billing, notifikasi hanya menyala sesudah gerbang §21.5, dan mematikan `FEATURE_NODARA` mengembalikan Billas ke perilaku billing murni.
- README operasional memuat SOP BRImerchant, rotasi secret, troubleshooting §17.6.8, dan catatan spike ZeroTier.

---

## 21. Keputusan Terbuka & Gerbang Produksi v1.2

> **Status implementasi v1.2.0:** DOKUMEN: gerbang produksi tetap tertutup sampai checklist §21.1-21.5 dipenuhi di lingkungan nyata.

### 21.1 Provider pembayaran yang dinyalakan pertama

Keputusan sebelum fase 3 selesai: provider mana yang production lebih dulu. Rekomendasi dokumen ini: 1 provider production, provider lain sandbox atau OFF, sampai webhook dan rekonsiliasi provider pertama terbukti 1 siklus tagihan. Menyalakan 5 provider sekaligus menggandakan permukaan gagal tanpa menambah pelanggan.

### 21.2 Syarat notification listener QRIS menyala

Endpoint `POST /api/internal/qris-notification` tetap OFF sampai semua syarat ini ada:

1. Aplikasi pendengar di HP merchant yang mengirim HMAC benar dan tidak menyimpan payload QRIS.
2. Bukti notifikasi BRImerchant memuat nominal gross persis payable dan waktu yang bisa dicocokkan.
3. Aturan ambigu: nominal yang cocok ke lebih dari 1 claim atau invoice masuk unmatched, tidak pernah auto-lunas.
4. Test dobel notifikasi, HMAC salah, dan nominal ambigu lulus.
5. Keputusan tertulis admin bahwa rekonsiliasi manual tidak lagi cukup.

### 21.3 Syarat apply burst menyala di produksi

1. Apply dummy lab §18.3 langkah 8 lulus di versi RouterOS yang sama.
2. `BURST_APPLY_TRUSTED_CIDRS` ditinjau: hanya LAN admin, HP WireGuard, dan container ZeroTier jika spike lulus. Tidak ada range pool pelanggan.
3. Profil produksi yang akan di-apply dicatat nama dan nilai lamanya sebelum apply pertama.
4. Admin tahu cara restore dari journal dan cara set manual lewat Winbox jika Billas tidak bisa dijangkau.
5. Env `FEATURE_BURST_APPLY=true` diubah sadar dan container di-restart, bukan toggle UI.

### 21.4 Syarat ZeroTier naik status

Syaratnya gerbang spike §17.8.5 lengkap, termasuk restart, buat ulang container, member tidak diizinkan ditolak, dan billing tetap jalan saat container mati. Sesudah lulus pun statusnya jalur privat cadangan untuk CGNAT. WireGuard tetap utama selama handshake bisa terjadi, karena tidak bergantung pihak ketiga dan tidak butuh container privileged.

### 21.5 Syarat notifikasi dan OLT Nodara menyala di produksi

Notifikasi menyala hanya jika semua ini ada:

1. Polling Nodara stabil 7 hari, baseline dan sync putus tidak menghasilkan event massal palsu.
2. Assign ODP pelanggan aktif sudah cukup lengkap sehingga denominator merah bermakna, dan antrean secret temuan ditinjau.
3. Minimal 1 kanal lulus pesan uji, penerima pesan tahu arti label diduga down dan cara mode perawatan.
4. Uji cabut pelanggan uji 1 ODP menghasilkan tepat 1 notifikasi down dan 1 pulih, tanpa badai saat router reboot uji.
5. Env `FEATURE_NODARA_NOTIFY=true` diubah sadar dan container di-restart, bukan toggle UI saja.

OLT menyala hanya jika OID atau format file vendor diverifikasi di perangkat nyata, serial ONU contoh cocok dengan pelanggan yang benar, dan kegagalan provider terbukti tidak mengubah status PPPoE. Adapter OLT HTTP API dan web scraping, provider router selain MikroTik, dan notifikasi kejadian billing lewat kanal Nodara adalah roadmap sesudah v1.2, bukan janji versi ini.


### 21.6 Keputusan yang ditutup dan tidak dibuka lagi tanpa revisi

- Driver SQLite modernc, bukan mattn §8.2.
- Klien RouterOS API tulis sendiri, bukan library dan bukan REST §8.3.
- YAML app diurungkan, deploy MikroTik hanya tar manual.
- BurstCalc 1 app, bukan aplikasi terpisah.
- ZeroTier container rakitan sendiri, bukan image komunitas, dan tidak digabung ke app.
- Nodara 1 app dengan Billas, bukan aplikasi monitoring terpisah.
- Polling Nodara lewat RouterOS API, bukan REST.
- Secret temuan tidak auto-membuat pelanggan billing.
- Billing eksternal ala rencana Nodara lama tidak dibangun, billingnya internal.

---

## 22. Risiko & Mitigasi v1.2

> **Status implementasi v1.2.0:** DOKUMEN: mitigasi risiko menjadi acuan operasional; tidak ada perubahan kode.

| Risiko | Dampak | Mitigasi dokumen ini |
|---|---|---|
| Regresi logika uang | Isolir pelanggan bayar, tempo maju 2 kali | Fungsi murni, test normatif, transaksi serial, audit |
| Webhook dobel atau palsu | Voucher dobel, lunas palsu | Signature, idempotency key, nominal persis |
| QR nominal tidak terkunci | Pelanggan mengubah nominal, rekonsiliasi kacau | `WithAmount` normatif, scan 2 aplikasi, pembayaran kecil nyata |
| Kode tetap tabrakan | Uang masuk tidak tahu milik siapa | Anti-tabrakan payable, karantina, assign ditolak |
| Tar salah arsitektur | Container tidak start di router produksi | Gerbang `x86_64`, checksum, `billas version` |
| Disk CHR 128 MiB | Ekstrak gagal, database penuh | Disk kedua 16-32 GiB, cek ruang bebas |
| Snapshot diperlakukan backup | Database dan identity kembali ke masa lalu | Larangan tertulis, backup file database dan identity terpisah |
| Jam VM melompat | Signature dan tempo salah | NTP, cek jam sesudah restart VM |
| Apply burst salah profil | Semua pelanggan di profil kena | Diff, konfirmasi profil default, nilai lama cocok, read-back, restore |
| Akun admin bocor dari internet | Profil router diubah penyerang | Apply hanya CIDR tepercaya, flag OFF default |
| Container ZeroTier privileged kompromi | Router ikut kompromi | Rakit sendiri, flow rules, member IP pagar, mati saat tidak dipakai, firewall subnet container |
| Identity ZeroTier hilang | Member baru, otorisasi ulang, alamat berubah | Mount persisten, backup folder identity, spike buat ulang container |
| Forwarding ZeroTier membuka LAN | Member lain menjangkau LAN dan router | DNAT hanya port 8080 dan Winbox test, forward lain drop, test member tidak diizinkan |
| Funnel testing tertinggal menyala | Pintu publik kedua tidak tercatat | Container test `start-on-boot=no`, dimatikan sesudah testing, apply 403 dari Funnel |
| Cloudflared atau sidecar mati | Publik atau remote putus, billing inti tetap | `/ready` tidak bergantung sidecar test, cron dan database tetap jalan |
| SQLite terkunci | Request gagal | Tulis serial, WAL, busy timeout, error lock dianggap bug |
| Polling Nodara membebani router | PPPoE dan queue terganggu | Interval minimal 3 detik, timeout 4 detik, user read-only, ukur CPU 1 jam, naikkan interval lewat env |
| Badai notifikasi saat reboot atau listrik padam | Admin mengabaikan semua pesan | Baseline, gangguan massal 80 persen 1 pesan, cooldown, dedup, mode perawatan |
| ODP merah palsu karena isolir atau mapping salah | Teknisi berangkat ke titik yang salah | Denominator hanya eligible aktif, label dugaan, antrean belum terpetakan terlihat |
| Titik GPS pelanggan bocor | Privasi dan keamanan rumah pelanggan | Admin/viewer saja, viewer tanpa kontak dan uang, tidak ke portal dan notifikasi |
| Geocoder atau tiles pihak ketiga mati | Wilayah kosong, peta abu | Waris tetangga dan manual tetap jalan, topologi dan daftar tidak bergantung tiles |
| OID OLT salah tafsir | Label kepastian menyesatkan | Profil vendor dari walk perangkat nyata, fixture test, OLT hanya pengayaan |

---

## 23. Rilis, Versioning, dan Rollback v1.2

> **Status implementasi v1.2.0:** SELESAI (kode): v1.2.0 di binary + compose + rsc + README, Changelog §23.4 lengkap, jalur rollback tetap image tag sebelumnya.

### 23.1 Versioning

Versi app semver: `v<major>.<minor>.<patch>`. Tag image menambah `-amd64`, varian debug `-amd64-alpine`, tar app `billas-v<versi>-linux-amd64.tar`. Versi dokumen dan versi app bergerak bersama untuk rilis fitur. Perbaikan dokumen tanpa perubahan perilaku menaikkan versi dokumen di header dan dicatat di changelog repo.

### 23.2 Artifact rilis

Setiap rilis memuat: image app amd64 dan varian Alpine, tar app, tar cloudflared versi dipin, tar Tailscale testing, tar ZeroTier rakitan sendiri, `SHA256SUMS`, catatan rilis berisi hasil ukur size dan RAM dengan polling Nodara menyala, versi RouterOS yang diuji, status spike ZeroTier, profil OLT yang diverifikasi, dan perubahan skema jika ada. Tidak ada artifact Nodara terpisah. Artifact tanpa checksum tidak dirilis.

### 23.3 Rollback

Rollback app mengikuti §17.6.7: container lama disimpan berhenti selama masa rollback, database hanya di-rollback dari backup jika skema tidak kompatibel mundur. Rollback apply burst memakai restore journal §12.9, bukan rollback container. Rollback remote berarti mematikan container ZeroTier atau Tailscale, billing tidak ikut di-rollback. Rollback Nodara berarti `FEATURE_NODARA=false`; data titik dan node tetap di database skema v1.2 dan binary v1.1 tidak boleh menulis database itu karena `user_version` lebih baru.

### 23.4 Changelog wajib mencatat

Perubahan perilaku uang, perubahan route dan JSON, perubahan skema, perubahan env, perubahan batas RAM dan CPU, perubahan status ZeroTier, perubahan daftar CIDR tepercaya contoh, perubahan ambang status Nodara, dan perubahan profil OID OLT. Perubahan diam-diam di area itu adalah cacat rilis.

---

## 24. Penutup & Keputusan Final v1.2

> **Status implementasi v1.2.0:** DOKUMEN: keputusan final dihormati selama implementasi.

Billas Go v1.2 adalah 1 app: billing PPPoE dan hotspot, QRIS nominal terkunci kode tetap, captive portal RTRWNET, BurstCalc, remote admin, dan Nodara monitoring peta jaringan, dalam 1 binary Go amd64, 1 database SQLite, 1 sesi admin/viewer, 1 daftar pelanggan, dan 1 daftar router. Sidecar hanya ingress: cloudflared untuk publik, Tailscale untuk testing webhook, ZeroTier untuk remote test CGNAT. Deploy di MikroTik hanya container manual tar amd64 di CHR x86_64 dan bare metal x86_64. YAML app diurungkan dan tidak dirancang di versi ini.

Keputusan final yang mengikat implementasi:

1. Uang tidak bergerak tanpa bukti, tempo dan garansi monoton, claim menunggu admin.
2. BurstCalc dihitung di server, preset dan journal di database, apply hanya update existing dengan diff, read-back, CIDR tepercaya, dan flag OFF default.
3. Remote dipisah per tujuan, WireGuard jalur privat utama, ZeroTier remote test sampai spike lulus tertulis.
4. Routing menang atas billing: batas CPU dan RAM container tidak dinaikkan tanpa bukti ukur.
5. Belum terbukti ditulis belum terbukti, di dokumen, di UI, dan di catatan rilis.
6. Nodara membaca, billing memiliki uang, admin lapangan memiliki titik. Pelanggan isolir bukan gangguan ODP, dan ODP merah adalah dugaan beralasan sampai data ONU atau teknisi membuktikannya.

Jika implementasi menemukan dokumen ini salah, dokumen ini diperbaiki lebih dulu, lalu kode mengikuti. Kode yang menyimpang diam-diam dari dokumen adalah bug, walaupun terlihat jalan.

---

## Lampiran A. Kontrak JSON, CSV, dan Aksi Audit

> **Status implementasi v1.2.0:** SELESAI (kode): JSON snapshot/stream Nodara (A.3b), cron (A.2), burst (A.3), CSV analytics (A.4) dipakai persis di handler dan tertest; nama aksi audit (A.5) resmi.

### A.1 JSON polling dan health

`GET /api/pay/status/{orderId}` dan `GET /api/wifi/status/{orderId}`:

```json
{"status":"pending","payableAmount":15015,"expiresAt":"2026-12-22 15:15:00","voucherUrl":""}
```

`status` hanya `pending`, `paid`, `expired`, `cancelled`, `failed`. Saat paid, `voucherUrl` terisi path halaman voucher. Password tidak pernah ada di JSON polling.

`GET /health`:

```json
{"status":"ok","version":"v1.2.0","arch":"linux/amd64"}
```

`GET /ready`:

```json
{"status":"ok","database":"ok","qrisStatic":"ok","nmidMasked":"ID1026****789","gateways":{"tripay":"configured","midtrans":"not_configured"},"burstApply":"off","zerotierRemoteTest":"test","nodara":"on","nodaraNotify":"off","nodaraOlt":"off","nodaraPollAgeSeconds":3}
```

`/ready` tidak memuat payload, secret, password, dan token. Status ZeroTier di `/ready` hanya label konfigurasi, bukan klaim container hidup. Umur polling Nodara yang tua tidak membuat `/ready` gagal, karena billing tetap sehat saat router monitoring tidak terjangkau.

### A.2 JSON cron

```json
{"status":"ok","tasks":[{"name":"invoices","status":"ok","count":3},{"name":"isolir","status":"skipped","count":0}]}
```

`status` task hanya `ok`, `skipped`, `failed`.

### A.3 JSON BurstCalc

`POST /api/admin/burst/calc` menerima input §12.9 dan menjawab:

```json
{
  "rateLimit": "5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k",
  "warnings": [],
  "snippets": {
    "ppp": "/ppp/profile/set [find name=\"PROFILE\"] rate-limit=\"5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k\"",
    "hotspot": "/ip/hotspot/user/profile/set [find name=\"PROFILE\"] rate-limit=\"5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k\"",
    "queue": "/queue/simple/set [find name=\"PROFILE\"] max-limit=5M/10M burst-limit=10M/20M burst-threshold=3750k/7500k burst-time=8s/8s limit-at=2500k/5000k priority=8/8",
    "radius": "Mikrotik-Rate-Limit = \"5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k\"",
    "staticIp": "/queue/simple/add name=\"PROFILE\" target=<IP_PELANGGAN>/32 max-limit=5M/10M burst-limit=10M/20M burst-threshold=3750k/7500k burst-time=8s/8s limit-at=2500k/5000k priority=8/8"
  }
}
```

`POST /api/admin/burst/apply` menerima `routerId`, `kind`, `targetName`, `targetId`, `expectedOldValue`, `confirmDefault`, `clientRequestId`, dan `input`. Jawaban sukses memuat `journalId`, `oldValue`, `newValue`, dan `readBackValue`. Jawaban konflik HTTP 409 memuat `error` dan `currentValue`.

Export preset dan journal:

```json
{"schemaVersion":1,"presets":[],"journal":[]}
```

### A.3b JSON dan SSE Nodara

`GET /api/admin/nodara/snapshot` menjawab node dan pelanggan monitoring dalam 1 respons. Viewer menerima bentuk yang sama tanpa field kontak, alamat, IP sesi, paket, tempo, dan saldo:

```json
{"generatedAt":"2026-12-24 08:00:05","pollAgeSeconds":3,"sync":"ok","nodes":[{"id":12,"type":"odp","displayCode":"HJB-ODP-03","name":"ODP Hujung Barat","wilayah":"Hujung Barat","suffix":"","latitude":-5.45001,"longitude":105.27001,"status":"merah","eligible":4,"online":0,"offline":4}],"customers":[{"id":7,"name":"Budi","pppoeUsername":"budi","odpId":12,"online":false,"wilayah":"Hujung Barat","suffix":"","latitude":-5.4501,"longitude":105.2701,"onuStatus":"los"}]}
```

`GET /api/admin/nodara/stream` mengirim event SSE `customer`, `node`, `router`, dan `summary` berisi delta field yang sama. Contoh:

```text
event: node
data: {"id":12,"status":"merah","eligible":4,"online":0,"offline":4,"since":"2026-12-24 08:01:10"}

: ping
```

Key JSON Nodara hanya ditambah, tidak diganti nama, mengikuti aturan Bab 13.

### A.4 CSV analytics

Kolom dan aturan persis §12.8. Baris contoh:

```text
2026-12-22,invoice,INV-20261222-0001,Budi,Paket 20M,150000,15,150015,150015,qris_static,qris_static,paid
```

### A.5 Nama aksi audit resmi

```text
auth.login, auth.login_failed, auth.logout,
customer.create, customer.update, customer.stop,
package.create, package.update, package.deactivate,
router.create, router.update, router.deactivate, router.test,
invoice.create, invoice.cancel, invoice.mark_paid,
order.create, order.paid, order.expired,
voucher.create, voucher.revoke, voucher.password_shown,
payment_account.create, qris_unique.create, qris_unique.deactivate,
qris_fixed_code.assign, qris_fixed_code.regenerate,
qris_claim.create, qris_claim.confirm, qris_claim.reject,
reconciliation.confirm, reconciliation.batch,
balance.credit, balance.debit,
isolir.apply, isolir.release,
burst.preset_create, burst.preset_update, burst.preset_delete,
burst.import, burst.apply, burst.restore,
simulator.dispatch, api_tester.send,
settings.update, cron.run, backup.create,
nodara.node_create, nodara.node_update, nodara.node_deactivate,
nodara.point_update, nodara.assign, nodara.bulk_assign,
nodara.discovered_link, nodara.discovered_ignore,
nodara.channel_create, nodara.channel_update, nodara.channel_test,
nodara.maintenance_create, nodara.maintenance_end,
nodara.import, nodara.export, nodara.olt_sync
```

`detail_json` audit tidak memuat password, payload QRIS, secret, signature penuh, dan token. Audit titik Nodara mencatat aktor, entitas, dan wilayah, koordinat persis hanya di baris pelanggan atau node, bukan disalin ke log.

---

## Lampiran B. Tabel Uji QRIS, Burst, dan Nodara

> **Status implementasi v1.2.0:** SELESAI (kode): kasus normatif B.1-B.3 menjadi test (QRIS, burst asimetris, status/wilayah/suffix Nodara di status_test/geo_test).

### B.1 QRIS nominal terkunci

| Kasus | Input | Hasil wajib |
|---|---|---|
| Budi kode tetap 15 | Base 150000, kode 15 | Payable 150015, Tag 01 `12`, Tag 54 `5406150015`, CRC valid |
| Invoice bulan berikut | Base sama, kode sama | Payable dan `qr_string` sama persis |
| Harga berubah | Base 175000, kode 15 | Payable 175015, QR baru, invoice lama tetap payable lama |
| Payload ber-Tag 55, 56, 57 | Payload asal memuat ketiganya | Hasil tidak memuat Tag 55, 56, 57 |
| CRC tanpa `6304` | CRC dihitung dari body saja | Payload hasil wajib invalid, test regresi menangkapnya |
| Tag 54 sesudah Tag 62 | Payload ditempel manual | Ditolak, `WithAmount` tidak pernah menghasilkan urutan itu |
| Tag 53 bukan 360 | Payload mata uang lain | Error, QR tidak dibuat |
| NMID kosong | Tag 51 sub 02 kosong | Error, `/ready` tidak sehat untuk `qris_static` |
| Amount 0 atau negatif | `WithAmount(payload, 0)` | Error |

### B.2 BurstCalc

| Kasus | Input ringkas | Hasil wajib |
|---|---|---|
| Contoh normatif | Up 5120, down 10240, burst 200, threshold 75, limit-at 50, time 8, priority 8 | `5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k` |
| Burst 100 persen | Burst sama max | Rate-limit terbentuk, peringatan burst tidak memberi efek |
| Asimetris | Up 2048, down 20480, burst 150, threshold 50, limit-at 25, time 16, priority 1 | `2M/20M 3M/30M 1536k/15M 16/16 1 512k/5M` |
| Batas bawah | Up 64, down 64 | Terbentuk format `64k/64k`, tidak error |
| Di luar rentang | Priority 9, burst-time 0, upload 0 | HTTP 422, tidak ada snippet |
| Nama profil invalid | Nama memuat spasi atau kutip | HTTP 422 |
| Apply nilai lama beda | Modal diff lama, router sudah berubah | HTTP 409, tidak ada set ke router |
| Apply klik ganda | `clientRequestId` sama, payload sama | Efek 1 kali, jawaban hasil lama |
| Apply alamat publik | Admin login lewat hostname publik | HTTP 403, hitung tetap bisa |
| Restore sesudah diubah manual | Nilai sekarang beda dari journal | HTTP 409, tidak menulis |

### B.3 Nodara: status, wilayah, suffix

| Kasus | Input ringkas | Hasil wajib |
|---|---|---|
| ODP putus penuh | Eligible 4, offline 4 serentak, bertahan 30 detik | `merah`, 1 event node down |
| Ambang 75 persen | Eligible 4, offline 3 serentak, bertahan 30 detik | `merah` |
| Di bawah minimum | Eligible 2, offline 2 serentak | `kuning_tua`, tidak dinotifikasi sebagai merah |
| Sebagian offline | Eligible 10, offline 6 | `kuning_tua` |
| Putus bergantian | Eligible 10, offline 8 terkumpul dalam 10 menit tanpa burst | Bukan `merah` sampai burst dan hold terpenuhi |
| Isolir bukan gangguan | Eligible awal 4, 1 isolir, 3 online | Denominator 3, status `hijau` |
| Induk agregat | ODC membawahi 20 eligible, 16 offline serentak | ODC `merah`, ODP anak tidak dinotifikasi terpisah |
| Gangguan massal | Router eligible 100, offline 85 serentak | 1 event gangguan massal, notifikasi node ditekan |
| Sync putus | Polling gagal 3 kali | Status lama dipertahankan, banner sync putus, tidak ada offline massal |
| Waris wilayah | Titik baru 120 meter dari titik Hujung Barat | Wilayah terisi Hujung Barat, bisa dikoreksi manual |
| Suffix berurutan | Titik sejenis sewilayah dalam 30 meter, suffix terpakai kosong dan A | Suffix berikutnya B |
| Suffix stabil | Titik suffix A dihapus | Titik suffix B tetap B, tidak bergeser |

---

## Lampiran C. Checklist Rilis Pertama

> **Status implementasi v1.2.0:** CHECKLIST RILIS: dipakai saat membuat tag v1.2.0; centang fisik di lingkungan rilis ⬜.

- [ ] Gerbang arsitektur `x86_64`, disk, device-mode, NTP tertulis lulus
- [ ] CI native amd64 hijau, `go test` dan `go test -race` lulus
- [ ] 4 tar dan `SHA256SUMS` cocok, image amd64 semua
- [ ] `.env` produksi secret kuat, flag Modul 6, Modul 7, listener, apply, notifikasi Nodara, dan OLT OFF sampai gerbangnya lulus
- [ ] `billas migrate` dan `admin-create` jalan, login admin berhasil
- [ ] Router default API terbukti, user `billing-api` address terbatas
- [ ] Gateway production 1 provider transaksi kecil nyata lulus
- [ ] Payload QRIS benar, QR 150015 ter-scan, pembayaran kecil muncul di BRImerchant
- [ ] Kode tetap pelanggan uji assign tanpa tabrakan, claim dan konfirmasi lulus
- [ ] Captive portal SSID uji sampai login hotspot lulus
- [ ] Cron scheduler jalan 1 siklus, isolir dan reaktivasi pelanggan uji lulus
- [ ] BurstCalc contoh normatif benar, preset tersimpan, apply dummy lab dan restore lulus
- [ ] Apply dari hostname publik 403 terbukti
- [ ] Nodara polling 1 jam CPU router tercatat, user polling read-only terbatas alamat container
- [ ] Cabut pelanggan uji 1 ODP menjadi merah, tepat 1 notifikasi down dan 1 pulih
- [ ] Isolir pelanggan uji tidak memerahkan ODP, bayar dan reaktivasi kembali ke denominator
- [ ] Mentitik GPS HP HTTPS tersimpan, wilayah dan suffix benar, viewer tidak bisa membuka billing
- [ ] Secret temuan ditinjau, tidak ada pelanggan billing lahir dari polling
- [ ] WireGuard handshake data seluler, login admin dan Winbox tembus
- [ ] Spike ZeroTier §17.8.5 tertulis, status UI sesuai hasil sebenarnya
- [ ] Container test mati dan tidak `start-on-boot`
- [ ] Backup dan drill restore lulus
- [ ] Ukur size dan RAM tercatat, target §0.5 dibandingkan apa adanya
- [ ] README operasional dan SOP BRImerchant selesai

---

## Lampiran D. Contoh Data Uji Normatif

> **Status implementasi v1.2.0:** SELESAI (dokumen): data normatif dipakai sebagai fixture test.

Data ini dipakai test dan smoke, bukan data produksi:

| Hal | Nilai |
|---|---|
| Pelanggan | Budi, `customer_code` `BUDI01`, PPPoE `budi` |
| Paket PPPoE | Paket 20M, base 150000, periode 1 bulan, profil `PPPoE-20M` |
| Kode tetap Budi | 15, payable 150015 |
| Anchor Budi | 22, `paid_until` awal 22 Desember 2026 |
| Invoice berikut | Periode 23 Desember 2026 sampai 22 Januari 2027 |
| Paket hotspot | 1 hari, harga 5000, profil `Hotspot-1D`, captive aktif |
| SSID | `RTRWNET`, brand poster `R.NET WIFI` |
| Burst normatif | Up 5120, down 10240, hasil `5M/10M 10M/20M 3750k/7500k 8/8 8 2500k/5000k` |
| Profil dummy apply | `DUMMY-BURST`, bukan profil pelanggan |
| Router lab | CHR x86_64, API `172.29.18.1:8728`, user `billing-api` |
| WireGuard HP | `10.99.0.2/32`, admin `http://10.99.0.1:8081` |
| ZeroTier test | Member container dan HP diotorisasi, alamat member dicatat saat spike |
| Node uji Nodara | OLT `OLT-01`, PON `PON-01`, ODC `HJB-ODC-01`, ODP `HJB-ODP-03` wilayah Hujung Barat |
| Pelanggan uji Nodara | Budi dan 3 pelanggan eligible lain di `HJB-ODP-03`, titik dalam radius suffix yang sama |
| Viewer uji | `viewer` hanya Nodara, tanpa akses billing |

Contoh urutan uji uang Budi: invoice terbit payable 150015, Budi scan QR nominal terkunci, Budi klik sudah bayar, tempo belum berubah, admin menemukan 150015 di BRImerchant, admin konfirmasi, `paid_until` menjadi 22 Januari 2027, konfirmasi kedua tidak mengubah apa pun, audit memuat `qris_claim.create` dan `qris_claim.confirm`.

Contoh urutan uji burst: admin membuka paket Paket 20M, klik Hitung burst, nama profil `PPPoE-20M` terisi, input contoh normatif menghasilkan string persis Lampiran B.2, preset disimpan, preset terbaca dari WireGuard, apply ke `DUMMY-BURST` di lab sukses dengan read-back, restore mengembalikan nilai lama, journal memuat apply dan restore.

Contoh urutan uji remote: admin login dari LAN, preset burst disimpan, admin pindah ke data seluler dan WireGuard, login berhasil, preset yang sama terbaca, Winbox tembus. ZeroTier diuji terpisah mengikuti spike §17.8.5, dan hasilnya tidak dicampur dengan bukti WireGuard.

Contoh urutan uji Nodara: Budi dan 3 pelanggan `HJB-ODP-03` online, keempatnya dicabut serentak, dalam 7 detik peta menunjukkan offline, sesudah hold 30 detik ODP merah diduga down dan tepat 1 notifikasi terkirim. Satu pelanggan diisolir lewat cron dan tetap offline, denominator menjadi 3 dan ODP tidak merah karena isolir. Pelanggan membayar, reaktivasi, sesi naik, dan ia kembali eligible. Secret `tetangga-baru` dibuat manual di router, muncul di Belum Terpetakan, dan tidak ada pelanggan billing baru sampai admin menghubungkannya.
