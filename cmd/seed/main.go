package main

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	_ "time/tzdata"

	_ "github.com/go-sql-driver/mysql"
	"project_absensi_slip_gaji/internal/config"
)

func main() {
	cfg := config.Load()
	fmt.Println("=== Seeding Data Demo Konveksi Mitra Jaya ===")
	fmt.Printf("Menggunakan DSN: %s\n", cfg.DBDSN)

	db, err := sql.Open("mysql", cfg.DBDSN)
	if err != nil {
		log.Fatalf("Gagal membuka koneksi ke database: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("Gagal terhubung ke MySQL. Pastikan database penggajian sudah dibuat (jalankan cmd/setup dulu).\nError: %v", err)
	}

	// Cek apakah data sudah ada
	var pekerjaCount int
	_ = db.QueryRow("SELECT COUNT(*) FROM pekerja").Scan(&pekerjaCount)
	if pekerjaCount > 0 {
		fmt.Printf("\n[INFO] Data contoh sudah pernah dimasukkan (terdapat %d pekerja di database).\n", pekerjaCount)
		fmt.Println("=== Akun Demo Siap Digunakan ===")
		fmt.Println("1. Peran ADMIN   : Username = admin   | Kata Sandi = admin123")
		fmt.Println("2. Peran PEMILIK : Username = pemilik | Kata Sandi = owner123")
		fmt.Println("\nJika ingin memasukkan ulang dari kondisi bersih, jalankan:")
		fmt.Println("  go run ./cmd/setup -reset")
		fmt.Println("  go run ./cmd/seed")
		return
	}

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		log.Fatalf("Gagal mendapatkan koneksi tunggal: %v", err)
	}
	defer conn.Close()

	fmt.Println("Menjalankan seed_data.sql...")
	if err := executeSQLFile(ctx, conn, "seed_data.sql"); err != nil {
		log.Fatalf("Gagal mengeksekusi seed_data.sql: %v", err)
	}

	fmt.Println("[OK] seed_data.sql berhasil dimasukkan.")
	fmt.Println("\n=== Akun Demo Siap Digunakan ===")
	fmt.Println("1. Peran ADMIN   : Username = admin   | Kata Sandi = admin123")
	fmt.Println("2. Peran PEMILIK : Username = pemilik | Kata Sandi = owner123")
	fmt.Println("\nPERINGATAN: Segera ganti kata sandi default sebelum sistem digunakan di lingkungan produksi!")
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

		if strings.HasPrefix(strings.ToUpper(trimmed), "USE ") {
			continue
		}

		if strings.HasPrefix(strings.ToUpper(trimmed), "DELIMITER") {
			parts := strings.Fields(trimmed)
			if len(parts) >= 2 {
				delimiter = parts[1]
			}
			continue
		}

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
					return fmt.Errorf("gagal mengeksekusi query di %s:\nQuery:\n%s\nError: %w", filePath, query, err)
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
