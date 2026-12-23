# Backup Plan — Push Proyek Koding ke GitHub (Universal)

> **Versi terisi untuk proyek Billas Go v1.1 X86 Edition Terpadu** — repo GitHub
> **Randy122-reso/Billas-Go-x86**, branch `main`. Status diperbarui **23 Desember 2026**
> setelah fase 13 tuntas. Dokumen ini menggantikan status
> pada `BACKUP-PLAN-Billas-Go-x86.md` versi pra-push di repo.
>
> Pola dokumen tetap universal (berlaku untuk repo apa pun); semua placeholder
> `<...>` sudah diisi data proyek nyata. Bagian 0, 1, "Status implementasi", dan
> "Rencana lanjutan" adalah bagian proyek; PLAN A–D dan checklist tetap generik.

## 0. Data proyek — sudah diisi

| Data | Nilai |
| --- | --- |
| Owner GitHub | `Randy122-reso` |
| Nama repo | `Billas-Go-x86` |
| URL repo | `https://github.com/Randy122-reso/Billas-Go-x86` |
| Branch target | `main` |
| Kondisi repo saat ini | **Push tuntas 23 Des 2026 oleh pengguna**: seluruh isi (kode penuh + fase 13 + verifikasi §14 + koreksi UI §15 + dokumen) sudah di `origin/main` sebagai `3207de9` ("fix: harden API tester and repair UI rendering") — riwayat dirapikan (squash + force-push), isi tree **identik bit-per-bit** dengan hasil verifikasi sandbox (hash tree `cc8b9534…` sama). Branch lokal sudah diselaraskan ke `origin/main`. Verifikasi ulang 23 Des 2026: §15 UI sampai akhir dokumen selesai di level kode; sisa hanya uji perangkat fisik |
| Jumlah file & commit siap push | Push inti selesai. Commit berikutnya hanya update dokumen/status (termasuk file ini) dan hasil lanjutan fase tersisa — bukan push massal lagi |
| Status tes proyek | **Terverifikasi 23 Des 2026** di sandbox (Go 1.23.4, linux/amd64): `go build ./...` OK, `go vet ./...` OK, `go test ./...` OK (8 paket ber-test — **73 fungsi test**), `go test -race ./...` OK. Audit pasca-push 23 Des 2026 menutup 2 celah test (alur claim→konfirmasi/tolak, isolir cron→reaktivasi, kode tetap anti-tabrakan) dan memperbaiki 2 bug: `customerTx` tanpa awalan SELECT (crash jalur konfirmasi/reaktivasi/mark-paid) dan tolak `unmatched` no-op diam-diam (+ tombol Tolak di tabel Unmatched) — lihat Changelog "Koreksi kode + audit pasca-push". Bagian 15 menemukan dan memperbaiki 5 cacat render. Testing dihentikan setelah hijau sesuai permintaan. Yang belum dan butuh perangkat nyata: smoke CHR/bare metal §18.3, spike ZeroTier §17.8.5, ukur size/RAM §18.4 (size binary terukur 12,8 MB di sandbox) |
| Bahasa/stack | Go 1.23 stdlib, SQLite `modernc.org/sqlite` (pure Go), `net/http`, `html/template` + `embed.FS`; target build dikunci `linux/amd64`, `GOAMD64=v1`, `CGO_ENABLED=0` |
| Akses push | Plugin GitHub tetap tidak tersedia di sandbox, tetapi **tidak diperlukan lagi**: pengguna berhasil push sendiri 23 Des 2026 (`3207de9`, force-push). Untuk commit kecil berikutnya (mis. pembaruan dokumen ini) gunakan cara yang sama seperti push terakhir pengguna |

Cara cepat memeriksa kondisi repo: buka `github.com/Randy122-reso/Billas-Go-x86` di browser, atau cek tab **Actions** untuk status workflow CI `build-push.yml`.

## 1. File backup yang tersedia di folder download

| File | Isi | Wajib? |
| --- | --- | --- |
| `Billas-Go-x86-full-source.zip` | Seluruh file proyek (128 file) dari commit terakhir `main`, dibuat via `git archive` — struktur folder utuh sesuai §9 dokumen rencana | Ya |
| `BACKUP-PLAN-GitHub-Universal.md` | Dokumen ini — rencana push + status implementasi + rencana lanjutan | Ya |
| `PROMPT-LANJUTAN-Universal.txt` | Prompt lanjutan siap tempel. **Dipegang pengguna, TIDAK diedit di sesi ini** — dieksekusi di chat terakhir sesuai permintaan | Sangat disarankan |
| `Billas-Go-V1-1-...-Rem(1).md` (upload 23 Des 2026) | Dokumen rencana pengembangan **revisi terbaru** — lebih baru dari versi di repo: berisi koreksi seed `features.burst_apply`, status backup `VACUUM INTO` tertest, dan centang apply-403 tertest sandbox. Versi ini yang jadi acuan chat lanjutan | Opsional (disarankan) |
| `commit-1..N.json` | Tidak diperlukan lagi — push inti sudah sukses via plugin | Opsional |

Semua file tersimpan permanen di `/home/z/my-project/download/` dan tidak hilang walau sesi chat berakhir.

## Status implementasi vs dokumen rencana (snapshot 23 Desember 2026)

Ringkasan fase §19 dokumen rencana. ✅ = selesai di level kode+test sandbox; ⬜ = belum.

| Fase | Isi | Status |
| --- | --- | --- |
| 0 | Verifikasi perangkat x86, disk, device-mode, API lab, payload QRIS | ⬜ butuh perangkat |
| 1 | Skeleton repo, config, store, migrate, session, login admin | ✅ SELESAI |
| 2 | Paket, router, customer, invoice, `paid_until`, cron invoices + isolir | ✅ SELESAI |
| 3 | Gateway 5 provider, webhook pipeline, order hotspot, voucher | ✅ SELESAI |
| 4 | Modul 2, 3, 4: akun persisten, QRIS unik, garansi | ✅ SELESAI |
| 5 | Modul 8: QRIS TLV, kode tetap, poster, claim, rekonsiliasi | ✅ SELESAI |
| 6 | Modul 5 captive portal RTRWNET | ✅ SELESAI |
| 7 | Portal pelanggan, analytics, CSV, rekonsiliasi umum dan batch | ✅ SELESAI |
| 8 | Deploy MikroTik x86 tar manual, cloudflared, scheduler, backup drill | ⬜ butuh perangkat |
| 9 | Modul 9 hitung, snippet, preset, journal, export import | ✅ SELESAI |
| 10 | Modul 9 apply dan restore, CIDR tepercaya | ✅ SELESAI |
| 11 | Modul 10 LAN dan WireGuard, catatan handshake | ⬜ butuh perangkat |
| 12 | Modul 10 ZeroTier container remote test, spike §17.8.5 | ⬜ butuh perangkat |
| 13 | Modul 6 simulator + Modul 7 API tester **penuh**: dispatch tertest, guard tertest | ✅ SELESAI 23 Des 2026 (19 test baru: sign/bypass/idempotensi/run ter-mask/audit, SSRF-safe, qris_static ditolak, redirect ditolak, mask termasuk jalur error, flag OFF 403, production guard) + 2 koreksi masking §4.7 |
| 14 | Hardening, ukur size dan RAM, checklist rilis Lampiran C | ⬜ butuh perangkat (ukur) |

Status bab lain: DoD §20 sebagian terpenuhi di level kode+test sandbox (bukti perangkat ⬜); gerbang §21.2–21.4 tetap terbuka sesuai desain, keputusan tertutup §21.5 dihormati; mitigasi §22 kode SELESAI, risiko operasional perangkat ⬜; rilis §23 SELESAI (kode): tag semver+`-amd64`, Changelog v1.1.0 ada, jalur rollback tertulis di README.

## Rencana lanjutan — urutan kerja di chat berikutnya

1. **Chat lanjutan — selesaikan fase 13 penuh di sandbox (satu-satunya sisa kerja kode): ✅ TUNTAS 23 Des 2026.**
   - ✅ Tertest dispatch Modul 6: pipeline webhook sama terbukti (sign tripay/midtrans melunasi order + voucher, bypass ditolak verifikasi tanpa efek, dobel efek 1 kali), `simulator_runs` signature ter-mask, audit `simulator.dispatch`.
   - ✅ Tertest Modul 7: host dari config + whitelist path + method GET/POST/DELETE, URL absolut & redirect ditolak, `qris_static` ditolak jelas, secret ter-mask di `api_tester_runs` — termasuk jalur error (2 koreksi kode: mask jalur error + mask array bersarang).
   - ✅ Production guard keduanya: boot gagal tanpa `*_ALLOW_IN_PRODUCTION=true` (tertest `config.Validate`), route 403 saat flag OFF (tertest HTTP).
   - ✅ `go build`, `go vet`, `go test ./...`, `go test -race ./...` lulus semua (63 test) — berhenti testing sesuai instruksi.
   - ✅ Commit + push per lapisan: `a79f073` (test) dan `b1d07b6` (docs) di remote `main`.
2. **Update dokumen pasca-fase 13: ✅ TUNTAS 23 Des 2026.** `README.md` (status uji 63 test, modul 6–7) dan `Changelog.md` (fase 13 + koreksi masking) ter-push via `b1d07b6`. Dokumen rencana revisi (212 KB) sudah dicentang fase 13 — tersimpan di `download/` dan commit lokal; **sync file 212 KB ini ke remote didefer ke push akhir chat terakhir** (terlalu besar untuk satu panggilan API plugin; aman karena remote tidak kehilangan apa pun — hanya centang status).
3. **Chat terakhir — eksekusi `PROMPT-LANJUTAN-Universal.txt`:** verifikasi backup di folder download, sinkronkan dokumen rencana revisi 212 KB ke remote (PLAN A plugin atau PAT → git push commit lokal), verifikasi repo di browser/API, perbarui checklist dokumen ini.
4. **Di luar sandbox (butuh perangkat Anda, tidak menghambat kode):** fase 0, 8, 11, 12, dan pengukuran fase 14 — dicatat apa adanya di dokumen rencana saat buktinya ada.

## PLAN A — Push otomatis (plugin GitHub terautentikasi — jalur utama saat ini)

1. Assistant mendorong commit langsung ke `main` via GitHub plugin — riwayat commit yang ada **tidak hilang**, commit baru selalu ditambahkan di atasnya (dilarang force push).
2. Untuk sesi tanpa plugin: buat PAT fine-grained (Settings → Developer settings → Fine-grained tokens → Generate new token), nama `billas-go-x86-push`, **Expiration: 7 hari**, **Repository access: Only select repositories** → hanya `Billas-Go-x86`, **Permissions: Contents = Read and write**.
3. Tempel token di chat, assistant menjalankan `bash /home/z/my-project/scripts/push_billas.sh <token>` dengan fetch + rebase di atas commit terakhir.
4. Setelah push sukses via PAT, langsung **hapus/revoke token**.

Struktur commit yang disarankan (dipakai pada push inti, dipertahankan untuk commit lanjutan):

1. `feat: kode inti billing` (config, store, schema 23 tabel, domain uang, burst, qris)
2. `feat: integrasi eksternal` (gateway 5 provider, rosapi RouterOS)
3. `feat: service layer & API` (session, middleware, handlers, 73 route)
4. `feat: UI template + statik embed`
5. `build: Dockerfile, compose, CI, script deploy MikroTik`
6. `docs: README, Changelog, dokumen rencana dicentang, backup plan`

## PLAN B — Upload manual via web GitHub (tanpa token sama sekali)

1. Unduh `Billas-Go-x86-full-source.zip` dari folder download chat ini
2. Ekstrak ZIP di PC (hasil: `cmd/`, `internal/`, `docker/`, `deploy/`, `.github/`, dll.)
3. Buka `github.com/Randy122-reso/Billas-Go-x86` (repo sudah ada dan sudah berisi kode — upload hanya untuk kasus repo rusak/hilang)
4. Klik **Add file → Upload files**, seret seluruh isi hasil ekstrak, commit ke `main`
5. Commit message: `feat: Billas Go v1.1.0 X86 Edition — sinkron ulang kode lengkap`
6. File yang sudah ada tidak bisa diunggah duplikatnya — biarkan versi repo jika isinya sama

Batas praktis upload web: sekitar 100 file per sekali seret — unggah per folder bila perlu.

## PLAN C — Jika sesi terputus sebelum push

Semua data tetap aman karena tersimpan permanen di `/home/z/my-project/download/`.

1. Buka chat baru
2. Tempel isi `PROMPT-LANJUTAN-Universal.txt` (sesuai rencana: chat terakhir)
3. Assistant membaca ulang file backup + dokumen ini, lalu melanjutkan dari titik yang sama

Karena itu dokumen ini selalu diperbarui **sebelum** push berikutnya, bukan sesudah.

## PLAN D — Push dari PC sendiri

```bash
# Repo sudah ada di GitHub — sinkronkan perubahan baru saja
git clone https://github.com/Randy122-reso/Billas-Go-x86.git
cd Billas-Go-x86
# salin/terapkan perubahan, lalu:
git add .
git commit -m "feat: Billas Go v1.1.0 X86 Edition — lanjutan fase tersisa"
git push origin main
```

GitHub meminta autentikasi: gunakan token PAT (bukan password akun), atau login sekali lewat GitHub CLI (`gh auth login`).

## Checklist keamanan & kebersihan repo — hasil pemeriksaan 23 Des 2026

- ☑ Tidak ada file rahasia ter-upload: hanya `.env.example` berisi nilai contoh/kosong; tidak ada `.env`, token, password, dump database
- ☑ `.gitignore` ada di root (menutup `.env`, `*.db`, `bin/`, `dist/`)
- ☑ `README.md` menjelaskan build, operasional, dan SOP BRImerchant
- ☑ `LICENSE` MIT
- ☑ Repo terverifikasi via clone + API: 128 file, struktur sesuai §9, workflow CI `build-push.yml` terdaftar
- Token PAT: n/a saat ini (plugin); wajib revoke bila suatu saat memakai PAT

## Checklist cepat eksekusi

| Langkah | Status |
| --- | --- |
| File backup lengkap di folder download | ☑ (ZIP sumber penuh + dokumen ini + rencana revisi 23 Des) |
| Data proyek (owner/repo/branch) sudah diisi di bagian 0 | ☑ |
| Tes proyek lulus semaksimal mungkin di lingkungan yang ada | ☑ build/vet/test/race lulus 23 Des 2026 (**73 test**, fase 13 + verifikasi §14–15 + audit pasca-push claim/isolir/kode-tetap termasuk); smoke perangkat ⬜ di luar sandbox |
| `PROMPT-LANJUTAN.txt` sudah dibuat | ☑ dipegang pengguna (`PROMPT-LANJUTAN-Universal.txt`) — dieksekusi di chat terakhir, tidak diedit sekarang |
| Repo target ada dan kondisinya diketahui | ☑ sudah berisi kode: 128+ file, 13 commit |
| Plan dipilih (A / B / C / D) | ☑ A via plugin GitHub; B/D cadangan |
| Push/upload sukses | ☑ tuntas 23 Des 2026 — pengguna push sendiri `3207de9` (squash + force-push): berisi fase 13 + verifikasi §14 + koreksi UI §15 + dokumen; tree identik bit-per-bit dengan verifikasi sandbox |
| Token dihapus (khusus PAT) | n/a |
| Repo terverifikasi di browser | ☑ via clone + API 23 Des 2026; ☑ verifikasi ulang via fetch 23 Des 2026 (`git fetch` + hash tree sama) |
| Fase 13 penuh (sisa kerja sandbox: dispatch + tertest Modul 6–7) | ☑ tuntas 23 Des 2026 — 19 test baru, total 63, build/vet/test/race hijau; push `a79f073` |
| README / Changelog / file relevan diperbarui pasca-fase 13 | ☑ tuntas 23 Des 2026 — push `b1d07b6`; dokumen rencana dicentang (sync 212 KB di push akhir) |
| Verifikasi bagian 14 Alur Inti v1.1 (§14.1–14.11) | ☑ tuntas 23 Des 2026 — semua alur ada di kode + test, tanpa perubahan perilaku baru; README/Changelog/doc rencana §14/BACKUP-PLAN diperbarui; testing dihentikan setelah hijau |
| Verifikasi bagian 15 UI/Views (§15.1–15.4) + spot-check §16–24 | ☑ tuntas 23 Des 2026 — 5 cacat render ditemukan & diperbaiki (layout incomplete = semua halaman body kosong, CSRF-in-range 7 template, menu admin flag-gated via resolver, `wifi/payment.html` dirender di `?stage=pay`, navigasi peran); 25 halaman + voucher tertest ter-render utuh lewat handler nyata; §16–24 bukti ada (test header/rate-limit/CSRF, file deploy, rollback README); total 69 test hijau; testing dihentikan |
| Sinkronisasi dokumen rencana revisi 212 KB ke remote | ☑ tuntas 23 Des 2026 — versi revisi (berisi koreksi §10/§14/§15) sudah di `origin/main` lewat push `3207de9` |
| Verifikasi ulang pasca-push (§15 hingga akhir) | ☑ 23 Des 2026 — fetch origin, hash tree lokal = remote (`cc8b9534…`), perbaikan kunci §15 dicek di blob remote (layout define, MenuFlags, csrfField escape, stage=pay, catatan koreksi doc §15); kesimpulan: §0–24 selesai di level kode, sisa hanya uji perangkat fisik (§17.8.5 spike ZeroTier, §18.3 smoke, §18.4 ukur size/RAM) |
| Eksekusi `PROMPT-LANJUTAN-Universal.txt` + push akhir + verifikasi repo | ☑ tuntas 23 Des 2026 — push dilakukan pengguna, verifikasi ulang selesai; hanya pembaruan dokumen ini yang menjadi commit lokal kecil berikutnya (opsional di-push dengan cara yang sama) |
