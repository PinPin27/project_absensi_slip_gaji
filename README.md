# Sistem Penggajian Konveksi Mitra Jaya

Aplikasi web penggajian dan absensi internal untuk Konveksi Mitra Jaya, dirancang untuk mengelola sekitar 40 pekerja (harian dan bulanan) secara akurat, transparan, dan dapat diaudit. Dibangun menggunakan bahasa pemrograman Go murni dengan arsitektur bersih (*Clean Architecture/Standard Library*), terintegrasi dengan database MariaDB/MySQL pada XAMPP.

---

## 1. Prasyarat Lingkungan

- **Sistem Operasi**: Windows 10/11 (atau yang setara)
- **Go**: Versi 1.22 atau yang lebih baru
- **Database**: XAMPP (MariaDB 10.4+ / MySQL 5.7+)
- **Browser**: Google Chrome, Mozilla Firefox, Microsoft Edge, atau peramban modern lainnya

---

## 2. Panduan Instalasi dan Menjalankan Aplikasi

Semua perintah dijalankan di terminal Windows (**PowerShell** atau **Command Prompt**). Tidak memerlukan bash atau `make`.

### Langkah 1: Menyalakan Modul MySQL di XAMPP
1. Buka aplikasi **XAMPP Control Panel**.
2. Pada baris modul **MySQL**, klik tombol **Start**.
3. Pastikan indikator modul **MySQL** berwarna hijau dan menampilkan port default `3306`.
   *(Modul Apache tidak wajib dinyalakan, karena server web dijalankan langsung oleh Go di port `:8080`)*.

### Langkah 2: Menyiapkan Database (`cmd/setup`)
Buka terminal (PowerShell atau CMD) di folder proyek:
```powershell
go run ./cmd/setup
```
Perintah ini otomatis:
1. Memastikan database `penggajian` dibuat dengan enkoding `utf8mb4`.
2. Mengeksekusi tabel-tabel dan pengaturan bawaan dari `schema.sql`.
3. Mengeksekusi seluruh trigger integritas data dan penguncian periode dari `triggers.sql`.

> **Catatan Alternatif**:  
> Jika `cmd/setup` mengalami kendala saat memproses statement `DELIMITER` pada `triggers.sql`, Anda dapat menjalankan trigger secara langsung menggunakan CLI MySQL bawaan XAMPP:
> ```powershell
> C:\xampp\mysql\bin\mysql.exe -u root penggajian < triggers.sql
> ```

> **Tips Memulai dengan Data Pekerja Sendiri (Tanpa Data Contoh)**:  
> Jika Anda ingin menginput seluruh data pekerja sendiri secara manual dari awal (tanpa data 11 pekerja contoh), Anda cukup menjalankan setup dan langsung menyalakan server (tanpa `go run ./cmd/seed`):
> ```powershell
> go run ./cmd/setup -reset
> go run ./cmd/server
> ```
> Atau jika sudah terlanjur mengisi data contoh dan ingin mengosongkan pekerja sambil mempertahankan akun `admin` dan `pemilik`:
> ```powershell
> go run ./cmd/setup -bersihkan-pekerja
> ```

### Langkah 3: Mengisi Data Contoh (`cmd/seed`) (Opsional untuk Demo)
Jalankan perintah pengisian data awal jika ingin menguji seluruh alur kerja sistem dengan 11 pekerja contoh:
```powershell
go run ./cmd/seed
```
Skrip ini mengeksekusi `seed_data.sql` yang berisi data 11 pekerja (pekerja harian dan bulanan), riwayat upah (termasuk kasus kenaikan upah di tengah periode), jadwal shift, data absensi siap hitung, permohonan kasbon, serta akun login.

### Langkah 4: Menjalankan Server Web (`cmd/server`)
Nyalakan server aplikasi:
```powershell
go run ./cmd/server
```
Setelah server aktif, buka peramban dan akses alamat:
```
http://localhost:8080
```

---

## 3. Akun Pengguna Bawaan (Demo)

Sistem membedakan hak akses dan menu antarmuka berdasarkan peran pengguna:

| Peran | Nama Pengguna (*Username*) | Kata Sandi (*Password*) | Lingkup Hak Akses |
|---|---|---|---|
| **ADMIN** | `admin` | `admin123` | Mengelola data master pekerja & upah, jadwal shift mingguan, input absensi massal harian, pengajuan kasbon, pembuatan periode, perhitungan gaji (*Hitung*), pengajuan tutup periode, input koreksi manual, pengaturan shift & libur nasional, dan audit log. |
| **PEMILIK** | `pemilik` | `owner123` | Melihat dasbor eksekutif, pratinjau hasil perhitungan periode, **menyetujui & menutup periode (*Setujui dan Tutup*)**, mengunduh slip gaji (PDF & cetak massal), melihat rekapitulasi biaya gaji dan lembur (layar & PDF), melihat riwayat koreksi, serta memantau audit log. |

> **PERINGATAN KEAMANAN**:  
> Segera ubah kata sandi default pengguna sebelum sistem digunakan pada lingkungan produksi sebenarnya!

---

## 4. Konfigurasi Sistem (DSN & Port)

Secara default, aplikasi membaca konfigurasi dari *environment variables* atau menggunakan nilai bawaan berikut:

- **Database DSN Default**:
  ```
  root:@tcp(127.0.0.1:3306)/penggajian?parseTime=true&loc=Asia%2FJakarta
  ```
- **Port Server Web**: `:8080`
- **Zona Waktu**: `Asia/Jakarta` (WIB)

Jika ingin mengganti konfigurasi tanpa mengubah kode, atur *environment variable* sebelum menjalankan server:
```powershell
$env:DB_DSN="root:password_baru@tcp(127.0.0.1:3306)/penggajian?parseTime=true&loc=Asia%2FJakarta"
$env:PORT="8080"
go run ./cmd/server
```

---

## 5. Ringkasan Alur Kerja Penggajian

1. **Jadwal Shift**: Admin mengatur shift mingguan atau menggunakan fitur "Salin dari Minggu Lalu".
2. **Absensi Massal**: Admin menginput absensi harian (HADIR/ALPA/SAKIT/IZIN/CUTI) beserta jam masuk dan keluar secara massal per tanggal.
3. **Kasbon**: Admin mencatat kasbon pekerja (maksimal 50% dari gaji/upah acuan).
4. **Hitung Gaji**:
   - Admin membuka menu **Periode & Hitung**.
   - Klik tombol **Hitung** pada periode yang aktif.
   - Sistem memvalidasi absensi janggal, menghitung upah pokok, lembur berjenjang (1,5x dan 2x), potongan terlambat, potongan alpa, potongan kasbon, dan koreksi dari periode sebelumnya.
5. **Ajukan Tutup**:
   - Admin memeriksa pratinjau hasil perhitungan.
   - Admin menekan tombol **Ajukan Tutup** (status periode berubah menjadi `PENDING_APPROVAL`).
6. **Setujui & Tutup (Pemilik)**:
   - Pemilik login dan memeriksa pratinjau.
   - Pemilik menekan tombol **Setujui dan Tutup** (status periode berubah menjadi `CLOSED`).
   - Trigger database mengunci seluruh absensi, jadwal, dan kasbon pada periode tersebut agar tidak dapat diubah/dihapus lagi.
7. **Penerbitan Slip & Rekap**:
   - Slip gaji per pekerja dapat dicetak langsung atau diunduh sebagai PDF.
   - Admin atau Pemilik dapat menggunakan fitur **Cetak Semua Slip** (layout cetak khusus ramah printer).
   - Laporan **Rekapitulasi Biaya Gaji** dapat dipantau di layar dan diunduh dalam format PDF Lanskap.
8. **Koreksi Gaji (Cara A - Manual)**:
   - Jika terdapat selisih atau komplain setelah periode ditutup, Admin dapat menginput koreksi (nominal positif/negatif disertai alasan).
   - Koreksi akan otomatis dibayarkan atau dipotongkan pada perhitungan periode berikutnya.

---

## 6. Daftar Asumsi Sistem

Sesuai ketentuan spesifikasi, sistem mengimplementasikan asumsi-asumsi operasional berikut:
1. **Pemisahan Peran Tegas**: Hak akses dibatasi di level rute server (menghasilkan status HTTP 403 Forbidden bila URL diakses di luar wewenang).
2. **Perhitungan Presisi Uang**: Menggunakan library `github.com/shopspring/decimal` tanpa tipe data `float` untuk menjamin tidak ada pembulatan floating point yang merugikan. Format tampilan moneter adalah format Rupiah standar Indonesia: `Rp 1.234.567,89`.
3. **Basis Kasbon Harian**: Nilai default parameter pengaturan `kasbon_basis_harian` adalah `UPAH_HARIAN` (plafon kasbon dihitung dari 50% upah harian yang berlaku).
4. **Periode Bulanan**: Dimulai dari tanggal 16 bulan sebelumnya hingga tanggal 15 bulan berjalan, dengan hari pembayaran pada tanggal 15 (`tgl_selesai`).
5. **Batas Jam Server untuk Hitung Gaji**: Peringatan konfirmasi ditampilkan bila tombol *Hitung* ditekan pada hari yang sama dengan akhir periode sebelum pukul 23:00 WIB, untuk memastikan shift siang (berakhir pukul 23:00) telah selesai dan terdata.
6. **PDF Hitam Putih / Ramah Cetak**: Dokumen slip gaji dan rekap gaji didesain bersih dan hemat tinta printer untuk keperluan operasional konveksi.
7. **Integritas Periode Tertutup**: Ditegakkan dua lapis: melalui validasi logika service Go dan penegakan ketat trigger database MySQL/MariaDB (Error 1644 ditampilkan ramah di antarmuka).

---

## 7. Pengujian (*Testing*)

Untuk menjalankan seluruh unit test mesin penggajian (16 kasus uji Bagian 6) dan pemformat mata uang/tanggal:
```powershell
go test -v -count=1 ./internal/payroll/... ./internal/format/...
```
Untuk menguji seluruh paket (termasuk *service layer*):
```powershell
go test -count=1 ./...
```

