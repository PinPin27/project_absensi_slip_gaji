-- =====================================================================
-- Penguncian periode tertutup di level database.
-- Jalankan setelah schema.sql. Contoh: mysql -u root -p penggajian < triggers.sql
-- (memakai DELIMITER, jadi jalankan lewat klien mysql, bukan database/sql)
-- =====================================================================
USE penggajian;
DELIMITER $$

CREATE TRIGGER trg_absensi_insert BEFORE INSERT ON absensi
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = NEW.periode_id) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data absensi tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_absensi_update BEFORE UPDATE ON absensi
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = OLD.periode_id) = 'CLOSED' OR (SELECT status FROM periode WHERE id = NEW.periode_id) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data absensi tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_absensi_delete BEFORE DELETE ON absensi
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = OLD.periode_id) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data absensi tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_jadwal_shift_insert BEFORE INSERT ON jadwal_shift
FOR EACH ROW
BEGIN
    IF EXISTS (SELECT 1 FROM periode p JOIN pekerja k ON k.id = NEW.pekerja_id WHERE p.status = 'CLOSED' AND NEW.tanggal BETWEEN p.tgl_mulai AND p.tgl_selesai AND p.jenis = CASE k.jenis WHEN 'HARIAN' THEN 'MINGGUAN' ELSE 'BULANAN' END) THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data jadwal_shift tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_jadwal_shift_update BEFORE UPDATE ON jadwal_shift
FOR EACH ROW
BEGIN
    IF EXISTS (SELECT 1 FROM periode p JOIN pekerja k ON k.id = OLD.pekerja_id WHERE p.status = 'CLOSED' AND OLD.tanggal BETWEEN p.tgl_mulai AND p.tgl_selesai AND p.jenis = CASE k.jenis WHEN 'HARIAN' THEN 'MINGGUAN' ELSE 'BULANAN' END) OR EXISTS (SELECT 1 FROM periode p JOIN pekerja k ON k.id = NEW.pekerja_id WHERE p.status = 'CLOSED' AND NEW.tanggal BETWEEN p.tgl_mulai AND p.tgl_selesai AND p.jenis = CASE k.jenis WHEN 'HARIAN' THEN 'MINGGUAN' ELSE 'BULANAN' END) THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data jadwal_shift tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_jadwal_shift_delete BEFORE DELETE ON jadwal_shift
FOR EACH ROW
BEGIN
    IF EXISTS (SELECT 1 FROM periode p JOIN pekerja k ON k.id = OLD.pekerja_id WHERE p.status = 'CLOSED' AND OLD.tanggal BETWEEN p.tgl_mulai AND p.tgl_selesai AND p.jenis = CASE k.jenis WHEN 'HARIAN' THEN 'MINGGUAN' ELSE 'BULANAN' END) THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data jadwal_shift tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_hasil_gaji_insert BEFORE INSERT ON hasil_gaji
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = NEW.periode_id) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data hasil_gaji tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_hasil_gaji_update BEFORE UPDATE ON hasil_gaji
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = OLD.periode_id) = 'CLOSED' OR (SELECT status FROM periode WHERE id = NEW.periode_id) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data hasil_gaji tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_hasil_gaji_delete BEFORE DELETE ON hasil_gaji
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = OLD.periode_id) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data hasil_gaji tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_rincian_gaji_insert BEFORE INSERT ON rincian_gaji
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = (SELECT periode_id FROM hasil_gaji WHERE id = NEW.hasil_gaji_id)) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data rincian_gaji tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_rincian_gaji_update BEFORE UPDATE ON rincian_gaji
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = (SELECT periode_id FROM hasil_gaji WHERE id = OLD.hasil_gaji_id)) = 'CLOSED' OR (SELECT status FROM periode WHERE id = (SELECT periode_id FROM hasil_gaji WHERE id = NEW.hasil_gaji_id)) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data rincian_gaji tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_rincian_gaji_delete BEFORE DELETE ON rincian_gaji
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = (SELECT periode_id FROM hasil_gaji WHERE id = OLD.hasil_gaji_id)) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data rincian_gaji tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_potongan_kasbon_insert BEFORE INSERT ON potongan_kasbon
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = (SELECT periode_id FROM hasil_gaji WHERE id = NEW.hasil_gaji_id)) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data potongan_kasbon tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_potongan_kasbon_update BEFORE UPDATE ON potongan_kasbon
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = (SELECT periode_id FROM hasil_gaji WHERE id = OLD.hasil_gaji_id)) = 'CLOSED' OR (SELECT status FROM periode WHERE id = (SELECT periode_id FROM hasil_gaji WHERE id = NEW.hasil_gaji_id)) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data potongan_kasbon tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_potongan_kasbon_delete BEFORE DELETE ON potongan_kasbon
FOR EACH ROW
BEGIN
    IF (SELECT status FROM periode WHERE id = (SELECT periode_id FROM hasil_gaji WHERE id = OLD.hasil_gaji_id)) = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup: data potongan_kasbon tidak boleh diubah';
    END IF;
END$$

CREATE TRIGGER trg_periode_update BEFORE UPDATE ON periode
FOR EACH ROW
BEGIN
    IF OLD.status = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode sudah ditutup dan tidak bisa dibuka atau diubah lagi';
    END IF;
END$$

CREATE TRIGGER trg_periode_delete BEFORE DELETE ON periode
FOR EACH ROW
BEGIN
    IF OLD.status = 'CLOSED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Periode yang sudah ditutup tidak boleh dihapus';
    END IF;
END$$

DELIMITER ;
