package main

import (
	"bufio"
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	_ "time/tzdata"

	_ "github.com/go-sql-driver/mysql"
	"project_absensi_slip_gaji/internal/config"
)

func main() {
	resetFlag := flag.Bool("reset", false, "Hapus dan pasang ulang database penggajian dari awal")
	cleanWorkersFlag := flag.Bool("bersihkan-pekerja", false, "Hapus data pekerja & transaksi, pertahankan akun admin & pemilik")
	flag.Parse()

	cfg := config.Load()
	fmt.Println("=== Setup Database Konveksi Mitra Jaya ===")
	fmt.Printf("Menggunakan DSN: %s\n", cfg.DBDSN)

	// Jika pengguna hanya ingin membersihkan data pekerja saja:
	if *cleanWorkersFlag {
		db, err := sql.Open("mysql", cfg.DBDSN)
		if err != nil {
			log.Fatalf("Gagal membuka koneksi ke database: %v", err)
		}
		defer db.Close()

		if err := db.Ping(); err != nil {
			log.Fatalf("Gagal terhubung ke MySQL: %v", err)
		}

		fmt.Println("\n[PEMBERSIHAN] Menghapus data pekerja dan riwayat operasional...")
		queries := []string{
			"DELETE FROM rincian_gaji",
			"DELETE FROM potongan_kasbon",
			"DELETE FROM hasil_gaji",
			"DELETE FROM koreksi",
			"DELETE FROM absensi",
			"DELETE FROM kasbon",
			"DELETE FROM jadwal_shift",
			"DELETE FROM riwayat_upah",
			"UPDATE periode SET diajukan_oleh = NULL, ditutup_oleh = NULL",
			"DELETE FROM periode",
			"DELETE FROM pekerja",
			"ALTER TABLE pekerja AUTO_INCREMENT = 1",
		}
		for _, q := range queries {
			if _, err := db.Exec(q); err != nil {
				log.Fatalf("Gagal eksekusi query pembersihan (%s): %v", q, err)
			}
		}

		// Pastikan akun admin & pemilik tetap ada
		_, err = db.Exec(`
			INSERT INTO pengguna (id, username, password_hash, peran) VALUES
			  (1, 'admin',   '$2a$10$KcinqGywNjpcbgvLOvp30OnQokfJo6KePG/bW93O2pdOv1ZWZvay.', 'ADMIN'),
			  (2, 'pemilik', '$2a$10$KU66lZf4TEcDt0NNHo2T.uqwdNJQlWNBzq3ZGlV9TuCBy8e3lIq.m', 'PEMILIK')
			ON DUPLICATE KEY UPDATE aktif = 1;
		`)
		if err != nil {
			log.Fatalf("Gagal memastikan akun pengguna: %v", err)
		}

		fmt.Println("[OK] Data seluruh pekerja dan riwayat transaksi berhasil dikosongkan.")
		fmt.Println("[OK] Akun 'admin' dan 'pemilik' tetap AMAN dan aktif:")
		fmt.Println("     - Admin   : admin / admin123")
		fmt.Println("     - Pemilik : pemilik / owner123")
		fmt.Println("\nSekarang Anda dapat menambahkan data pekerja sendiri dari awal secara manual!")
		fmt.Println("Jalankan: go run ./cmd/server")
		return
	}

	// 1. Koneksi ke server MySQL
	serverDSN := getServerDSN(cfg.DBDSN)
	dbServer, err := sql.Open("mysql", serverDSN)
	if err != nil {
		log.Fatalf("Gagal membuka koneksi ke server MySQL: %v", err)
	}

	if err := dbServer.Ping(); err != nil {
		dbServer.Close()
		log.Fatalf("Gagal terhubung ke MySQL. Pastikan modul MySQL di XAMPP sudah AKTIF.\nError: %v", err)
	}

	if *resetFlag {
		fmt.Println("[RESET] Menghapus database 'penggajian' lama...")
		_, _ = dbServer.Exec("DROP DATABASE IF EXISTS penggajian;")
	}

	_, err = dbServer.Exec("CREATE DATABASE IF NOT EXISTS penggajian CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;")
	dbServer.Close()
	if err != nil {
		log.Fatalf("Gagal membuat database penggajian: %v", err)
	}
	fmt.Println("[OK] Database 'penggajian' berhasil dipastikan ada.")

	// 2. Buka koneksi langsung ke database penggajian
	db, err := sql.Open("mysql", cfg.DBDSN)
	if err != nil {
		log.Fatalf("Gagal membuka koneksi ke database penggajian: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("Gagal terhubung ke database penggajian: %v", err)
	}

	// Cek apakah tabel sudah ada jika tidak menggunakan -reset
	if !*resetFlag {
		var tableCount int
		_ = db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'penggajian'").Scan(&tableCount)
		if tableCount > 0 {
			fmt.Printf("\n[INFO] Database 'penggajian' sudah terpasang dan memiliki %d tabel.\n", tableCount)
			fmt.Println("Skema tabel dan trigger sudah siap digunakan.")
			fmt.Println("Jika Anda ingin MENGHAPUS dan MEMASANG ULANG dari nol, jalankan:")
			fmt.Println("  go run ./cmd/setup -reset")
			fmt.Println("\nAnda bisa langsung menyalakan server dengan:")
			fmt.Println("  go run ./cmd/server")
			return
		}
	}

	// Gunakan satu koneksi tunggal (single connection) untuk mengeksekusi skrip berurutan
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		log.Fatalf("Gagal mendapatkan koneksi tunggal: %v", err)
	}
	defer conn.Close()

	// 3. Eksekusi schema.sql
	fmt.Println("\nMenjalankan schema.sql...")
	if err := executeSQLFile(ctx, conn, "schema.sql"); err != nil {
		log.Fatalf("Gagal mengeksekusi schema.sql: %v", err)
	}
	fmt.Println("[OK] schema.sql berhasil dieksekusi.")

	// 4. Eksekusi triggers.sql
	fmt.Println("\nMenjalankan triggers.sql...")
	if err := executeSQLFile(ctx, conn, "triggers.sql"); err != nil {
		log.Fatalf("Gagal mengeksekusi triggers.sql: %v", err)
	}
	fmt.Println("[OK] triggers.sql berhasil dieksekusi.")

	// 5. Pastikan akun admin & pemilik selalu dibuat
	_, err = conn.ExecContext(ctx, `
		INSERT INTO pengguna (id, username, password_hash, peran) VALUES
		  (1, 'admin',   '$2a$10$KcinqGywNjpcbgvLOvp30OnQokfJo6KePG/bW93O2pdOv1ZWZvay.', 'ADMIN'),
		  (2, 'pemilik', '$2a$10$KU66lZf4TEcDt0NNHo2T.uqwdNJQlWNBzq3ZGlV9TuCBy8e3lIq.m', 'PEMILIK')
		ON DUPLICATE KEY UPDATE aktif = 1;
	`)
	if err != nil {
		log.Fatalf("Gagal memasukkan akun default admin & pemilik: %v", err)
	}
	fmt.Println("[OK] Akun bawaan admin dan pemilik berhasil dipastikan ada.")

	fmt.Println("\n=== Setup Database Berhasil Selesai! ===")
	fmt.Println("Pilihan langkah selanjutnya:")
	fmt.Println("1. Jika ingin mengisi data pekerja contoh konveksi: `go run ./cmd/seed`")
	fmt.Println("2. Jika ingin langsung input pekerja sendiri secara manual: `go run ./cmd/server`")
	fmt.Println("   Login dengan username 'admin' dan kata sandi 'admin123'.")
}

func getServerDSN(dsn string) string {
	slashIdx := strings.Index(dsn, "/")
	if slashIdx == -1 {
		return dsn
	}
	qIdx := strings.Index(dsn[slashIdx:], "?")
	if qIdx == -1 {
		return dsn[:slashIdx+1]
	}
	return dsn[:slashIdx+1] + dsn[slashIdx+qIdx:]
}

func executeSQLFile(ctx context.Context, conn *sql.Conn, filePath string) error {
	resolvedPath := filePath
	candidates := []string{filePath, "../" + filePath, "../../" + filePath}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			resolvedPath = c
			break
		}
	}

	file, err := os.Open(resolvedPath)
	if err != nil {
		return fmt.Errorf("gagal membuka file %s: %w", filePath, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	delimiter := ";"
	var statement strings.Builder

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Abaikan baris USE penggajian karena sudah terkoneksi langsung ke database penggajian
		if strings.HasPrefix(strings.ToUpper(trimmed), "USE ") {
			continue
		}

		// Deteksi perubahan DELIMITER
		if strings.HasPrefix(strings.ToUpper(trimmed), "DELIMITER") {
			parts := strings.Fields(trimmed)
			if len(parts) >= 2 {
				delimiter = parts[1]
			}
			continue
		}

		// Lewati baris komentar jika belum ada query yang sedang dibangun
		if statement.Len() == 0 && (strings.HasPrefix(trimmed, "--") || trimmed == "") {
			continue
		}

		statement.WriteString(line)
		statement.WriteString("\n")

		accumulated := strings.TrimSpace(statement.String())
		if strings.HasSuffix(accumulated, delimiter) {
			query := strings.TrimSuffix(accumulated, delimiter)
			query = strings.TrimSpace(query)

			if query != "" {
				_, err := conn.ExecContext(ctx, query)
				if err != nil {
					return fmt.Errorf("gagal mengeksekusi perintah di %s:\nQuery:\n%s\nError: %w", filePath, query, err)
				}
			}
			statement.Reset()
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("gagal membaca file %s: %w", filePath, err)
	}

	remainder := strings.TrimSpace(statement.String())
	if remainder != "" {
		remainder = strings.TrimSuffix(remainder, delimiter)
		remainder = strings.TrimSpace(remainder)
		if remainder != "" {
			_, err := conn.ExecContext(ctx, remainder)
			if err != nil {
				return fmt.Errorf("gagal mengeksekusi query sisa di %s: %w", filePath, err)
			}
		}
	}

	return nil
}
