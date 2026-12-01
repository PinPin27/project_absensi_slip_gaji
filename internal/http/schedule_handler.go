package http

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/service"
)

type ScheduleHandler struct {
	scheduleService *service.ScheduleService
	sm              *SessionManager
	renderer        *TemplateRenderer
}

func NewScheduleHandler(scheduleService *service.ScheduleService, sm *SessionManager, renderer *TemplateRenderer) *ScheduleHandler {
	return &ScheduleHandler{
		scheduleService: scheduleService,
		sm:              sm,
		renderer:        renderer,
	}
}

func (h *ScheduleHandler) Index(w http.ResponseWriter, r *http.Request) {
	tanggalStr := r.URL.Query().Get("tanggal")
	refDate := time.Now()
	if tanggalStr != "" {
		if t, err := time.Parse("2006-01-02", tanggalStr); err == nil {
			refDate = t
		}
	}

	matrix, err := h.scheduleService.GetWeeklySchedule(r.Context(), refDate)
	if err != nil {
		http.Error(w, "Gagal memuat jadwal shift: "+err.Error(), http.StatusInternalServerError)
		return
	}

	prevWeek := matrix.TglSenin.AddDate(0, 0, -7).Format("2006-01-02")
	nextWeek := matrix.TglSenin.AddDate(0, 0, 7).Format("2006-01-02")

	h.renderer.Render(w, r, "jadwal.html", map[string]any{
		"Title":      "Jadwal Shift Mingguan",
		"ActiveMenu": "jadwal",
		"Matrix":     matrix,
		"PrevWeek":   prevWeek,
		"NextWeek":   nextWeek,
		"CurrentSeninStr": matrix.TglSenin.Format("2006-01-02"),
	})
}

func (h *ScheduleHandler) Save(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	if err := r.ParseForm(); err != nil {
		h.sm.SetFlashError(sess, "Gagal membaca form jadwal")
		http.Redirect(w, r, "/jadwal", http.StatusSeeOther)
		return
	}

	seninStr := r.FormValue("senin_str")
	var schedules []domain.JadwalShift

	for key, values := range r.PostForm {
		if strings.HasPrefix(key, "shift_") {
			// Format key: shift_<pekerja_id>_<YYYY-MM-DD>
			parts := strings.Split(key, "_")
			if len(parts) >= 3 {
				pekerjaID, err := strconv.Atoi(parts[1])
				if err != nil {
					continue
				}
				tgl, err := time.Parse("2006-01-02", parts[2])
				if err != nil {
					continue
				}
				shiftID := 0
				if len(values) > 0 && values[0] != "" {
					shiftID, _ = strconv.Atoi(values[0])
				}

				schedules = append(schedules, domain.JadwalShift{
					PekerjaID: pekerjaID,
					Tanggal:   tgl,
					ShiftID:   shiftID,
				})
			}
		}
	}

	err := h.scheduleService.SaveWeeklySchedule(r.Context(), actorID, schedules)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal menyimpan jadwal: "+err.Error())
	} else {
		h.sm.SetFlashSuccess(sess, "Perubahan jadwal shift mingguan berhasil disimpan")
	}

	redirectURL := "/jadwal"
	if seninStr != "" {
		redirectURL += "?tanggal=" + seninStr
	}
	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
}

func (h *ScheduleHandler) CopyPreviousWeek(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	targetMondayStr := r.FormValue("target_monday")
	targetMonday, err := time.Parse("2006-01-02", targetMondayStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Format tanggal target tidak valid")
		http.Redirect(w, r, "/jadwal", http.StatusSeeOther)
		return
	}

	copiedCount, err := h.scheduleService.CopyPreviousWeekSchedule(r.Context(), actorID, targetMonday)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal menyalin jadwal: "+err.Error())
	} else {
		h.sm.SetFlashSuccess(sess, fmt.Sprintf("Berhasil menyalin %d jadwal shift dari minggu sebelumnya", copiedCount))
	}

	http.Redirect(w, r, "/jadwal?tanggal="+targetMondayStr, http.StatusSeeOther)
}

func (h *ScheduleHandler) ChangeShift(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	if err := r.ParseForm(); err != nil {
		h.sm.SetFlashError(sess, "Gagal membaca form perubahan shift")
		http.Redirect(w, r, "/jadwal", http.StatusSeeOther)
		return
	}

	pekerjaID, _ := strconv.Atoi(r.FormValue("pekerja_id"))
	newShiftID, _ := strconv.Atoi(r.FormValue("new_shift_id"))
	seninStr := r.FormValue("senin_str")

	if pekerjaID <= 0 || newShiftID <= 0 {
		h.sm.SetFlashError(sess, "Silakan pilih pekerja dan shift tujuan yang valid")
		redirectURL := "/jadwal"
		if seninStr != "" {
			redirectURL += "?tanggal=" + seninStr
		}
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)
		return
	}

	pemberitahuan, err := h.scheduleService.ChangeWorkerShift(r.Context(), actorID, pekerjaID, newShiftID)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal mengubah shift: "+err.Error())
	} else {
		h.sm.SetFlashSuccess(sess, pemberitahuan)
	}

	redirectURL := "/jadwal"
	if seninStr != "" {
		redirectURL += "?tanggal=" + seninStr
	}
	http.Redirect(w, r, redirectURL, http.StatusSeeOther)
}
