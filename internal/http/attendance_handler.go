package http

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/service"
)

type AttendanceHandler struct {
	attendanceService *service.AttendanceService
	sm                *SessionManager
	renderer          *TemplateRenderer
}

func NewAttendanceHandler(
	attendanceService *service.AttendanceService,
	sm *SessionManager,
	renderer *TemplateRenderer,
) *AttendanceHandler {
	return &AttendanceHandler{
		attendanceService: attendanceService,
		sm:                sm,
		renderer:          renderer,
	}
}

func (h *AttendanceHandler) Index(w http.ResponseWriter, r *http.Request) {
	tanggalStr := r.URL.Query().Get("tanggal")
	refDate := time.Now()
	if tanggalStr != "" {
		if t, err := time.Parse("2006-01-02", tanggalStr); err == nil {
			refDate = t
		}
	}

	filterJenis := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("jenis")))
	if filterJenis != "HARIAN" && filterJenis != "BULANAN" {
		filterJenis = ""
	}
	sortOrder := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort")))

	sheet, err := h.attendanceService.GetAttendanceSheet(r.Context(), refDate)
	if err != nil {
		http.Error(w, "Gagal memuat lembar absensi: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Hitung statistik untuk filter pills
	totalCount := len(sheet.Rows)
	harianCount := 0
	bulananCount := 0
	for _, row := range sheet.Rows {
		if row.Pekerja.Jenis == domain.JenisHarian {
			harianCount++
		} else if row.Pekerja.Jenis == domain.JenisBulanan {
			bulananCount++
		}
	}

	// Terapkan filter jenis
	if filterJenis != "" {
		var filteredRows []domain.AbsensiRowItem
		for _, row := range sheet.Rows {
			if string(row.Pekerja.Jenis) == filterJenis {
				filteredRows = append(filteredRows, row)
			}
		}
		sheet.Rows = filteredRows
	}

	// Terapkan pengurutan (sorting)
	if sortOrder != "" {
		sort.SliceStable(sheet.Rows, func(i, j int) bool {
			rowI := sheet.Rows[i]
			rowJ := sheet.Rows[j]
			switch sortOrder {
			case "bulanan":
				if rowI.Pekerja.Jenis != rowJ.Pekerja.Jenis {
					return rowI.Pekerja.Jenis == domain.JenisBulanan
				}
				if rowI.HasJadwal != rowJ.HasJadwal {
					return rowI.HasJadwal
				}
				return rowI.Pekerja.Kode < rowJ.Pekerja.Kode
			case "harian":
				if rowI.Pekerja.Jenis != rowJ.Pekerja.Jenis {
					return rowI.Pekerja.Jenis == domain.JenisHarian
				}
				if rowI.HasJadwal != rowJ.HasJadwal {
					return rowI.HasJadwal
				}
				return rowI.Pekerja.Kode < rowJ.Pekerja.Kode
			case "kode":
				return rowI.Pekerja.Kode < rowJ.Pekerja.Kode
			case "nama":
				return rowI.Pekerja.Nama < rowJ.Pekerja.Nama
			default:
				if rowI.HasJadwal != rowJ.HasJadwal {
					return rowI.HasJadwal
				}
				return rowI.Pekerja.Kode < rowJ.Pekerja.Kode
			}
		})
	}

	prevDay := sheet.Tanggal.AddDate(0, 0, -1).Format("2006-01-02")
	nextDay := sheet.Tanggal.AddDate(0, 0, 1).Format("2006-01-02")

	h.renderer.Render(w, r, "absensi.html", map[string]any{
		"Title":        "Absensi Massal - " + sheet.TanggalStr,
		"ActiveMenu":   "absensi",
		"Sheet":        sheet,
		"PrevDay":      prevDay,
		"NextDay":      nextDay,
		"FilterJenis":  filterJenis,
		"SortOrder":    sortOrder,
		"TotalCount":   totalCount,
		"HarianCount":  harianCount,
		"BulananCount": bulananCount,
	})
}

func (h *AttendanceHandler) SaveBatch(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	if err := r.ParseForm(); err != nil {
		h.sm.SetFlashError(sess, "Gagal membaca form absensi")
		http.Redirect(w, r, "/absensi", http.StatusSeeOther)
		return
	}

	tanggalStr := r.FormValue("tanggal_str")
	date, err := time.Parse("2006-01-02", tanggalStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Tanggal tidak valid")
		http.Redirect(w, r, "/absensi", http.StatusSeeOther)
		return
	}

	// Kumpulkan ID semua pekerja dari form
	workerIDMap := make(map[int]bool)
	for key := range r.PostForm {
		if strings.HasPrefix(key, "status_") {
			idStr := strings.TrimPrefix(key, "status_")
			if id, err := strconv.Atoi(idStr); err == nil {
				workerIDMap[id] = true
			}
		}
	}

	var items []service.AttendanceInputItem
	for id := range workerIDMap {
		statusStr := r.FormValue(fmt.Sprintf("status_%d", id))
		shiftIDStr := r.FormValue(fmt.Sprintf("shift_%d", id))
		masukStr := r.FormValue(fmt.Sprintf("masuk_%d", id))
		keluarStr := r.FormValue(fmt.Sprintf("keluar_%d", id))
		catatan := r.FormValue(fmt.Sprintf("catatan_%d", id))

		if statusStr == "" {
			continue
		}

		shiftID, _ := strconv.Atoi(shiftIDStr)
		terlambatStr := r.FormValue(fmt.Sprintf("terlambat_%d", id))
		lemburStr := r.FormValue(fmt.Sprintf("lembur_%d", id))
		isTerlambat := terlambatStr == "1" || terlambatStr == "on" || terlambatStr == "true"
		var jamLembur float64
		if lemburStr != "" {
			jamLembur, _ = strconv.ParseFloat(strings.ReplaceAll(lemburStr, ",", "."), 64)
		}

		var jamMasuk, jamKeluar *time.Time

		// Parse input datetime-local jika ada
		if masukStr != "" {
			if tm, err := time.ParseInLocation("2006-01-02T15:04", masukStr, date.Location()); err == nil {
				jamMasuk = &tm
			} else if tm, err := time.ParseInLocation("2006-01-02 15:04:05", masukStr, date.Location()); err == nil {
				jamMasuk = &tm
			}
		}

		if keluarStr != "" {
			if tk, err := time.ParseInLocation("2006-01-02T15:04", keluarStr, date.Location()); err == nil {
				jamKeluar = &tk
			} else if tk, err := time.ParseInLocation("2006-01-02 15:04:05", keluarStr, date.Location()); err == nil {
				jamKeluar = &tk
			}
		}

		items = append(items, service.AttendanceInputItem{
			PekerjaID:   id,
			ShiftID:     shiftID,
			Status:      domain.StatusAbsensi(statusStr),
			JamMasuk:    jamMasuk,
			JamKeluar:   jamKeluar,
			IsTerlambat: isTerlambat,
			JamLembur:   jamLembur,
			Catatan:     catatan,
		})
	}

	err = h.attendanceService.SaveBatchAttendance(r.Context(), actorID, date, items)
	if err != nil {
		h.sm.SetFlashError(sess, err.Error())
	} else {
		h.sm.SetFlashSuccess(sess, fmt.Sprintf("Data absensi tanggal %s berhasil disimpan", date.Format("02/01/2006")))
	}

	redirectURL := "/absensi?tanggal=" + tanggalStr
	filterJenis := r.FormValue("filter_jenis")
	sortOrder := r.FormValue("sort_order")
	if filterJenis != "" {
		redirectURL += "&jenis=" + filterJenis
	}
	if sortOrder != "" {
		redirectURL += "&sort=" + sortOrder
	}
	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
}

func (h *AttendanceHandler) ApplySelectedStatus(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	if err := r.ParseForm(); err != nil {
		h.sm.SetFlashError(sess, "Gagal membaca form")
		http.Redirect(w, r, "/absensi", http.StatusSeeOther)
		return
	}

	tanggalStr := r.FormValue("tanggal_str")
	filterJenis := r.FormValue("filter_jenis")
	sortOrder := r.FormValue("sort_order")
	redirectURL := "/absensi?tanggal=" + tanggalStr
	if filterJenis != "" {
		redirectURL += "&jenis=" + filterJenis
	}
	if sortOrder != "" {
		redirectURL += "&sort=" + sortOrder
	}

	date, err := time.Parse("2006-01-02", tanggalStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Tanggal tidak valid")
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
		return
	}

	statusStr := r.FormValue("batch_status")
	selectedIDs := r.PostForm["selected_pekerja"]

	var workerIDs []int
	for _, idStr := range selectedIDs {
		if id, err := strconv.Atoi(idStr); err == nil {
			workerIDs = append(workerIDs, id)
		}
	}

	if len(workerIDs) == 0 {
		h.sm.SetFlashWarning(sess, "Silakan centang pekerja yang ingin diterapkan statusnya")
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
		return
	}

	err = h.attendanceService.ApplyStatusToSelected(r.Context(), actorID, date, workerIDs, domain.StatusAbsensi(statusStr))
	if err != nil {
		h.sm.SetFlashError(sess, err.Error())
	} else {
		h.sm.SetFlashSuccess(sess, fmt.Sprintf("Status %s berhasil diterapkan ke %d pekerja terpilih", statusStr, len(workerIDs)))
	}

	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
}
