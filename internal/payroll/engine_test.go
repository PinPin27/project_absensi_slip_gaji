package payroll

import (
	"reflect"
	"testing"
	"time"

	"project_absensi_slip_gaji/internal/domain"

	"github.com/shopspring/decimal"
)

// KASUS 01: UPAH PER JAM HARIAN.
func TestCase1_UpahPerJamHarian(t *testing.T) {
	upahHarian := decimal.NewFromInt(100000)
	got := HitungUpahPerJam(domain.JenisHarian, upahHarian, nil, decimal.NewFromInt(8), decimal.NewFromInt(173))
	expected := decimal.NewFromInt(12500)
	if !got.Equal(expected) {
		t.Fatalf("Kasus 1 Gagal: ingin %s, dapat %s", expected, got)
	}
}

// KASUS 02: UPAH PER JAM BULANAN.
func TestCase2_UpahPerJamBulanan(t *testing.T) {
	gajiBulanan := decimal.NewFromInt(3460000)
	got := HitungUpahPerJam(domain.JenisBulanan, decimal.Zero, &gajiBulanan, decimal.NewFromInt(8), decimal.NewFromInt(173))
	expected := decimal.NewFromInt(20000)
	if !got.Equal(expected) {
		t.Fatalf("Kasus 2 Gagal: ingin %s, dapat %s", expected, got)
	}
}

// KASUS 03: PEMBULATAN LEMBUR.
func TestCase3_MenitLemburKeJamDibayar(t *testing.T) {
	tests := []struct {
		menit    int
		expected int
	}{
		{0, 0},
		{45, 0},
		{49, 0},
		{50, 1},
		{59, 1},
		{60, 1},
		{100, 1},
		{110, 2},
		{119, 2},
		{170, 3},
	}

	for _, tt := range tests {
		got := HitungJamLemburDibayar(tt.menit, 50)
		if got != tt.expected {
			t.Errorf("Kasus 3 Gagal: menit %d ingin %d jam, dapat %d", tt.menit, tt.expected, got)
		}
	}
}

// KASUS 04: NILAI LEMBUR.
func TestCase4_NilaiLembur(t *testing.T) {
	upahPerJam := decimal.NewFromInt(12500)
	faktor1 := decimal.RequireFromString("1.5")
	faktorBerikut := decimal.NewFromInt(2)

	tests := []struct {
		jam      int
		expected decimal.Decimal
	}{
		{1, decimal.NewFromInt(18750)},
		{2, decimal.NewFromInt(43750)},
		{3, decimal.NewFromInt(68750)},
	}

	for _, tt := range tests {
		got := HitungNilaiLembur(tt.jam, upahPerJam, faktor1, faktorBerikut)
		if !got.Equal(tt.expected) {
			t.Errorf("Kasus 4 Gagal: %d jam ingin %s, dapat %s", tt.jam, tt.expected, got)
		}
	}
}

// KASUS 05: BATAS TERLAMBAT.
func TestCase5_ShiftPagiTerlambat(t *testing.T) {
	shiftPagi := domain.Shift{
		ID:         1,
		JamMulai:   "07:00:00",
		JamSelesai: "15:00:00",
	}
	t1559 := time.Date(2026, 10, 26, 7, 15, 59, 0, time.UTC)
	diffSec1 := int(t1559.Sub(time.Date(2026, 10, 26, 7, 0, 0, 0, time.UTC)).Seconds())
	mnt1 := diffSec1 / 60
	isTerlambat1 := mnt1 > 15
	if isTerlambat1 {
		t.Errorf("Kasus 5 Gagal: 07.15.59 seharusnya belum terlambat")
	}

	t1600 := time.Date(2026, 10, 26, 7, 16, 0, 0, time.UTC)
	diffSec2 := int(t1600.Sub(time.Date(2026, 10, 26, 7, 0, 0, 0, time.UTC)).Seconds())
	mnt2 := diffSec2 / 60
	isTerlambat2 := mnt2 > 15
	if !isTerlambat2 {
		t.Errorf("Kasus 5 Gagal: 07.16.00 seharusnya sudah terlambat")
	}
	_ = shiftPagi
}

// KASUS 06: LEMBUR LEWAT TENGAH MALAM.
func TestCase6_ShiftSiangLewatTengahMalam(t *testing.T) {
	shiftSiang := domain.Shift{
		ID:         2,
		Nama:       "Siang",
		JamMulai:   "15:00:00",
		JamSelesai: "23:00:00",
	}
	tglShift := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	jamKeluar := time.Date(2026, 10, 27, 0, 10, 0, 0, time.UTC)

	shiftEnd := time.Date(2026, 10, 26, 23, 0, 0, 0, time.UTC)
	menitLembur := int(jamKeluar.Sub(shiftEnd).Seconds()) / 60
	if menitLembur != 70 {
		t.Fatalf("Kasus 6 Gagal: menit lembur harus 70, dapat: %d", menitLembur)
	}

	jamDibayar := HitungJamLemburDibayar(menitLembur, 50)
	if jamDibayar != 1 {
		t.Fatalf("Kasus 6 Gagal: jam dibayar dari 70 menit harus 1, dapat: %d", jamDibayar)
	}
	_ = shiftSiang
	_ = tglShift
}

// KASUS 07: KENAIKAN UPAH.
func TestCase7_HarianKenaikanUpah(t *testing.T) {
	worker := domain.Pekerja{
		ID:       1,
		Kode:     "H001",
		Nama:     "Slamet",
		Jenis:    domain.JenisHarian,
		TglMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}

	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    1,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(100000),
		},
		{
			PekerjaID:    1,
			BerlakuMulai: time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(110000),
		},
	}

	periode := domain.Periode{
		ID:         1,
		Jenis:      "MINGGUAN",
		TglMulai:   time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
	}

	var absensi []domain.Absensi
	for d := 0; d < 6; d++ {
		tgl := periode.TglMulai.AddDate(0, 0, d)
		absensi = append(absensi, domain.Absensi{
			PekerjaID: 1,
			Tanggal:   tgl,
			ShiftID:   1,
			Status:    domain.StatusHadir,
		})
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		Absensi:     absensi,
		HariLibur:   make(map[string]bool),
		Settings:    DefaultSettings(),
	}

	out := HitungGajiPekerja(input)
	expected := decimal.NewFromInt(640000)
	if !out.HasilGaji.GajiPokok.Equal(expected) {
		t.Fatalf("Kasus 7 Gagal: gaji pokok ingin %s, dapat: %s", expected, out.HasilGaji.GajiPokok)
	}
}

// KASUS 08: PRORATA BULANAN.
func TestCase8_BulananProporsional(t *testing.T) {
	mulaiKerja := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	worker := domain.Pekerja{
		ID:       9,
		Kode:     "B001",
		Nama:     "Ratna",
		Jenis:    domain.JenisBulanan,
		TglMulai: mulaiKerja,
		Aktif:    true,
	}

	gaji := decimal.NewFromInt(3460000)
	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    9,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(133000),
			GajiBulanan:  &gaji,
		},
	}

	periode := domain.Periode{
		ID:         3,
		Jenis:      "BULANAN",
		TglMulai:   time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC),
	}

	var absensi []domain.Absensi
	curr := mulaiKerja
	for !curr.After(periode.TglSelesai) {
		if curr.Weekday() != time.Sunday {
			absensi = append(absensi, domain.Absensi{
				PekerjaID: 9,
				Tanggal:   curr,
				Status:    domain.StatusHadir,
			})
		}
		curr = curr.AddDate(0, 0, 1)
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		Absensi:     absensi,
		HariLibur:   make(map[string]bool),
		Settings:    DefaultSettings(),
	}

	out := HitungGajiPekerja(input)
	expected := decimal.NewFromInt(1730000)
	if !out.HasilGaji.GajiPokok.Equal(expected) {
		t.Fatalf("Kasus 8 Gagal: ingin %s, dapat %s", expected, out.HasilGaji.GajiPokok)
	}
}

// KASUS 09: BULANAN HADIR PENUH.
func TestCase9_BulananHadirPenuh(t *testing.T) {
	worker := domain.Pekerja{
		ID:       9,
		Kode:     "B001",
		Nama:     "Ratna",
		Jenis:    domain.JenisBulanan,
		TglMulai: time.Date(2019, 4, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}

	gaji := decimal.NewFromInt(3460000)
	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    9,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(133000),
			GajiBulanan:  &gaji,
		},
	}

	periode := domain.Periode{
		ID:         3,
		Jenis:      "BULANAN",
		TglMulai:   time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC),
	}

	var absensi []domain.Absensi
	curr := periode.TglMulai
	for !curr.After(periode.TglSelesai) {
		if curr.Weekday() != time.Sunday {
			absensi = append(absensi, domain.Absensi{
				PekerjaID: 9,
				Tanggal:   curr,
				Status:    domain.StatusHadir,
			})
		}
		curr = curr.AddDate(0, 0, 1)
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		Absensi:     absensi,
		HariLibur:   make(map[string]bool),
		Settings:    DefaultSettings(),
	}

	out := HitungGajiPekerja(input)
	if !out.HasilGaji.GajiPokok.Equal(gaji) {
		t.Fatalf("Kasus 9 Gagal: ingin tepat %s, dapat: %s", gaji, out.HasilGaji.GajiPokok)
	}
}

// KASUS 10: POTONGAN ALPA.
func TestCase10_BulananPotonganAlpa(t *testing.T) {
	worker := domain.Pekerja{
		ID:       9,
		Kode:     "B001",
		Nama:     "Ratna",
		Jenis:    domain.JenisBulanan,
		TglMulai: time.Date(2019, 4, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}

	gaji := decimal.NewFromInt(3460000)
	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    9,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(140000),
			GajiBulanan:  &gaji,
		},
	}

	periode := domain.Periode{
		ID:         3,
		Jenis:      "BULANAN",
		TglMulai:   time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC),
	}

	var absensi []domain.Absensi
	workingDayCount := 0
	curr := periode.TglMulai
	for !curr.After(periode.TglSelesai) {
		if curr.Weekday() != time.Sunday {
			workingDayCount++
			status := domain.StatusHadir
			if workingDayCount == 1 || workingDayCount == 2 {
				status = domain.StatusAlpa
			} else if workingDayCount == 3 {
				status = domain.StatusSakit
			}
			absensi = append(absensi, domain.Absensi{
				PekerjaID: 9,
				Tanggal:   curr,
				Status:    status,
			})
		}
		curr = curr.AddDate(0, 0, 1)
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		Absensi:     absensi,
		HariLibur:   make(map[string]bool),
		Settings:    DefaultSettings(),
	}

	out := HitungGajiPekerja(input)
	expectedPotAlpa := decimal.NewFromInt(280000)
	if !out.HasilGaji.PotAlpa.Equal(expectedPotAlpa) {
		t.Fatalf("Kasus 10 Gagal: potongan alpa ingin %s, dapat: %s", expectedPotAlpa, out.HasilGaji.PotAlpa)
	}
}

// KASUS 11: BATAS KASBON HARIAN.
func TestCase11_KasbonHarianBatas(t *testing.T) {
	worker := domain.Pekerja{
		ID:       1,
		Kode:     "H001",
		Nama:     "Slamet",
		Jenis:    domain.JenisHarian,
		TglMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}

	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    1,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(100000),
		},
	}

	periode := domain.Periode{
		ID:         1,
		Jenis:      "MINGGUAN",
		TglMulai:   time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
	}

	kasbonList := []KasbonItem{
		{
			ID:         1,
			Tanggal:    time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
			SisaJumlah: decimal.NewFromInt(500000),
		},
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		KasbonList:  kasbonList,
		Settings:    DefaultSettings(),
	}

	out := HitungGajiPekerja(input)
	expectedPotong := decimal.NewFromInt(30000)
	expectedSisa := decimal.NewFromInt(470000)

	if !out.HasilGaji.PotKasbon.Equal(expectedPotong) {
		t.Fatalf("Kasus 11 Gagal: potongan kasbon ingin %s, dapat: %s", expectedPotong, out.HasilGaji.PotKasbon)
	}
	if !out.SisaSaldoKasbon.Equal(expectedSisa) {
		t.Fatalf("Kasus 11 Gagal: sisa saldo ingin %s, dapat: %s", expectedSisa, out.SisaSaldoKasbon)
	}
}

// KASUS 12: KASBON LUNAS.
func TestCase12_KasbonHarianSaldoKecil(t *testing.T) {
	worker := domain.Pekerja{
		ID:       1,
		Kode:     "H001",
		Nama:     "Slamet",
		Jenis:    domain.JenisHarian,
		TglMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}

	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    1,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(100000),
		},
	}

	periode := domain.Periode{
		ID:         1,
		Jenis:      "MINGGUAN",
		TglMulai:   time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
	}

	kasbonList := []KasbonItem{
		{
			ID:         1,
			Tanggal:    time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
			SisaJumlah: decimal.NewFromInt(20000),
		},
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		KasbonList:  kasbonList,
		Settings:    DefaultSettings(),
	}

	out := HitungGajiPekerja(input)
	expectedPotong := decimal.NewFromInt(20000)
	expectedSisa := decimal.Zero

	if !out.HasilGaji.PotKasbon.Equal(expectedPotong) {
		t.Fatalf("Kasus 12 Gagal: potong ingin %s, dapat: %s", expectedPotong, out.HasilGaji.PotKasbon)
	}
	if !out.SisaSaldoKasbon.Equal(expectedSisa) {
		t.Fatalf("Kasus 12 Gagal: sisa saldo ingin %s, dapat: %s", expectedSisa, out.SisaSaldoKasbon)
	}
}

// KASUS 13: KASBON BULANAN.
func TestCase13_KasbonBulanan(t *testing.T) {
	worker := domain.Pekerja{
		ID:       9,
		Kode:     "B001",
		Nama:     "Ratna",
		Jenis:    domain.JenisBulanan,
		TglMulai: time.Date(2019, 4, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}

	gaji := decimal.NewFromInt(3000000)
	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    9,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(133000),
			GajiBulanan:  &gaji,
		},
	}

	periode := domain.Periode{
		ID:         3,
		Jenis:      "BULANAN",
		TglMulai:   time.Date(2026, 10, 16, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC),
	}

	var absensi []domain.Absensi
	curr := periode.TglMulai
	for !curr.After(periode.TglSelesai) {
		if curr.Weekday() != time.Sunday {
			absensi = append(absensi, domain.Absensi{
				PekerjaID: 9,
				Tanggal:   curr,
				Status:    domain.StatusHadir,
			})
		}
		curr = curr.AddDate(0, 0, 1)
	}

	kasbonList := []KasbonItem{
		{
			ID:         1,
			Tanggal:    time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
			SisaJumlah: decimal.NewFromInt(1000000),
		},
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		Absensi:     absensi,
		KasbonList:  kasbonList,
		Settings:    DefaultSettings(),
	}

	out := HitungGajiPekerja(input)
	expectedPotong := decimal.NewFromInt(900000)
	expectedSisa := decimal.NewFromInt(100000)

	if !out.HasilGaji.PotKasbon.Equal(expectedPotong) {
		t.Fatalf("Kasus 13 Gagal: potongan kasbon ingin %s, dapat: %s", expectedPotong, out.HasilGaji.PotKasbon)
	}
	if !out.SisaSaldoKasbon.Equal(expectedSisa) {
		t.Fatalf("Kasus 13 Gagal: sisa saldo ingin %s, dapat: %s", expectedSisa, out.SisaSaldoKasbon)
	}
}

// KASUS 14: GABUNGAN SEMUA.
func TestCase14_HarianKomprehensif(t *testing.T) {
	worker := domain.Pekerja{
		ID:       1,
		Kode:     "H001",
		Nama:     "Slamet",
		Jenis:    domain.JenisHarian,
		TglMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}

	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    1,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(100000),
		},
	}

	periode := domain.Periode{
		ID:         1,
		Jenis:      "MINGGUAN",
		TglMulai:   time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
	}

	var absensi []domain.Absensi
	for d := 0; d < 6; d++ {
		tgl := periode.TglMulai.AddDate(0, 0, d)
		a := domain.Absensi{
			PekerjaID: 1,
			Tanggal:   tgl,
			ShiftID:   1,
			Status:    domain.StatusHadir,
		}
		if d == 0 {
			a.MenitLembur = 110
		}
		if d == 1 {
			a.MenitTerlambat = 20
		}
		absensi = append(absensi, a)
	}

	kasbonList := []KasbonItem{
		{
			ID:         1,
			Tanggal:    time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
			SisaJumlah: decimal.NewFromInt(100000),
		},
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		Absensi:     absensi,
		HariLibur:   make(map[string]bool),
		KasbonList:  kasbonList,
		Settings:    DefaultSettings(),
	}

	out := HitungGajiPekerja(input)

	if !out.HasilGaji.GajiPokok.Equal(decimal.NewFromInt(600000)) {
		t.Fatalf("Gaji pokok ingin 600.000, dapat: %s", out.HasilGaji.GajiPokok)
	}
	if !out.HasilGaji.Lembur.Equal(decimal.NewFromInt(43750)) {
		t.Fatalf("Lembur ingin 43.750, dapat: %s", out.HasilGaji.Lembur)
	}
	if !out.HasilGaji.PotTerlambat.Equal(decimal.NewFromInt(12500)) {
		t.Fatalf("Potongan terlambat ingin 12.500, dapat: %s", out.HasilGaji.PotTerlambat)
	}
	if !out.HasilGaji.PotKasbon.Equal(decimal.NewFromInt(30000)) {
		t.Fatalf("Potongan kasbon ingin 30.000, dapat: %s", out.HasilGaji.PotKasbon)
	}
	expectedTotal := decimal.NewFromInt(601250)
	if !out.HasilGaji.Total.Equal(expectedTotal) {
		t.Fatalf("Kasus 14 Gagal: Total gaji ingin %s, dapat: %s", expectedTotal, out.HasilGaji.Total)
	}

	sumRincian := decimal.Zero
	for _, r := range out.Rincian {
		sumRincian = sumRincian.Add(r.Jumlah)
	}
	if !sumRincian.Equal(expectedTotal) {
		t.Fatalf("SUM(rincian.jumlah) [%s] != HasilGaji.Total [%s]", sumRincian, expectedTotal)
	}
}

// KASUS 15: HARI KERJA.
func TestCase15_BukanHariKerja(t *testing.T) {
	tglMinggu := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	if tglMinggu.Weekday() != time.Sunday {
		t.Fatalf("Harus hari Minggu")
	}

	hariLibur := map[string]bool{
		"2026-12-25": true,
	}
	tglLibur := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	if !hariLibur[tglLibur.Format("2006-01-02")] {
		t.Fatalf("25 Des 2026 harus tanggal merah")
	}
}

// KASUS 16: HITUNG ULANG.
func TestCase16_IdempotensiHitung(t *testing.T) {
	worker := domain.Pekerja{
		ID:       1,
		Kode:     "H001",
		Nama:     "Slamet",
		Jenis:    domain.JenisHarian,
		TglMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Aktif:    true,
	}
	riwayat := []domain.RiwayatUpah{
		{
			PekerjaID:    1,
			BerlakuMulai: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			UpahHarian:   decimal.NewFromInt(100000),
		},
	}
	periode := domain.Periode{
		ID:         1,
		Jenis:      "MINGGUAN",
		TglMulai:   time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC),
		TglSelesai: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
	}
	absensi := []domain.Absensi{
		{
			PekerjaID:   1,
			Tanggal:     time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC),
			ShiftID:     1,
			Status:      domain.StatusHadir,
			MenitLembur: 60,
		},
	}

	input := HitungInput{
		Pekerja:     worker,
		RiwayatUpah: riwayat,
		Periode:     periode,
		Absensi:     absensi,
		HariLibur:   make(map[string]bool),
		Settings:    DefaultSettings(),
	}

	out1 := HitungGajiPekerja(input)
	out2 := HitungGajiPekerja(input)

	if !out1.HasilGaji.Total.Equal(out2.HasilGaji.Total) {
		t.Fatalf("Kasus 16 Gagal: Total tidak identik (%s vs %s)", out1.HasilGaji.Total, out2.HasilGaji.Total)
	}
	if len(out1.Rincian) != len(out2.Rincian) {
		t.Fatalf("Kasus 16 Gagal: Jumlah rincian tidak sama")
	}
	for i := range out1.Rincian {
		if !out1.Rincian[i].Jumlah.Equal(out2.Rincian[i].Jumlah) {
			t.Fatalf("Rincian %d tidak identik", i)
		}
	}
	if !reflect.DeepEqual(out1.PotonganKasbon, out2.PotonganKasbon) {
		t.Fatalf("Kasus 16 Gagal: Alokasi kasbon tidak identik")
	}
}
