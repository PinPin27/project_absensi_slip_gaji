package http

import (
	"net/http"
	"strconv"
	"time"

	"project_absensi_slip_gaji/internal/service"
)

type SettingHandler struct {
	settingService *service.SettingService
	sm             *SessionManager
	renderer       *TemplateRenderer
}

func NewSettingHandler(settingService *service.SettingService, sm *SessionManager, renderer *TemplateRenderer) *SettingHandler {
	return &SettingHandler{
		settingService: settingService,
		sm:             sm,
		renderer:       renderer,
	}
}

func (h *SettingHandler) Index(w http.ResponseWriter, r *http.Request) {
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "parameter"
	}

	shifts, err := h.settingService.GetAllShifts(r.Context())
	if err != nil {
		http.Error(w, "Gagal memuat shift: "+err.Error(), http.StatusInternalServerError)
		return
	}

	holidays, err := h.settingService.GetAllHolidays(r.Context(), 0)
	if err != nil {
		http.Error(w, "Gagal memuat hari libur: "+err.Error(), http.StatusInternalServerError)
		return
	}

	settings, err := h.settingService.GetAllSettings(r.Context())
	if err != nil {
		http.Error(w, "Gagal memuat pengaturan: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.renderer.Render(w, r, "pengaturan.html", map[string]any{
		"Title":      "Pengaturan Sistem",
		"ActiveMenu": "pengaturan",
		"ActiveTab":  tab,
		"Shifts":     shifts,
		"Holidays":   holidays,
		"Settings":   settings,
		"Today":      time.Now().Format("2006-01-02"),
	})
}

func (h *SettingHandler) UpdateParameter(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	if err := r.ParseForm(); err != nil {
		h.sm.SetFlashError(sess, "Gagal membaca form input")
		http.Redirect(w, r, "/pengaturan?tab=parameter", http.StatusSeeOther)
		return
	}

	for key, values := range r.PostForm {
		if key == "csrf_token" {
			continue
		}
		if len(values) > 0 {
			val := values[0]
			_ = h.settingService.UpdateSetting(r.Context(), actorID, key, val)
		}
	}

	h.sm.SetFlashSuccess(sess, "Parameter pengaturan sistem berhasil disimpan")
	http.Redirect(w, r, "/pengaturan?tab=parameter", http.StatusSeeOther)
}

func (h *SettingHandler) UpdateShift(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	jamMulai := r.FormValue("jam_mulai")
	jamSelesai := r.FormValue("jam_selesai")

	err = h.settingService.UpdateShift(r.Context(), actorID, id, jamMulai, jamSelesai)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal mengubah jam shift: "+err.Error())
	} else {
		h.sm.SetFlashSuccess(sess, "Jam operasional shift berhasil diperbarui")
	}

	http.Redirect(w, r, "/pengaturan?tab=shift", http.StatusSeeOther)
}

func (h *SettingHandler) AddHoliday(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	tanggalStr := r.FormValue("tanggal")
	keterangan := r.FormValue("keterangan")

	tanggal, err := time.Parse("2006-01-02", tanggalStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Format tanggal libur tidak valid")
		http.Redirect(w, r, "/pengaturan?tab=libur", http.StatusSeeOther)
		return
	}

	err = h.settingService.CreateHoliday(r.Context(), actorID, tanggal, keterangan)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal menambah hari libur: "+err.Error())
	} else {
		h.sm.SetFlashSuccess(sess, "Hari libur tanggal merah berhasil ditambahkan")
	}

	http.Redirect(w, r, "/pengaturan?tab=libur", http.StatusSeeOther)
}

func (h *SettingHandler) DeleteHoliday(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	err = h.settingService.DeleteHoliday(r.Context(), actorID, id)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal menghapus hari libur: "+err.Error())
	} else {
		h.sm.SetFlashSuccess(sess, "Hari libur berhasil dihapus")
	}

	http.Redirect(w, r, "/pengaturan?tab=libur", http.StatusSeeOther)
}
