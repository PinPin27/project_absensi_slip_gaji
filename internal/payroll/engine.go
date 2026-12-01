package payroll

import (
	"fmt"
	"sort"
	"time"

	"project_absensi_slip_gaji/internal/domain"

	"github.com/shopspring/decimal"
)

func init() {
	decimal.DivisionPrecision = 32
}

// ENGINE SETTINGS: DAFTAR ATURAN KALKULATOR GAJI.
type EngineSettings struct {
	ToleransiTerlambatMnt int
	PotonganTerlambatJam  decimal.Decimal
	LemburPembulatanMnt   int
	LemburFaktorJam1      decimal.Decimal
	LemburFaktorBerikut   decimal.Decimal
	JamPerHari            decimal.Decimal
	JamPerBulan           decimal.Decimal
	KasbonMaksPersen      decimal.Decimal
	KasbonBasisHarian     string
}

// VALUE ATURAN DEFAULT KALKULATOR GAJI.
func DefaultSettings() EngineSettings {
	return EngineSettings{
		ToleransiTerlambatMnt: 15,
		PotonganTerlambatJam:  decimal.NewFromInt(1),
		LemburPembulatanMnt:   50,
		LemburFaktorJam1:      decimal.RequireFromString("1.5"),
		LemburFaktorBerikut:   decimal.NewFromInt(2),
		JamPerHari:            decimal.NewFromInt(8),
		JamPerBulan:           decimal.NewFromInt(173),
		KasbonMaksPersen:      decimal.NewFromInt(30),
		KasbonBasisHarian:     "UPAH_HARIAN",
	}
}

// BAHAN: 1 UTANG KASBON.
type KasbonItem struct {
	ID         int
	Tanggal    time.Time
	SisaJumlah decimal.Decimal
}

// BAHAN: 1 KOREKSI GAJI.
type KoreksiItem struct {
	ID        int
	AbsensiID *int
	Selisih   decimal.Decimal
	Alasan    string
}

// BAHAN: SEMUA DATA UNTUK HITUNG GAJI.
type HitungInput struct {
	Pekerja     domain.Pekerja
	RiwayatUpah []domain.RiwayatUpah
	Periode     domain.Periode
	Absensi     []domain.Absensi
	HariLibur   map[string]bool
	Shifts      map[int]domain.Shift
	KasbonList  []KasbonItem
	KoreksiList []KoreksiItem
	Settings    EngineSettings
}

// HASIL: 1 UTANG KASBON DIPOTONG DARI GAJI.
type PotonganKasbonOutput struct {
	KasbonID int
	Jumlah   decimal.Decimal
}

// HASIL: HITUNG GAJI PEKERJA.
type HitungOutput struct {
	HasilGaji       domain.HasilGaji
	Rincian         []domain.RincianGaji
	PotonganKasbon  []PotonganKasbonOutput
	SisaSaldoKasbon decimal.Decimal
}

// HITUNG UPAH PER JAM BERDASARKAN JENIS PEKERJA.
func HitungUpahPerJam(jenis domain.JenisPekerja, upahHarian decimal.Decimal, gajiBulanan *decimal.Decimal, jamPerHari, jamPerBulan decimal.Decimal) decimal.Decimal {

	// PEKERJA HARIAN.
	if jenis == domain.JenisHarian {
		if jamPerHari.IsZero() {
			jamPerHari = decimal.NewFromInt(8)
		}
		return upahHarian.Div(jamPerHari)
	}

	// PEKERJA BULANAN.
	if jamPerBulan.IsZero() {
		jamPerBulan = decimal.NewFromInt(173)
	}
	if gajiBulanan != nil && !gajiBulanan.IsZero() {
		return gajiBulanan.Div(jamPerBulan)
	}
	return decimal.Zero
}

// HITUNG JAM LEMBUR YANG DIBAYAR BERDASARKAN MENIT LEMBUR DAN PEMBULATAN.
func HitungJamLemburDibayar(menitLembur, pembulatanMnt int) int {

	// HITUNGAN.
	if menitLembur <= 0 {
		return 0
	}

	fullHours := menitLembur / 60
	remMinutes := menitLembur % 60

	// PEMBULATAN.
	if remMinutes >= pembulatanMnt {
		fullHours++
	}
	return fullHours
}

// HITUNG NILAI LEMBUR BERDASARKAN JAM DIBAYAR, UPAH PER JAM, DAN FAKTOR LEMBUR.
func HitungNilaiLembur(jamDibayar int, upahPerJam, faktor1, faktorBerikut decimal.Decimal) decimal.Decimal {

	// DIANGGEP NGGA LEMBUR.
	if jamDibayar <= 0 {
		return decimal.Zero
	}

	total := faktor1.Mul(upahPerJam)

	// JAM BERIKUTNYA.
	if jamDibayar > 1 {
		jamSisa := decimal.NewFromInt(int64(jamDibayar - 1))
		tambahan := jamSisa.Mul(faktorBerikut).Mul(upahPerJam)
		total = total.Add(tambahan)
	}

	return total
}

// AMBIL UPAH DARI RIWAYAT YANG BERLAKU DI TANGGAL ITU.
func AmbilUpahPadaTanggal(riwayat []domain.RiwayatUpah, tanggal time.Time) *domain.RiwayatUpah {
	var best *domain.RiwayatUpah
	targetDate := tanggal.Format("2006-01-02")

	// CARI UPAH TERBARU YANG SUDAH BERLAKU.
	for i := range riwayat {
		mulaiDate := riwayat[i].BerlakuMulai.Format("2006-01-02")
		if mulaiDate <= targetDate {
			if best == nil || mulaiDate > best.BerlakuMulai.Format("2006-01-02") {
				best = &riwayat[i]
			}
		}
	}
	return best
}

// HITUNG GAJI PEKERJA BERDASARKAN INPUT.
func HitungGajiPekerja(input HitungInput) HitungOutput {

	st := input.Settings // ATURAN.
	p := input.Pekerja   // TARGET SALAH SATU PEKERJA.

	// VARIABEL HITUNGAN: DEFAULT NOL
	var rincianList []domain.RincianGaji
	gajiPokok := decimal.Zero
	totalLembur := decimal.Zero
	totalJamLembur := 0
	totalHariHadir := 0
	totalPotTerlambat := decimal.Zero
	totalPotAlpa := decimal.Zero
	totalKoreksi := decimal.Zero

	// INDEX ABSENSI PER TANGGAL UNTUK CEPAT CARI.
	absensiPerTanggal := make(map[string]domain.Absensi)
	for _, a := range input.Absensi {
		absensiPerTanggal[a.Tanggal.Format("2006-01-02")] = a
	}

	// 1A. GAJI POKOK: PEKERJA HARIAN .
	if p.Jenis == domain.JenisHarian {
		// CEK ABSENSI SATU PER SATU.
		for _, a := range input.Absensi {
			if a.Status == domain.StatusHadir {
				// HADIR: TAMBAH 1 HARI, AMBIL UPAH DI TANGGAL ITU.
				totalHariHadir++
				upah := AmbilUpahPadaTanggal(input.RiwayatUpah, a.Tanggal)
				rate := decimal.Zero
				if upah != nil {
					rate = upah.UpahHarian
				}
				// TAMBAHKAN KE GAJI POKOK.
				gajiPokok = gajiPokok.Add(rate)

				// CATAT 1 BARIS DI SLIP.
				tgl := a.Tanggal
				qty := decimal.NewFromInt(1)
				rincianList = append(rincianList, domain.RincianGaji{
					Komponen:   domain.KomponenGajiPokok,
					Tanggal:    &tgl,
					Keterangan: fmt.Sprintf("Upah harian hadir (%s)", a.ShiftNama),
					Qty:        &qty,
					Tarif:      &rate,
					Jumlah:     rate,
					AbsensiID:  &a.ID,
				})
			}
		}
	} else {
		// 1B. GAJI POKOK: PEKERJA BULANAN.
		var semuaHariKerja []time.Time
		var hariKerjaEfektif []time.Time

		// CEK SETIAP TANGGAL DALAM PERIODE.
		curr := input.Periode.TglMulai
		for !curr.After(input.Periode.TglSelesai) {
			// HARI MINGGU DAN TANGGAL MERAH BUKAN HARI KERJA.
			isMinggu := curr.Weekday() == time.Sunday
			isLibur := input.HariLibur[curr.Format("2006-01-02")]

			if !isMinggu && !isLibur {
				// MASUK HITUNGAN HARI KERJA (N).
				semuaHariKerja = append(semuaHariKerja, curr)

				// CEK SUDAH MULAI KERJA DAN BELUM BERHENTI.
				mulaiKerja := p.TglMulai
				berhentiKerja := p.TglBerhenti

				isSetelahMulai := !curr.Before(mulaiKerja)
				isSebelumBerhenti := berhentiKerja == nil || !curr.After(*berhentiKerja)

				// HARI KERJA EFEKTIF: HARI YANG BENAR-BENAR DIJALANI.
				if isSetelahMulai && isSebelumBerhenti {
					hariKerjaEfektif = append(hariKerjaEfektif, curr)
				}
			}
			// LANJUT KE BESOK.
			curr = curr.AddDate(0, 0, 1)
		}

		// N = JUMLAH HARI KERJA DALAM PERIODE.
		totalHariKerjaN := len(semuaHariKerja)
		if totalHariKerjaN > 0 {
			decN := decimal.NewFromInt(int64(totalHariKerjaN))

			// KELOMPOKKAN HARI EFEKTIF PER GAJI (JAGA-JAGA GAJI NAIK DI TENGAH PERIODE).
			type gajiGroup struct {
				gaji  decimal.Decimal
				count int64
			}
			var groups []gajiGroup
			for _, tgl := range hariKerjaEfektif {
				upah := AmbilUpahPadaTanggal(input.RiwayatUpah, tgl)
				if upah != nil && upah.GajiBulanan != nil {
					val := *upah.GajiBulanan
					found := false
					for idx := range groups {
						if groups[idx].gaji.Equal(val) {
							groups[idx].count++
							found = true
							break
						}
					}
					if !found {
						groups = append(groups, gajiGroup{gaji: val, count: 1})
					}
				}
			}

			// RUMUS PRORATA: (JUMLAH HARI x GAJI) / N. DIKALI DULU BARU DIBAGI.
			for _, grp := range groups {
				gajiGrp := decimal.NewFromInt(grp.count).Mul(grp.gaji).Div(decN)
				gajiPokok = gajiPokok.Add(gajiGrp)
			}

			// CATAT 1 BARIS GAJI POKOK DI SLIP.
			upahAkhir := AmbilUpahPadaTanggal(input.RiwayatUpah, input.Periode.TglSelesai)
			tarifGaji := decimal.Zero
			if upahAkhir != nil && upahAkhir.GajiBulanan != nil {
				tarifGaji = *upahAkhir.GajiBulanan
			}
			qtyProporsi := decimal.NewFromInt(int64(len(hariKerjaEfektif))).Div(decN)
			tglSelesai := input.Periode.TglSelesai
			rincianList = append(rincianList, domain.RincianGaji{
				Komponen:   domain.KomponenGajiPokok,
				Tanggal:    &tglSelesai,
				Keterangan: fmt.Sprintf("Gaji bulanan proporsional (%d/%d hari kerja)", len(hariKerjaEfektif), totalHariKerjaN),
				Qty:        &qtyProporsi,
				Tarif:      &tarifGaji,
				Jumlah:     gajiPokok,
			})

			// POTONGAN ALPA: CEK SETIAP HARI KERJA EFEKTIF.
			for _, tgl := range hariKerjaEfektif {
				tglStr := tgl.Format("2006-01-02")
				a, hasAbsen := absensiPerTanggal[tglStr]

				isAlpa := false
				var absID *int
				// TIDAK ADA ABSENSI ATAU STATUS ALPA = DIPOTONG. SAKIT/IZIN/CUTI TIDAK.
				if !hasAbsen {
					isAlpa = true
				} else if a.Status == domain.StatusAlpa {
					isAlpa = true
					absID = &a.ID
				} else if a.Status == domain.StatusHadir {
					totalHariHadir++
				}

				// POTONG 1 HARI UPAH, CATAT DI SLIP (NILAI MINUS).
				if isAlpa {
					upah := AmbilUpahPadaTanggal(input.RiwayatUpah, tgl)
					potAlpaHari := decimal.Zero
					if upah != nil {
						potAlpaHari = upah.UpahHarian
					}
					totalPotAlpa = totalPotAlpa.Add(potAlpaHari)

					tglCopy := tgl
					qtySatu := decimal.NewFromInt(1)
					negatifAlpa := potAlpaHari.Neg()
					rincianList = append(rincianList, domain.RincianGaji{
						Komponen:   domain.KomponenPotAlpa,
						Tanggal:    &tglCopy,
						Keterangan: "Potongan alpa 1 hari",
						Qty:        &qtySatu,
						Tarif:      &potAlpaHari,
						Jumlah:     negatifAlpa,
						AbsensiID:  absID,
					})
				}
			}
		}
	}

	// 2. LEMBUR DAN TERLAMBAT: DIHITUNG PER HARI.
	for _, a := range input.Absensi {
		// UPAH PER JAM DI TANGGAL ITU.
		upah := AmbilUpahPadaTanggal(input.RiwayatUpah, a.Tanggal)
		upahHarian := decimal.Zero
		var gajiBulanan *decimal.Decimal
		if upah != nil {
			upahHarian = upah.UpahHarian
			gajiBulanan = upah.GajiBulanan
		}
		upahPerJam := HitungUpahPerJam(p.Jenis, upahHarian, gajiBulanan, st.JamPerHari, st.JamPerBulan)

		// LEMBUR: HANYA KALAU HADIR. JAM PERTAMA 1,5x, BERIKUTNYA 2x.
		if a.Status == domain.StatusHadir && a.MenitLembur > 0 {
			jamDibayar := HitungJamLemburDibayar(a.MenitLembur, st.LemburPembulatanMnt)
			if jamDibayar > 0 {
				nilaiLembur := HitungNilaiLembur(jamDibayar, upahPerJam, st.LemburFaktorJam1, st.LemburFaktorBerikut)
				totalLembur = totalLembur.Add(nilaiLembur)
				totalJamLembur += jamDibayar

				// CATAT 1 BARIS LEMBUR DI SLIP.
				tglCopy := a.Tanggal
				qtyJam := decimal.NewFromInt(int64(jamDibayar))
				rincianList = append(rincianList, domain.RincianGaji{
					Komponen:   domain.KomponenLembur,
					Tanggal:    &tglCopy,
					Keterangan: fmt.Sprintf("Lembur %d jam (%d mnt)", jamDibayar, a.MenitLembur),
					Qty:        &qtyJam,
					Tarif:      &upahPerJam,
					Jumlah:     nilaiLembur,
					AbsensiID:  &a.ID,
				})
			}
		}

		// TERLAMBAT: LEBIH DARI 15 MENIT, POTONG 1 JAM UPAH.
		if a.MenitTerlambat > st.ToleransiTerlambatMnt {
			potTerlambat := st.PotonganTerlambatJam.Mul(upahPerJam)
			totalPotTerlambat = totalPotTerlambat.Add(potTerlambat)

			// CATAT 1 BARIS POTONGAN TELAT DI SLIP (NILAI MINUS).
			tglCopy := a.Tanggal
			qtyPot := st.PotonganTerlambatJam
			negatifPot := potTerlambat.Neg()
			rincianList = append(rincianList, domain.RincianGaji{
				Komponen:   domain.KomponenPotTerlambat,
				Tanggal:    &tglCopy,
				Keterangan: fmt.Sprintf("Potongan keterlambatan %d mnt (1 jam upah)", a.MenitTerlambat),
				Qty:        &qtyPot,
				Tarif:      &upahPerJam,
				Jumlah:     negatifPot,
				AbsensiID:  &a.ID,
			})
		}
	}

	// 3. KOREKSI DARI PERIODE LALU.
	for _, kor := range input.KoreksiList {
		totalKoreksi = totalKoreksi.Add(kor.Selisih)

		tglSelesai := input.Periode.TglSelesai
		qtySatu := decimal.NewFromInt(1)
		korID := kor.ID
		rincianList = append(rincianList, domain.RincianGaji{
			Komponen:   domain.KomponenKoreksi,
			Tanggal:    &tglSelesai,
			Keterangan: fmt.Sprintf("Koreksi gaji: %s", kor.Alasan),
			Qty:        &qtySatu,
			Tarif:      &kor.Selisih,
			Jumlah:     kor.Selisih,
			KoreksiID:  &korID,
		})
	}

	// 4. KASBON.
	// JUMLAHKAN SEMUA SISA UTANG KASBON.
	saldoKasbonTotal := decimal.Zero
	for _, k := range input.KasbonList {
		saldoKasbonTotal = saldoKasbonTotal.Add(k.SisaJumlah)
	}

	// DASAR HITUNG BATAS 30%.
	basisKasbon := decimal.Zero
	// HARIAN (UPAH_HARIAN): DASARNYA UPAH 1 HARI.
	if p.Jenis == domain.JenisHarian && st.KasbonBasisHarian == "UPAH_HARIAN" {
		upahAkhir := AmbilUpahPadaTanggal(input.RiwayatUpah, input.Periode.TglSelesai)
		if upahAkhir != nil {
			basisKasbon = upahAkhir.UpahHarian
		}
	} else {
		// BULANAN ATAU GAJI_PERIODE: DASARNYA GAJI PERIODE INI.
		basisKasbon = gajiPokok.Add(totalLembur).Sub(totalPotTerlambat).Sub(totalPotAlpa)
		// TIDAK BOLEH MINUS.
		if basisKasbon.LessThan(decimal.Zero) {
			basisKasbon = decimal.Zero
		}
	}

	// BATAS POTONGAN = 30% x DASAR.
	faktorBatasKasbon := st.KasbonMaksPersen.Div(decimal.NewFromInt(100))
	batasKasbon := basisKasbon.Mul(faktorBatasKasbon)

	// POTONGAN = YANG LEBIH KECIL: SISA UTANG ATAU BATAS 30%.
	potonganKasbon := decimal.Min(saldoKasbonTotal, batasKasbon)
	if potonganKasbon.LessThan(decimal.Zero) {
		potonganKasbon = decimal.Zero
	}

	// URUTKAN KASBON DARI YANG PALING LAMA (FIFO).
	sort.SliceStable(input.KasbonList, func(i, j int) bool {
		if input.KasbonList[i].Tanggal.Equal(input.KasbonList[j].Tanggal) {
			return input.KasbonList[i].ID < input.KasbonList[j].ID
		}
		return input.KasbonList[i].Tanggal.Before(input.KasbonList[j].Tanggal)
	})

	// BAGI POTONGAN KE TIAP KASBON, YANG LAMA DILUNASI DULU.
	sisaAlokasiPotongan := potonganKasbon
	var potKasbonOutputs []PotonganKasbonOutput

	for _, k := range input.KasbonList {
		if sisaAlokasiPotongan.IsZero() {
			break
		}
		alokasi := decimal.Min(k.SisaJumlah, sisaAlokasiPotongan)
		if alokasi.GreaterThan(decimal.Zero) {
			potKasbonOutputs = append(potKasbonOutputs, PotonganKasbonOutput{
				KasbonID: k.ID,
				Jumlah:   alokasi,
			})
			sisaAlokasiPotongan = sisaAlokasiPotongan.Sub(alokasi)
		}
	}

	// CATAT 1 BARIS POTONGAN KASBON DI SLIP (NILAI MINUS).
	if potonganKasbon.GreaterThan(decimal.Zero) {
		tglSelesai := input.Periode.TglSelesai
		qtySatu := decimal.NewFromInt(1)
		negatifKasbon := potonganKasbon.Neg()
		rincianList = append(rincianList, domain.RincianGaji{
			Komponen:   domain.KomponenPotKasbon,
			Tanggal:    &tglSelesai,
			Keterangan: "Potongan kasbon pekerja",
			Qty:        &qtySatu,
			Tarif:      &potonganKasbon,
			Jumlah:     negatifKasbon,
		})
	}

	// SISA UTANG SETELAH DIPOTONG.
	sisaSaldoAkhir := saldoKasbonTotal.Sub(potonganKasbon)

	// 5. TOTAL = POKOK + LEMBUR - TELAT - ALPA - KASBON + KOREKSI.
	totalGaji := gajiPokok.Add(totalLembur).Sub(totalPotTerlambat).Sub(totalPotAlpa).Sub(potonganKasbon).Add(totalKoreksi)

	// HASIL: RINGKASAN GAJI.
	hasil := domain.HasilGaji{
		PeriodeID:    input.Periode.ID,
		PekerjaID:    p.ID,
		PekerjaKode:  p.Kode,
		PekerjaNama:  p.Nama,
		PekerjaJenis: string(p.Jenis),
		HariHadir:    totalHariHadir,
		JamLembur:    totalJamLembur,
		GajiPokok:    gajiPokok,
		Lembur:       totalLembur,
		PotTerlambat: totalPotTerlambat,
		PotAlpa:      totalPotAlpa,
		PotKasbon:    potonganKasbon,
		Koreksi:      totalKoreksi,
		Total:        totalGaji,
	}

	// KIRIM SEMUA HASIL.
	return HitungOutput{
		HasilGaji:       hasil,
		Rincian:         rincianList,
		PotonganKasbon:  potKasbonOutputs,
		SisaSaldoKasbon: sisaSaldoAkhir,
	}
}
