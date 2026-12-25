# SSH Monitor

Aplikasi web Go ringan untuk mengelola server SSH dalam workspace dan menjalankan perintah yang tersimpan.

## Persyaratan

- Docker Desktop dengan Docker Compose, atau Go 1.22+ dan PostgreSQL 17+
- OpenSSH client dan `sshpass` tersedia untuk aplikasi
- Kunci host server sudah dipercaya dan tercatat di `known_hosts`

## Menjalankan dengan Docker Compose

1. Salin berkas konfigurasi lingkungan contoh, lalu sesuaikan isinya:

   ```powershell
   Copy-Item .env.example .env
   ```

2. Atur `POSTGRES_PASSWORD` dengan kata sandi yang kuat. Atur `SSH_DIR` ke direktori yang berisi berkas `known_hosts`. Jaga kerahasiaan `.env`; berkas ini tidak disertakan di Git.

   Saat pertama kali dijalankan, aplikasi menambahkan akun administrator ke database PostgreSQL yang sudah ada tanpa menghapus tabel atau data. Atur `ADMIN_INITIAL_USERNAME` dan `ADMIN_INITIAL_PASSWORD` di `.env` untuk menentukan akun administrator pertama. Jika kata sandi awal tidak diisi, aplikasi membuat kata sandi lima karakter dan menampilkannya satu kali di log aplikasi (`docker compose logs app`). Kata sandi dibatasi hingga lima karakter tanpa persyaratan kompleksitas.

3. Jalankan aplikasi dan database:

   ```powershell
   docker compose up -d --build
   ```

4. Buka [http://127.0.0.1:8080](http://127.0.0.1:8080). Setiap halaman juga memiliki URL langsung:
   - Monitoring SSH: `http://127.0.0.1:8080/monitoring-ssh`
   - URL Checker: `http://127.0.0.1:8080/url-checker`
   - DBeaver Connection: `http://127.0.0.1:8080/dbeaver-connection`
   - Report: `http://127.0.0.1:8080/report`
   - Manajemen User: `http://127.0.0.1:8080/manajemen-user` (khusus administrator)

Masuk menggunakan akun administrator awal. Administrator dapat membuat pengguna, memberikan akses ke Monitoring SSH, URL Checker, dan DBeaver Connection, serta mengelola akun administrator. Kata sandi pengguna disimpan sebagai hash PBKDF2 dengan salt. Sesi login menggunakan cookie HTTP-only dan berakhir setelah 12 jam.

Workspace, koneksi SSH beserta riwayatnya, daftar URL tersimpan beserta riwayatnya, serta koneksi dan kueri Oracle milik setiap pengguna dipisahkan. Saat migrasi aditif, konfigurasi modul yang sudah ada diberikan kepada administrator pertama. Administrator dapat mengubah kata sandi pengguna melalui **Manajemen User**. Kata sandi baru dapat berisi karakter apa pun dan dibatasi hingga lima karakter.

Aplikasi hanya menerima koneksi lokal dari komputer host. Untuk mengganti port lokal, atur `APP_PORT` di `.env`. Bangun ulang aplikasi setelah mengubah kode sumber:

```powershell
docker compose up -d --build app
```

## Workspace

- Menu workspace berada di bawah header SSH Monitor. Pilih workspace untuk membuka koneksi, formulir, hasil pemeriksaan, dan riwayatnya.
- Pilih **+ Workspace**, masukkan judul, lalu workspace kosong akan terbuka. Tambahkan koneksi SSH di sana dengan memilih **Create**.
- Pilih **Edit** pada workspace untuk mengubah judulnya.
- Tombol workspace akan tersusun ke baris berikutnya jika ruang horizontal tidak cukup.
- Setiap workspace memiliki tombol **Run** sendiri. Tombol ini menjalankan semua koneksi tersimpan di workspace tersebut. Saat proses berjalan, tombol berubah menjadi **Cancel**.
- Pilih tombol **X** pada workspace untuk menghapusnya. Setelah dikonfirmasi, semua koneksi dan riwayat pemeriksaan workspace itu akan dihapus secara permanen. Workspace bawaan juga dapat dihapus.
- **Run All** menjalankan semua workspace. Selama proses berlangsung, tombol berubah menjadi **Cancel All**.
- Tombol **Run** pada panel koneksi hanya menjalankan koneksi terpilih di workspace yang sedang dibuka. Saat berjalan, tombol berubah menjadi **Cancel**.
- Hasil menampilkan tanggal dan waktu proses di samping judul serta setiap hasil server. Gunakan ikon segarkan pada kartu hasil untuk menjalankan ulang pemeriksaan server tersebut dan menambahkan entri riwayat.
- Koneksi, perintah tersimpan, dan riwayat pemeriksaan dipisahkan per workspace. Workspace terpilih diingat di browser ini.
- Saat migrasi database, koneksi dan riwayat yang sudah ada otomatis dimasukkan ke **Default workspace**.

## URL Checker

- Buka **URL Checker** dari menu modul.
- Masukkan satu URL HTTP atau HTTPS di setiap baris. Pilih **Load** untuk memuat daftar tersimpan. Tombol **Simpan URL** ada di menu tiga titik.
- Pilih **Jalankan pemeriksaan** untuk memeriksa hingga 100 URL secara bersamaan, dengan maksimal 10 URL diproses sekaligus. Setiap permintaan memiliki batas waktu 10 detik.
- Waktu pemeriksaan terbaru ditampilkan di samping judul modul. Riwayat URL ditampilkan per halaman sebanyak 15 entri dan dapat dihapus berdasarkan usia atau seluruhnya.

## Report

- Buka **Report** untuk melihat pohon koneksi SSH yang dikelompokkan berdasarkan workspace, URL tersimpan, dan kueri database yang dikelompokkan berdasarkan koneksi.
- Centang item yang ingin dijalankan, lalu pilih **Run pilihan**. Pemeriksaan SSH dan URL memakai proses modul masing-masing; kueri database terpilih dijalankan satu per satu.
- Setiap hasil ditampilkan sebagai kartu report. Seret kartu untuk mengubah urutannya; tata letak disimpan di browser untuk pengguna saat ini.
- Administrator dapat memberikan akses **Report** melalui **Manajemen User**. Pengguna juga memerlukan akses ke modul sumber yang ingin disertakan.

## DBeaver Connection

- Tambahkan koneksi Oracle, PostgreSQL, atau MySQL dengan mengisi host, port, database atau nama layanan, nama pengguna, dan kata sandi.
- Kata sandi menggunakan penyimpanan kredensial terenkripsi yang sama dengan kata sandi SSH. Saat mengedit koneksi, biarkan kolom kata sandi kosong untuk mempertahankan kata sandi tersimpan.
- Setiap koneksi dapat memiliki satu atau beberapa editor SQL bernama. Tambahkan, ubah nama, simpan, jalankan, atau hapus kueri secara terpisah tanpa mengubah kueri lain pada koneksi tersebut.
- Kueri memiliki batas waktu 30 detik. Hasil dibatasi hingga 200 baris, 50 kolom, dan 1 MiB. Container aplikasi harus dapat menjangkau setiap database tujuan.

## Koneksi dan perintah SSH

Untuk menambahkan server, masukkan alamat IPv4, nama pengguna SSH, kata sandi, port, dan perintah, lalu pilih **Tambah server**. **Test Connection** memeriksa akses SSH menggunakan host, nama pengguna, kata sandi, dan port saat ini tanpa menyimpan koneksi.

Gunakan ikon duplikat pada koneksi untuk mengisi formulir koneksi baru dengan host, nama pengguna, port, dan perintah dari koneksi tersebut. Kolom kata sandi dikosongkan agar Anda dapat memasukkan kredensial untuk koneksi baru.

Panel edit koneksi berisi semua kolom: alamat IP, nama pengguna, kata sandi, port SSH, dan perintah. Saat editor dibuka, kata sandi tersimpan dimuat ke kolom kata sandi; gunakan ikon mata untuk menampilkan atau menyembunyikannya. Kosongkan kolom tersebut agar kata sandi saat ini tetap digunakan. Pilih **Batal** untuk menutup formulir tambah atau edit tanpa menyimpan perubahan.

Kata sandi SSH dienkripsi sebelum disimpan di PostgreSQL. Kunci enkripsi dibuat otomatis dan disimpan di volume Docker persisten `app_data`. Simpan volume ini bersama `postgres_data` saat mencadangkan atau memindahkan instalasi. Jika kunci hilang, kata sandi tersimpan tidak dapat dibaca.

OpenSSH menerapkan pemeriksaan kunci host secara ketat. Tambahkan dan verifikasi kunci host server di berkas `known_hosts` yang dipasang sebelum membuat koneksi. Setiap perintah koneksi dikirim ke server SSH sesuai isinya. Perintah memiliki batas waktu 15 detik; maksimal lima koneksi dijalankan bersamaan dalam setiap proses workspace.

Hasil dan galat proses disimpan di riwayat PostgreSQL dan ditampilkan 15 entri per halaman. Gunakan tombol sebelumnya dan berikutnya untuk melihat entri lain. Toolbar riwayat dapat menghapus entri dari satu jam terakhir, hari ini (Asia/Bangkok), 3 atau 7 hari terakhir, atau seluruh riwayat workspace aktif. Lindungi volume database beserta cadangannya.

## Menghentikan aplikasi dan mengelola data

Hentikan container tanpa menghapus data:

```powershell
docker compose down
```

Hapus kedua volume Docker persisten beserta semua koneksi, kata sandi, data workspace, dan riwayat:

```powershell
docker compose down -v
```

## Menjalankan tanpa Docker

Atur `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD`, dan `DB_SSLMODE`, lalu jalankan:

```powershell
go run ./cmd/monitor
```

Alamat bawaan adalah `http://127.0.0.1:8080`. Gunakan `SSHMONITOR_ADDR` untuk mengubahnya. PostgreSQL harus tersedia, dan `ssh` serta `sshpass` harus ada di `PATH`.

## Struktur proyek

- `cmd/monitor`: titik masuk aplikasi
- `internal/app`: API HTTP, pengelolaan workspace, dan UI web yang disertakan di aplikasi
- `internal/sshcheck`: validasi SSH dan eksekusi perintah
- `internal/storage`: penyimpanan PostgreSQL dan migrasi skema
- `Dockerfile`: build image multi-tahap dan runtime non-root
