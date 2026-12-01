package payroll

import (
	"fmt"
	"sort"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
)

func init() {
	decimal.DivisionPrecision = 32
}

type EngineSettings struct {
	ToleransiTerlambatMnt int             // default 15
	PotonganTerlambatJam  decimal.Decimal // default 1
	LemburPembulatanMnt   int             // default 50
	LemburFaktorJam1      decimal.Decimal // default 1.5
	LemburFaktorBerikut   decimal.Decimal // default 2.0
	JamPerHari            decimal.Decimal // default 8
	JamPerBulan           decimal.Decimal // default 173
	KasbonMaksPersen      decimal.Decimal // default 30
	KasbonBasisHarian     string          // UPAH_HARIAN / GAJI_PERIODE
}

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

type KasbonItem struct {
	ID         int
	Tanggal    time.Time
	SisaJumlah decimal.Decimal
}

type KoreksiItem struct {
	ID        int
	AbsensiID *int
	Selisih   decimal.Decimal
	Alasan    string
}

type HitungInput struct {
	Pekerja     domain.Pekerja
	RiwayatUpah []domain.RiwayatUpah
	Periode     domain.Periode
	Absensi     []domain.Absensi
	HariLibur   map[string]bool // key: YYYY-MM-DD
	Shifts      map[int]domain.Shift
	KasbonList  []KasbonItem
	KoreksiList []KoreksiItem
	Settings    EngineSettings
}

type PotonganKasbonOutput struct {
	KasbonID int
	Jumlah   decimal.Decimal
}

type HitungOutput struct {
	HasilGaji       domain.HasilGaji
	Rincian         []domain.RincianGaji
	PotonganKasbon  []PotonganKasbonOutput
	SisaSaldoKasbon decimal.Decimal
}

// HitungUpahPerJam menghitung upah per jam (Section 5.2):
// harian = upah harian ÷ 8, bulanan = gaji bulanan ÷ 173
func HitungUpahPerJam(jenis domain.JenisPekerja, upahHarian decimal.Decimal, gajiBulanan *decimal.Decimal, jamPerHari, jamPerBulan decimal.Decimal) decimal.Decimal {
	if jenis == domain.JenisHarian {
		if jamPerHari.IsZero() {
			jamPerHari = decimal.NewFromInt(8)
		}
		return upahHarian.Div(jamPerHari)
	}

	if jamPerBulan.IsZero() {
		jamPerBulan = decimal.NewFromInt(173)
	}
	if gajiBulanan != nil && !gajiBulanan.IsZero() {
		return gajiBulanan.Div(jamPerBulan)
	}
	return decimal.Zero
}

// HitungJamLemburDibayar mengubah menit lembur menjadi jam bayar (Section 5.5):
// menit_lembur ÷ 60 (jam penuh) + 1 jika sisa menit ≥ 50, selain itu dibuang.
func HitungJamLemburDibayar(menitLembur, pembulatanMnt int) int {
	if menitLembur <= 0 {
		return 0
	}
	fullHours := menitLembur / 60
	remMinutes := menitLembur % 60
	if remMinutes >= pembulatanMnt {
		fullHours++
	}
	return fullHours
}

// HitungNilaiLembur menghitung tarif lembur (Section 5.5):
// Jam ke-1 = 1.5 × upah/jam, jam ke-2 dan seterusnya = 2 × upah/jam
func HitungNilaiLembur(jamDibayar int, upahPerJam, faktor1, faktorBerikut decimal.Decimal) decimal.Decimal {
	if jamDibayar <= 0 {
		return decimal.Zero
	}

	// Jam pertama
	total := faktor1.Mul(upahPerJam)

	// Jam ke-2 dan seterusnya
	if jamDibayar > 1 {
		jamSisa := decimal.NewFromInt(int64(jamDibayar - 1))
		tambahan := jamSisa.Mul(faktorBerikut).Mul(upahPerJam)
		total = total.Add(tambahan)
	}

	return total
}

// AmbilUpahPadaTanggal mencari riwayat upah yang berlaku pada tanggal tertentu (Section 5.2):
// baris riwayat_upah dengan berlaku_mulai terbesar yang <= tanggal
func AmbilUpahPadaTanggal(riwayat []domain.RiwayatUpah, tanggal time.Time) *domain.RiwayatUpah {
	var best *domain.RiwayatUpah
	targetDate := tanggal.Format("2006-01-02")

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

// HitungGajiPekerja adalah fungsi murni utama untuk menghitung gaji seorang pekerja dalam satu periode.
func HitungGajiPekerja(input HitungInput) HitungOutput {
	st := input.Settings
	p := input.Pekerja

	var rincianList []domain.RincianGaji
	gajiPokok := decimal.Zero
	totalLembur := decimal.Zero
	totalJamLembur := 0
	totalHariHadir := 0
	totalPotTerlambat := decimal.Zero
	totalPotAlpa := decimal.Zero
	totalKoreksi := decimal.Zero

	// Map absensi berdasarkan tanggal (YYYY-MM-DD)
	absensiPerTanggal := make(map[string]domain.Absensi)
	for _, a := range input.Absensi {
		absensiPerTanggal[a.Tanggal.Format("2006-01-02")] = a
	}

	// 1. HITUNG GAJI POKOK & ALPA
	if p.Jenis == domain.JenisHarian {
		// PEKERJA HARIAN (Section 5.6):
		// Gaji pokok = Σ upah_harian(tanggal) untuk setiap hari berstatus HADIR di periode
		for _, a := range input.Absensi {
			if a.Status == domain.StatusHadir {
				totalHariHadir++
				upah := AmbilUpahPadaTanggal(input.RiwayatUpah, a.Tanggal)
				rate := decimal.Zero
				if upah != nil {
					rate = upah.UpahHarian
				}
				gajiPokok = gajiPokok.Add(rate)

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
		// PEKERJA BULANAN (Section 5.6):
		// N = jumlah hari kerja dalam periode (Senin-Sabtu, bukan libur)
		// Hari kerja efektif = hari kerja antara max(mulai_periode, mulai_kerja) dan min(selesai_periode, berhenti)
		var semuaHariKerja []time.Time
		var hariKerjaEfektif []time.Time

		curr := input.Periode.TglMulai
		for !curr.After(input.Periode.TglSelesai) {
			isMinggu := curr.Weekday() == time.Sunday
			isLibur := input.HariLibur[curr.Format("2006-01-02")]

			if !isMinggu && !isLibur {
				semuaHariKerja = append(semuaHariKerja, curr)

				mulaiKerja := p.TglMulai
				berhentiKerja := p.TglBerhenti

				isSetelahMulai := !curr.Before(mulaiKerja)
				isSebelumBerhenti := berhentiKerja == nil || !curr.After(*berhentiKerja)

				if isSetelahMulai && isSebelumBerhenti {
					hariKerjaEfektif = append(hariKerjaEfektif, curr)
				}
			}
			curr = curr.AddDate(0, 0, 1)
		}

		totalHariKerjaN := len(semuaHariKerja)
		if totalHariKerjaN > 0 {
			decN := decimal.NewFromInt(int64(totalHariKerjaN))

			// Hitung gaji pokok: lakukan perkalian sebelum pembagian (Section 2 & 5.6)
			// Kelompokkan hari kerja efektif berdasarkan nilai gaji bulanannya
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

			for _, grp := range groups {
				// (count * gaji) / N
				gajiGrp := decimal.NewFromInt(grp.count).Mul(grp.gaji).Div(decN)
				gajiPokok = gajiPokok.Add(gajiGrp)
			}

			// Buat rincian komponen gaji pokok bulanan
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

			// Alpa pekerja bulanan: setiap hari kerja efektif yang tidak hadir tanpa status SAKIT, IZIN, atau CUTI
			for _, tgl := range hariKerjaEfektif {
				tglStr := tgl.Format("2006-01-02")
				a, hasAbsen := absensiPerTanggal[tglStr]

				isAlpa := false
				var absID *int
				if !hasAbsen {
					isAlpa = true
				} else if a.Status == domain.StatusAlpa {
					isAlpa = true
					absID = &a.ID
				} else if a.Status == domain.StatusHadir {
					totalHariHadir++
				}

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

	// 2. HITUNG LEMBUR & TERLAMBAT DARI ABSENSI
	for _, a := range input.Absensi {
		upah := AmbilUpahPadaTanggal(input.RiwayatUpah, a.Tanggal)
		upahHarian := decimal.Zero
		var gajiBulanan *decimal.Decimal
		if upah != nil {
			upahHarian = upah.UpahHarian
			gajiBulanan = upah.GajiBulanan
		}
		upahPerJam := HitungUpahPerJam(p.Jenis, upahHarian, gajiBulanan, st.JamPerHari, st.JamPerBulan)

		// Lembur: hanya jika status HADIR
		if a.Status == domain.StatusHadir && a.MenitLembur > 0 {
			jamDibayar := HitungJamLemburDibayar(a.MenitLembur, st.LemburPembulatanMnt)
			if jamDibayar > 0 {
				nilaiLembur := HitungNilaiLembur(jamDibayar, upahPerJam, st.LemburFaktorJam1, st.LemburFaktorBerikut)
				totalLembur = totalLembur.Add(nilaiLembur)
				totalJamLembur += jamDibayar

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

		// Terlambat: jika menit_terlambat > toleransiTerlambatMnt (15 mnt)
		if a.MenitTerlambat > st.ToleransiTerlambatMnt {
			potTerlambat := st.PotonganTerlambatJam.Mul(upahPerJam)
			totalPotTerlambat = totalPotTerlambat.Add(potTerlambat)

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

	// 3. KOREKSI DARI PERIODE SEBELUMNYA (Section 5.10)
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

	// 4. KASBON (Section 5.7)
	// Saldo kasbon total yang belum dipotong dari periode tertutup
	saldoKasbonTotal := decimal.Zero
	for _, k := range input.KasbonList {
		saldoKasbonTotal = saldoKasbonTotal.Add(k.SisaJumlah)
	}

	// Basis batas kasbon 30%
	basisKasbon := decimal.Zero
	if p.Jenis == domain.JenisHarian && st.KasbonBasisHarian == "UPAH_HARIAN" {
		upahAkhir := AmbilUpahPadaTanggal(input.RiwayatUpah, input.Periode.TglSelesai)
		if upahAkhir != nil {
			basisKasbon = upahAkhir.UpahHarian
		}
	} else {
		// Bulanan atau harian dengan basis GAJI_PERIODE
		basisKasbon = gajiPokok.Add(totalLembur).Sub(totalPotTerlambat).Sub(totalPotAlpa)
		if basisKasbon.LessThan(decimal.Zero) {
			basisKasbon = decimal.Zero
		}
	}

	faktorBatasKasbon := st.KasbonMaksPersen.Div(decimal.NewFromInt(100))
	batasKasbon := basisKasbon.Mul(faktorBatasKasbon)

	potonganKasbon := decimal.Min(saldoKasbonTotal, batasKasbon)
	if potonganKasbon.LessThan(decimal.Zero) {
		potonganKasbon = decimal.Zero
	}

	// Alokasikan potongan kasbon secara FIFO (dari yang tertua)
	sort.SliceStable(input.KasbonList, func(i, j int) bool {
		if input.KasbonList[i].Tanggal.Equal(input.KasbonList[j].Tanggal) {
			return input.KasbonList[i].ID < input.KasbonList[j].ID
		}
		return input.KasbonList[i].Tanggal.Before(input.KasbonList[j].Tanggal)
	})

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

	sisaSaldoAkhir := saldoKasbonTotal.Sub(potonganKasbon)

	// 5. TOTAL AKHIR (Section 5.8):
	// total = gaji_pokok + lembur − pot_terlambat − pot_alpa − pot_kasbon + koreksi
	totalGaji := gajiPokok.Add(totalLembur).Sub(totalPotTerlambat).Sub(totalPotAlpa).Sub(potonganKasbon).Add(totalKoreksi)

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

	return HitungOutput{
		HasilGaji:       hasil,
		Rincian:         rincianList,
		PotonganKasbon:  potKasbonOutputs,
		SisaSaldoKasbon: sisaSaldoAkhir,
	}
}
