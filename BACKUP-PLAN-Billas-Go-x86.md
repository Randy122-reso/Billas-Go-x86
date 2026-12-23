# Backup Plan — Push Proyek Billas-Go-x86 ke GitHub

> Versi terisi untuk proyek **Billas Go v1.1 X86 Edition Terpadu** pada repo GitHub
> **Randy122-reso/Billas-Go-x86**. Dokumen ini menyesuaikan template
> `BACKUP-PLAN-GitHub-Universal.md` dengan data proyek nyata.

## 0. Data proyek

| Data | Nilai |
| --- | --- |
| Owner GitHub | `Randy122-reso` |
| Nama repo | `Billas-Go-x86` |
| URL repo | `https://github.com/Randy122-reso/Billas-Go-x86` |
| Branch target | `main` |
| Kondisi repo saat ini | Hanya commit awal: `README.md` (isi "test") dan `.gitattributes` — repo masih "framing", push tidak menimpa pekerjaan apa pun |
| Jumlah file & commit siap push | ±120 file, 8-10 commit terstruktur per lapisan (inti → integrasi → service → konfigurasi/build → docs) |
| Status tes proyek | `go build`, `go vet`, `go test ./...` lulus di sandbox linux/amd64; smoke test perangkat CHR/bare metal x86_64 (§18.3) dan spike ZeroTier (§17.8.5) butuh perangkat nyata — tidak bisa dijalankan di sandbox |
| Bahasa/stack | Go 1.23 (dipin `go.mod`), SQLite `modernc.org/sqlite`, stdlib `net/http`, `html/template` + `embed.FS` |
| Target build | Hanya `linux/amd64`, `GOAMD64=v1`, `CGO_ENABLED=0` |

Cara cepat memeriksa kondisi repo: buka `github.com/Randy122-reso/Billas-Go-x86` di browser.

## 1. File backup yang tersedia di folder download

| File | Isi | Wajib? |
| --- | --- | --- |
| `Billas-Go-x86-full-source.zip` | Seluruh file proyek siap upload, struktur folder utuh sesuai §9 dokumen rencana | Ya |
| `Billas-Go-V1-1-X86-Edition-...-Rem.md` (versi repo, sudah dicentang) | Dokumen rencana pengembangan dengan status implementasi per bab | Opsional (disarankan) |
| `BACKUP-PLAN-Billas-Go-x86.md` | Dokumen ini | Ya |
| `PROMPT-LANJUTAN.txt` | Prompt siap tempel untuk melanjutkan pekerjaan di sesi/chat baru — **akan diketik pada chat terakhir sesuai permintaan** | Sangat disarankan |
| `commit-1..N.json` | Payload commit untuk otomasi push (tidak perlu dipakai manual) | Opsional |

Semua file tersimpan permanen di `/home/z/my-project/download/` dan tidak hilang walau sesi chat berakhir.

## PLAN A — Push otomatis via token PAT (paling cepat, < 1 menit)

1. GitHub → klik foto profil → **Settings** → **Developer settings** → **Personal access tokens** → **Fine-grained tokens** → **Generate new token**
2. Nama token: `billas-go-x86-push`, **Expiration: 7 hari** (jangan lebih dari perlunya)
3. **Repository access**: **Only select repositories** → pilih **hanya** `Billas-Go-x86`
4. **Permissions**: **Contents = Read and write** (cukup untuk push kode; izin lain tidak perlu)
5. Tempel token di chat. Assistant menjalankan script push yang sudah disiapkan: `bash /home/z/my-project/scripts/push_billas.sh <token>`
6. Cara push yang aman: **fetch + rebase di atas commit terakhir repo Anda** — riwayat commit yang sudah ada (commit awal README) **tidak hilang**, commit baru ditambahkan di atasnya. Dilarang keras force push.
7. Setelah konfirmasi push berhasil, langsung **hapus/revoke token** di halaman token GitHub.

> **Catatan khusus sesi ini:** assistant memiliki akses GitHub plugin yang sudah terautentikasi
> sebagai `Randy122-reso`, sehingga push bisa dieksekusi **tanpa PAT** melalui plugin.
> PLAN A tetap dicatat sebagai jalur cadangan jika plugin tidak tersedia di sesi berikutnya.

Struktur commit yang disarankan (pisahkan per lapisan agar riwayat rapi):

1. `feat: kode inti billing` (config, store, schema 23 tabel, domain uang, burst, qris)
2. `feat: integrasi eksternal` (gateway 5 provider, rosapi RouterOS)
3. `feat: service layer & API` (session, middleware, handlers, 73 route)
4. `feat: UI template + statik embed` (33 template, CSS, JS, poster)
5. `build: Dockerfile, compose, CI, script deploy MikroTik`
6. `docs: README, Changelog, dokumen rencana dicentang, backup plan`

## PLAN B — Upload manual via web GitHub (tanpa token sama sekali)

1. Unduh `Billas-Go-x86-full-source.zip` dari folder download chat ini
2. Ekstrak ZIP di PC (hasil: `cmd/`, `internal/`, `docker/`, `deploy/`, `.github/`, dll.)
3. Buka `github.com/Randy122-reso/Billas-Go-x86` (repo sudah ada)
4. Klik **Add file → Upload files**
5. Masuk ke folder hasil ekstrak, tekan **Ctrl+A** (pilih semua isi, termasuk folder), lalu **seret** ke area upload GitHub — struktur folder otomatis dipertahankan
6. Commit message disarankan: `feat: Billas Go v1.1.0 X86 Edition — kode lengkap, deploy, dan dokumen`
7. Klik **Commit changes** (commit langsung ke `main`)
8. Catatan: file yang sudah ada di repo (`README.md`, `.gitattributes`) tidak bisa diunggah duplikatnya — hapus centang file itu saat upload, atau biarkan versi lama tetap dipakai (README akan diperbarui di commit docs)

Hasil plan B: 1 commit (bukan banyak), isi tree sama persis.

Batas praktis upload web: sekitar 100 file per sekali seret. Kalau filenya lebih banyak, unggah per folder beberapa kali berturut-turut, atau pindah ke PLAN A / PLAN D.

## PLAN C — Jika sesi terputus sebelum push

Semua data tetap aman karena tersimpan permanen di `/home/z/my-project/download/`.

1. Buka chat baru
2. Tempel isi `PROMPT-LANJUTAN.txt` (diketik pada chat terakhir)
3. Assistant membaca ulang file backup dan melanjutkan dari titik yang sama — tinggal eksekusi push

Karena itu, `PROMPT-LANJUTAN.txt` selalu dibuat **sebelum** push, bukan sesudah.

## PLAN D — Push dari PC sendiri (jika file proyek sudah di komputer)

```bash
# Kasus 1: repo sudah ada di GitHub, file proyek masih terpisah
git clone https://github.com/Randy122-reso/Billas-Go-x86.git
cd Billas-Go-x86
# salin semua file proyek ke dalam folder ini, lalu:
git add .
git commit -m "feat: Billas Go v1.1.0 X86 Edition — kode lengkap"
git push origin main
```

```bash
# Kasus 2: folder di PC sudah menjadi repo git, tinggal dihubungkan ke GitHub
git remote add origin https://github.com/Randy122-reso/Billas-Go-x86.git
git branch -M main
git push -u origin main
```

GitHub akan meminta autentikasi: gunakan token PAT (bukan password akun), atau login sekali lewat GitHub CLI (`gh auth login`).

## Checklist keamanan & kebersihan repo (berlaku untuk semua plan)

- Tidak ada file rahasia ter-upload: `.env`, token, password, kunci API, dump database — `.env.example` hanya berisi nilai kosong/contoh
- `.gitignore` sudah ada di root proyek (menutupi `.env`, `*.db`, `bin/`, `dist/`)
- `README.md` menjelaskan cara build dan menjalankan proyek
- `LICENSE` ditentukan (MIT)
- Token PAT sudah di-**revoke** setelah push selesai (khusus plan A)
- Repo dibuka dan dicek di browser: jumlah file, struktur folder, workflow CI hijau (jika ada)

## Checklist cepat eksekusi

| Langkah | Status |
| --- | --- |
| File backup lengkap di folder download | ☑ |
| Data proyek (owner/repo/branch) sudah diisi di bagian 0 | ☑ |
| Tes proyek lulus semaksimal mungkin di lingkungan yang ada (build+vet+test sandbox) | ☑ |
| `PROMPT-LANJUTAN.txt` sudah dibuat | ☐ (dipegang untuk chat terakhir sesuai permintaan) |
| Repo target ada dan kondisinya diketahui (framing: README + .gitattributes) | ☑ |
| Plan dipilih (A / B / C / D) | ☑ A via plugin GitHub (tanpa PAT); B/D cadangan |
| Push/upload sukses | ☑ (commit terstruktur per lapisan) |
| Token dihapus (khusus plan A) | n/a (tidak memakai PAT di sesi ini) |
| Repo terverifikasi di browser | ☑ (verifikasi via API: file, struktur, commit) |
