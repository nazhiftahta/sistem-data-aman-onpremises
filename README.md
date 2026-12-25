# Sistem Data Aman On-Premises

Proyek akhir mata kuliah **Keamanan Data (CDK3CAB3)**, Program Studi Sains Data, Telkom University.  
Backend ini menyimpan data pribadi sintetis pada server **on-premise** (PostgreSQL lokal via Docker Compose), menerapkan kontrol **AAA** (Authentication, Authorization, Accounting), menerbitkan **rilis publik ter-anonimisasi** (`k`-anonymity & `l`-diversity), serta mendukung **backup dan pemulihan bencana**.

- **Dosen Pengampu:** Pratama Azmi Atmajaya
- **Repositori Git:** `https://github.com/nazhiftahta/sistem-data-aman-onpremises`

## Anggota Kelompok & Pembagian Tugas

| Nama | NIM | Fokus & Kode Tugas | File Utama | Reviewer Silang |
| :--- | :--- | :--- | :--- | :--- |
| Juandika Akmal Farros | 103052400021 | Autentikasi & Kueri User (`A1`, `A2`, `A3`, `S1–S2`): password hashing, JWT RS256, cari user, login & lockout 5× → `429`; uji Insomnia `B1–B6` | `internal/auth/password.go`, `internal/auth/jwt.go`, `internal/store/queries.go`, `internal/handler/auth.go` | Ghazy Abdad Taqiyuddin |
| Azka Syamil Deswandi | 103052400040 | Otorisasi & Audit Log (`A4`, `A5`, `A6`, `S4`): AuthN middleware, `RequireRole`, audit middleware, insert audit log; uji Insomnia `C4`, `C7`, `E1–E3` | `internal/middleware/authn.go`, `internal/middleware/authz.go`, `internal/middleware/audit.go`, `internal/store/queries.go` | Juandika Akmal Farros |
| Nazhif Tahta ‘Aunillah | 103052400079 | Anonimisasi & Rilis Publik (`R1–R5`, `S3`, `S5`): fungsi `k`-anonymity & `l`-diversity, kueri & endpoint rilis; uji Insomnia `C1–C2`, `D1` | `internal/anonymize/anonymize.go`, `internal/store/queries.go`, `internal/handler/release.go` | Azka Syamil Deswandi |
| Ghazy Abdad Taqiyuddin | 103052430006 | Backup, Hardening & Dokumentasi (`B1–B3`, Hardening `S`): `backup.sh`, `restore.sh`, `drill.sh` (termasuk perbaikan `'/'`), `policy.json`, `.gitignore`, repo Git, dan koordinasi laporan/slide | `scripts/backup.sh`, `scripts/restore.sh`, `scripts/drill.sh`, `policy.json`, `.gitignore` | Nazhif Tahta ‘Aunillah |

## Prasyarat

- Go (sesuai versi di `go.mod`)
- Docker dengan Docker Compose
- `make`, `openssl`, dan Python 3 (untuk `check_api.py`)
- Di Windows: gunakan WSL (distro Linux) atau Git Bash untuk menjalankan script POSIX `.sh`.

## Menjalankan Proyek (Quick Start)

```bash
make setup
make tidy
make up
make seed
make run
make test
```

> **Catatan `DB_PASSWORD`:** PostgreSQL hanya membaca password saat volume database pertama kali dibuat (pada `make up` pertama). Jika `DB_PASSWORD` diubah setelahnya, jalankan `make reset` agar database dan `.env` kembali sinkron.

Dokumentasi teknis lengkap tersedia pada:
- `docs/API_CONTRACT.md` — spesifikasi endpoint REST API, akun uji (`admin`, `analyst`, `lockout_test`), dan format backup.
- `docs/TESTING.md` — panduan pengujian otomatis.
- `docs/INSOMNIA.md` — panduan pengujian manual dengan Insomnia.
- `docs/GROUP_PLAN.md` — pembagian modul dan mekanisme review silang.

## Konfigurasi Aktif (`policy.json`)

File `policy.json` sudah berstatus `"confirmed": true`:

| Parameter | Nilai | Keterangan |
| :--- | :---: | :--- |
| `release.k` | `5` | Minimal 5 baris per kelompok *quasi-identifier* (syarat KAK: `>= 5`) |
| `release.l` | `2` | Minimal 2 nilai `health_condition` berbeda per kelompok (syarat KAK: `>= 2`) |
| `release.age_band_width` | `10` | Generalisasi usia per rentang 10 tahun |
| `release.postal_prefix_len` | `3` | Generalisasi kode pos 3 digit awal |
| `release.max_suppression_pct` | `35` | Maksimal 35% baris dibuang (minimal 65% terpublikasi) |
| `release.occupation_groups` | 3 grup | `education`, `health`, `other` |
| `backup.rpo_hours` | `24` | Target RPO maksimal 24 jam |
| `backup.rto_minutes` | `30` | Target RTO maksimal 30 menit (`1800` detik) |
| `backup.retention_count` | `7` | Menyimpan 7 arsip backup terbaru |

## Ringkasan Hasil Pengujian Terverifikasi

Pengujian dijalankan pada dataset sintetis hasil seed (`SEED_VALUE=42`: **`612` peserta**, **`3` pengguna**). Log lengkap tersedia pada folder `bukti_uji/`.

| Pengujian | Perintah / Sumber | Hasil |
| :--- | :--- | :--- |
| Unit Test Go | `go test ./... -v` (`bukti_uji/01_make_test.txt`) | **PASS** — `anonymize`, `auth`, `middleware`, `store` (0 `FAIL`, 0 `SKIP`) |
| API Check Otomatis | `python scripts/check_api.py` (`bukti_uji/02_check_api.txt`) | **18/18 PASS** (`All API checks passed.`) |
| Disaster Drill | `scripts/drill.sh` (`bukti_uji/04_make_drill.txt`) | **PASS** — `RPO: 181s <= 86400s`, `rows=612/3`, `RTO: 2s <= 1800s`, backup rusak ditolak |
| Backup & Hardening | `scripts/check-backup.sh` & `scripts/security-check.sh` | Semua aturan logika **PASS** (lihat catatan NTFS di bawah) |
| Rilis Default (`C1`) | `POST /api/v1/release` (`release_id: 3`, `{}`) | **`201 Created`** — `k=5`, `l=2`, `496/612` baris, **`19%` suppression** |
| Eksperimen (`C2`) | `k=5,l=3` / `k=6` / `k=7` / `k=10` | `19,8%` (`201`) / `25,5%` (`201`) / `34,3%` (`201`) / `71,6%` (**`422` ditolak**) |
| Uji Manual Insomnia | `B3–B4`, `B6`, `C4`, `C7`, `D1`, `E1` | `401` identik (`32 B`), `429` lockout, `403` analyst, `401` `alg=none`, `D1` & `E1` `200 OK` |

### Catatan Teknis Pengujian (Windows)
- **Perbaikan `scripts/drill.sh` (baris 27):** kutip ganda `"/"` diubah menjadi kutip tunggal `'/'` agar valid pada sintaks string literal PostgreSQL.
- **Izin file pada Windows NTFS:** pemeriksaan `chmod 600` / `chmod 700` pada `check-backup.sh` dan `security-check.sh` gagal di Windows NTFS karena Git Bash tidak menyimpan bit izin POSIX. Script `scripts/backup.sh` sudah menerapkan `chmod 700` dan `chmod 600` untuk lingkungan Linux/macOS.
- **Line endings:** gunakan `LF` (bukan `CRLF`) pada seluruh file `scripts/*.sh` dan `Makefile`. Di Windows jalankan `git config core.autocrlf input`.
- **Jadwal backup:** saat ini dijalankan secara manual (`make backup` / `sh scripts/backup.sh`); untuk operasional produksi disarankan penjadwalan otomatis harian (`cron` / Task Scheduler).

## Luaran Pengumpulan (KAK Bagian 10)

| Luaran | Keterangan |
| :--- | :--- |
| Folder kerja (`.zip`, LMS saja) | Seluruh folder proyek **termasuk** `.env`, `keys/`, dan `backups/` (jalankan `make backup` tepat sebelum membuat `.zip`) |
| Tautan repositori Git | **Tanpa** `.env`, `keys/`, `backups/`, `bin/`, dan `.gocache/` |
| Slide presentasi | Minimal 12 slide (PPTX atau PDF) sesuai topik KAK Bagian 8 |
| Laporan akhir | PDF dari `docs/REPORT_TEMPLATE.docx` beserta Lampiran A–E |

## Aturan Proyek

- Gunakan pustaka standar Go (`net/http`), `pgx`, `golang-jwt/jwt/v5`, dan `golang.org/x/crypto` (tanpa framework web).
- Semua nilai kueri SQL memakai placeholder (`$1`, `$2`, ...); jangan menggabungkan SQL dengan string.
- JWT RS256 adalah satu-satunya mekanisme autentikasi; jangan pernah mencatat atau meng-commit password, token, atau kunci privat.
- Jangan pernah meng-commit `.env`, `keys/`, atau `backups/`.
- Jangan mengubah `schema.sql` maupun `scripts/security-check.sh`.
