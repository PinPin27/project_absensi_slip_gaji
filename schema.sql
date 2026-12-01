-- =====================================================================
-- Sistem Penggajian Pekerja Harian dan Shift - Konveksi Mitra Jaya
-- Skema MySQL (rancangan awal)
--
-- Catatan umum:
--  * Nilai uang hasil hitung memakai DECIMAL(24,8) agar tidak ada pembulatan.
--    Nilai input (upah, kasbon) memakai DECIMAL(18,2).
--  * Jam masuk/keluar memakai DATETIME (bukan TIME) karena lembur shift siang
--    bisa melewati tengah malam. Absensi tetap dicatat pada tanggal shift-nya.
--  * Penguncian periode tertutup ada di file triggers.sql.
-- =====================================================================

CREATE DATABASE IF NOT EXISTS penggajian CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE penggajian;

-- ---------------------------------------------------------------------
-- 1. Pekerja dan riwayat upah
-- ---------------------------------------------------------------------
CREATE TABLE pekerja (
    id             INT AUTO_INCREMENT PRIMARY KEY,
    kode           VARCHAR(20)  NOT NULL UNIQUE,
    nama           VARCHAR(100) NOT NULL,
    jenis          VARCHAR(10)  NOT NULL,            -- HARIAN / BULANAN
    tgl_mulai      DATE         NOT NULL,
    tgl_berhenti   DATE         NULL,
    aktif          TINYINT(1)   NOT NULL DEFAULT 1,
    CONSTRAINT ck_pekerja_jenis  CHECK (jenis IN ('HARIAN','BULANAN')),
    CONSTRAINT ck_pekerja_tgl    CHECK (tgl_berhenti IS NULL OR tgl_berhenti >= tgl_mulai)
);

CREATE TABLE riwayat_upah (
    id             INT AUTO_INCREMENT PRIMARY KEY,
    pekerja_id     INT           NOT NULL,
    berlaku_mulai  DATE          NOT NULL,
    upah_harian    DECIMAL(18,2) NOT NULL,           -- harian: dasar gaji; bulanan: tarif potongan alpa
    gaji_bulanan   DECIMAL(18,2) NULL,               -- wajib diisi untuk pekerja BULANAN (dicek di service)
    alasan         VARCHAR(100)  NULL,               -- UMK / promosi / lainnya
    CONSTRAINT fk_upah_pekerja FOREIGN KEY (pekerja_id) REFERENCES pekerja(id),
    CONSTRAINT uq_upah UNIQUE (pekerja_id, berlaku_mulai),
    CONSTRAINT ck_upah_harian  CHECK (upah_harian > 0),
    CONSTRAINT ck_upah_bulanan CHECK (gaji_bulanan IS NULL OR gaji_bulanan > 0)
);

-- ---------------------------------------------------------------------
-- 2. Pengguna (admin dan pemilik)
-- ---------------------------------------------------------------------
CREATE TABLE pengguna (
    id             INT AUTO_INCREMENT PRIMARY KEY,
    username       VARCHAR(50)  NOT NULL UNIQUE,
    password_hash  VARCHAR(255) NOT NULL,            -- bcrypt
    peran          VARCHAR(10)  NOT NULL,            -- ADMIN / PEMILIK
    aktif          TINYINT(1)   NOT NULL DEFAULT 1,
    CONSTRAINT ck_pengguna_peran   CHECK (peran IN ('ADMIN','PEMILIK'))
);

-- ---------------------------------------------------------------------
-- 3. Shift, jadwal, hari libur
-- ---------------------------------------------------------------------
CREATE TABLE shift (
    id             INT AUTO_INCREMENT PRIMARY KEY,
    nama           VARCHAR(30) NOT NULL UNIQUE,
    jam_mulai      TIME        NOT NULL,
    jam_selesai    TIME        NOT NULL
);

CREATE TABLE jadwal_shift (
    id             INT AUTO_INCREMENT PRIMARY KEY,
    pekerja_id     INT  NOT NULL,
    tanggal        DATE NOT NULL,
    shift_id       INT  NOT NULL,
    CONSTRAINT fk_jadwal_pekerja FOREIGN KEY (pekerja_id) REFERENCES pekerja(id),
    CONSTRAINT fk_jadwal_shift   FOREIGN KEY (shift_id)   REFERENCES shift(id),
    CONSTRAINT uq_jadwal UNIQUE (pekerja_id, tanggal)    -- satu shift per hari
);

CREATE TABLE hari_libur (
    id             INT AUTO_INCREMENT PRIMARY KEY,
    tanggal        DATE         NOT NULL UNIQUE,     -- tanggal merah (Minggu ditangani di aplikasi)
    keterangan     VARCHAR(100) NULL
);

-- ---------------------------------------------------------------------
-- 4. Periode
-- ---------------------------------------------------------------------
CREATE TABLE periode (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    jenis           VARCHAR(10) NOT NULL,            -- MINGGUAN (pekerja harian) / BULANAN
    tgl_mulai       DATE        NOT NULL,
    tgl_selesai     DATE        NOT NULL,            -- sekaligus tanggal pembayaran
    status          VARCHAR(12) NOT NULL DEFAULT 'OPEN',   -- OPEN / CALCULATED / CLOSED
    diajukan_oleh   INT         NULL,                -- admin yang mengajukan penutupan
    diajukan_pada   DATETIME    NULL,
    ditutup_oleh    INT         NULL,                -- pemilik yang menyetujui
    ditutup_pada    DATETIME    NULL,
    CONSTRAINT fk_periode_diajukan FOREIGN KEY (diajukan_oleh) REFERENCES pengguna(id),
    CONSTRAINT fk_periode_ditutup  FOREIGN KEY (ditutup_oleh)  REFERENCES pengguna(id),
    CONSTRAINT uq_periode UNIQUE (jenis, tgl_mulai),
    CONSTRAINT ck_periode_jenis  CHECK (jenis IN ('MINGGUAN','BULANAN')),
    CONSTRAINT ck_periode_status CHECK (status IN ('OPEN','CALCULATED','CLOSED')),
    CONSTRAINT ck_periode_tgl    CHECK (tgl_selesai >= tgl_mulai)
);

-- ---------------------------------------------------------------------
-- 5. Absensi
-- ---------------------------------------------------------------------
CREATE TABLE absensi (
    id               INT AUTO_INCREMENT PRIMARY KEY,
    pekerja_id       INT         NOT NULL,
    tanggal          DATE        NOT NULL,           -- tanggal shift
    shift_id         INT         NOT NULL,
    periode_id       INT         NOT NULL,
    status           VARCHAR(10) NOT NULL DEFAULT 'HADIR',   -- HADIR / ALPA / SAKIT / IZIN / CUTI
    jam_masuk        DATETIME    NULL,
    jam_keluar       DATETIME    NULL,               -- boleh lewat tengah malam (shift siang)
    menit_terlambat  INT         NOT NULL DEFAULT 0, -- menit setelah jam mulai shift
    menit_lembur     INT         NOT NULL DEFAULT 0, -- menit setelah jam akhir shift
    catatan          VARCHAR(255) NULL,
    CONSTRAINT fk_absensi_pekerja FOREIGN KEY (pekerja_id) REFERENCES pekerja(id),
    CONSTRAINT fk_absensi_shift   FOREIGN KEY (shift_id)   REFERENCES shift(id),
    CONSTRAINT fk_absensi_periode FOREIGN KEY (periode_id) REFERENCES periode(id),
    CONSTRAINT uq_absensi UNIQUE (pekerja_id, tanggal),
    CONSTRAINT ck_absensi_status CHECK (status IN ('HADIR','ALPA','SAKIT','IZIN','CUTI')),
    CONSTRAINT ck_absensi_jam    CHECK (jam_keluar IS NULL OR jam_masuk IS NULL OR jam_keluar > jam_masuk),
    CONSTRAINT ck_absensi_menit  CHECK (menit_terlambat >= 0 AND menit_lembur >= 0)
);
CREATE INDEX ix_absensi_periode ON absensi(periode_id);

-- ---------------------------------------------------------------------
-- 6. Koreksi (periode tertutup tidak diubah; selisih masuk periode berikutnya)
-- ---------------------------------------------------------------------
CREATE TABLE koreksi (
    id                 INT AUTO_INCREMENT PRIMARY KEY,
    jenis              VARCHAR(10)  NOT NULL,        -- ABSENSI (cara utama) / MANUAL (cadangan)
    pekerja_id         INT          NOT NULL,
    tanggal            DATE         NULL,            -- tanggal kerja yang dikoreksi (jenis ABSENSI)
    absensi_id         INT          NULL,            -- kosong jika baris absensi aslinya tidak ada
    periode_asal_id    INT          NOT NULL,        -- periode yang salah (sudah CLOSED)
    periode_terapan_id INT          NOT NULL,        -- periode terbuka tempat selisih dibayar
    status_lama        VARCHAR(10)  NULL,
    jam_masuk_lama     DATETIME     NULL,
    jam_keluar_lama    DATETIME     NULL,
    status_baru        VARCHAR(10)  NULL,
    jam_masuk_baru     DATETIME     NULL,
    jam_keluar_baru    DATETIME     NULL,
    nilai_lama         DECIMAL(24,8) NULL,           -- nilai hari itu menurut data lama
    nilai_baru         DECIMAL(24,8) NULL,           -- nilai hari itu menurut data benar
    selisih            DECIMAL(24,8) NOT NULL,       -- (+) kurang bayar, (-) lebih bayar; jenis MANUAL diisi langsung
    alasan             VARCHAR(255) NOT NULL,
    dibuat_oleh        INT          NOT NULL,
    dibuat_pada        DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_koreksi_pekerja  FOREIGN KEY (pekerja_id)         REFERENCES pekerja(id),
    CONSTRAINT fk_koreksi_absensi  FOREIGN KEY (absensi_id)         REFERENCES absensi(id),
    CONSTRAINT fk_koreksi_asal     FOREIGN KEY (periode_asal_id)    REFERENCES periode(id),
    CONSTRAINT fk_koreksi_terapan  FOREIGN KEY (periode_terapan_id) REFERENCES periode(id),
    CONSTRAINT fk_koreksi_pembuat  FOREIGN KEY (dibuat_oleh)        REFERENCES pengguna(id),
    CONSTRAINT ck_koreksi_jenis    CHECK (jenis IN ('ABSENSI','MANUAL'))
);

-- ---------------------------------------------------------------------
-- 7. Hasil hitung gaji (snapshot untuk slip dan rekap)
--    pot_* disimpan positif.
--    total = gaji_pokok + lembur - pot_terlambat - pot_alpa
--            - pot_kasbon + koreksi
-- ---------------------------------------------------------------------
CREATE TABLE hasil_gaji (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    periode_id      INT NOT NULL,
    pekerja_id      INT NOT NULL,
    hari_hadir      INT NOT NULL DEFAULT 0,
    jam_lembur      INT NOT NULL DEFAULT 0,          -- jam lembur yang dibayar (setelah aturan 50 menit)
    gaji_pokok      DECIMAL(24,8) NOT NULL DEFAULT 0,
    lembur          DECIMAL(24,8) NOT NULL DEFAULT 0,
    pot_terlambat   DECIMAL(24,8) NOT NULL DEFAULT 0,
    pot_alpa        DECIMAL(24,8) NOT NULL DEFAULT 0,   -- khusus pekerja bulanan
    pot_kasbon      DECIMAL(24,8) NOT NULL DEFAULT 0,
    koreksi         DECIMAL(24,8) NOT NULL DEFAULT 0,
    total           DECIMAL(24,8) NOT NULL DEFAULT 0,
    dihitung_pada   DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_hasil_periode FOREIGN KEY (periode_id) REFERENCES periode(id),
    CONSTRAINT fk_hasil_pekerja FOREIGN KEY (pekerja_id) REFERENCES pekerja(id),
    CONSTRAINT uq_hasil UNIQUE (periode_id, pekerja_id)
);

-- Rincian: jumlah bertanda (potongan negatif), sehingga SUM(jumlah) = total.
CREATE TABLE rincian_gaji (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    hasil_gaji_id   INT NOT NULL,
    komponen        VARCHAR(20) NOT NULL,            -- GAJI_POKOK, LEMBUR, POT_TERLAMBAT, POT_ALPA, POT_KASBON, KOREKSI
    tanggal         DATE NULL,
    keterangan      VARCHAR(255) NULL,
    qty             DECIMAL(12,4) NULL,              -- hari / jam / faktor
    tarif           DECIMAL(24,8) NULL,
    jumlah          DECIMAL(24,8) NOT NULL,
    absensi_id      INT NULL,                        -- penelusuran ke sumber
    koreksi_id      INT NULL,
    CONSTRAINT fk_rincian_hasil   FOREIGN KEY (hasil_gaji_id) REFERENCES hasil_gaji(id),
    CONSTRAINT fk_rincian_absensi FOREIGN KEY (absensi_id)    REFERENCES absensi(id),
    CONSTRAINT fk_rincian_koreksi FOREIGN KEY (koreksi_id)    REFERENCES koreksi(id)
);
CREATE INDEX ix_rincian_hasil ON rincian_gaji(hasil_gaji_id);

-- ---------------------------------------------------------------------
-- 8. Kasbon
--    Saldo = jumlah kasbon - total potongan dari periode CLOSED.
-- ---------------------------------------------------------------------
CREATE TABLE kasbon (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    pekerja_id      INT NOT NULL,
    tanggal         DATE NOT NULL,
    jumlah          DECIMAL(18,2) NOT NULL,
    keterangan      VARCHAR(255) NULL,
    CONSTRAINT fk_kasbon_pekerja FOREIGN KEY (pekerja_id) REFERENCES pekerja(id),
    CONSTRAINT ck_kasbon_jumlah  CHECK (jumlah > 0)
);

CREATE TABLE potongan_kasbon (
    id              INT AUTO_INCREMENT PRIMARY KEY,
    kasbon_id       INT NOT NULL,
    hasil_gaji_id   INT NOT NULL,
    jumlah          DECIMAL(24,8) NOT NULL,
    CONSTRAINT fk_potkas_kasbon FOREIGN KEY (kasbon_id)     REFERENCES kasbon(id),
    CONSTRAINT fk_potkas_hasil  FOREIGN KEY (hasil_gaji_id) REFERENCES hasil_gaji(id),
    CONSTRAINT uq_potkas UNIQUE (kasbon_id, hasil_gaji_id),
    CONSTRAINT ck_potkas_jumlah CHECK (jumlah > 0)
);

-- ---------------------------------------------------------------------
-- 9. Pengaturan dan audit
-- ---------------------------------------------------------------------
CREATE TABLE pengaturan (
    kunci           VARCHAR(50)  PRIMARY KEY,
    nilai           VARCHAR(100) NOT NULL,
    keterangan      VARCHAR(255) NULL
);

CREATE TABLE audit_log (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    pengguna_id     INT          NULL,
    aksi            VARCHAR(50)  NOT NULL,           -- misal ABSEN_MANUAL, HITUNG, TUTUP_PERIODE, KOREKSI
    entitas         VARCHAR(50)  NOT NULL,
    entitas_id      BIGINT       NULL,
    detail          TEXT         NULL,
    waktu           DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_audit_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna(id)
);

-- ---------------------------------------------------------------------
-- Data awal
-- ---------------------------------------------------------------------
INSERT INTO shift (nama, jam_mulai, jam_selesai) VALUES
    ('Pagi',  '07:00:00', '15:00:00'),
    ('Siang', '15:00:00', '23:00:00');

INSERT INTO pengaturan (kunci, nilai, keterangan) VALUES
    ('toleransi_terlambat_mnt','15',          'Terlambat dihitung jika lebih dari ini'),
    ('potongan_terlambat_jam', '1',           'Potongan keterlambatan (jam upah)'),
    ('lembur_pembulatan_mnt',  '50',          'Sisa menit >= nilai ini dibulatkan ke atas, kurang dibuang'),
    ('lembur_faktor_jam_1',    '1.5',         'Pengali lembur jam pertama'),
    ('lembur_faktor_berikut',  '2',           'Pengali lembur jam berikutnya'),
    ('jam_per_hari',           '8',           'Pembagi upah per jam pekerja harian'),
    ('jam_per_bulan',          '173',         'Pembagi upah per jam pekerja bulanan'),
    ('kasbon_maks_persen',     '30',          'Batas potongan kasbon per periode (%)'),
    ('kasbon_basis_harian',    'UPAH_HARIAN', 'Basis batas kasbon pekerja harian: UPAH_HARIAN atau GAJI_PERIODE'),
    ('periode_bulanan_mulai',  '16',          'Tanggal mulai periode bulanan (1 = bulan kalender)');
