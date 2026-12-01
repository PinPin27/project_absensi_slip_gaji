package http

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/service"
)

type WorkerHandler struct {
	workerService   *service.WorkerService
	settingService  *service.SettingService
	scheduleService *service.ScheduleService
	sm              *SessionManager
	renderer        *TemplateRenderer
}

func NewWorkerHandler(
	workerService *service.WorkerService,
	settingService *service.SettingService,
	scheduleService *service.ScheduleService,
	sm *SessionManager,
	renderer *TemplateRenderer,
) *WorkerHandler {
	return &WorkerHandler{
		workerService:   workerService,
		settingService:  settingService,
		scheduleService: scheduleService,
		sm:              sm,
		renderer:        renderer,
	}
}

func (h *WorkerHandler) Index(w http.ResponseWriter, r *http.Request) {
	filterJenis := r.URL.Query().Get("jenis")
	filterStatus := r.URL.Query().Get("status")

	var filterAktif *bool
	if filterStatus == "aktif" {
		t := true
		filterAktif = &t
	} else if filterStatus == "nonaktif" {
		f := false
		filterAktif = &f
	}

	workers, err := h.workerService.GetAllWorkers(r.Context(), filterJenis, filterAktif)
	if err != nil {
		http.Error(w, "Gagal mengambil data pekerja: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.renderer.Render(w, r, "pekerja_list.html", map[string]any{
		"Title":        "Daftar Pekerja",
		"ActiveMenu":   "pekerja",
		"Workers":      workers,
		"FilterJenis":  filterJenis,
		"FilterStatus": filterStatus,
	})
}

func (h *WorkerHandler) CreateForm(w http.ResponseWriter, r *http.Request) {
	var shifts []domain.Shift
	if h.settingService != nil {
		shifts, _ = h.settingService.GetAllShifts(r.Context())
	}
	if len(shifts) == 0 {
		shifts = []domain.Shift{
			{ID: 1, Nama: "Pagi", JamMulai: "07:00:00", JamSelesai: "15:00:00"},
			{ID: 2, Nama: "Siang", JamMulai: "15:00:00", JamSelesai: "23:00:00"},
		}
	}
	h.renderer.Render(w, r, "pekerja_form.html", map[string]any{
		"Title":      "Tambah Pekerja Baru",
		"ActiveMenu": "pekerja",
		"IsEdit":     false,
		"Shifts":     shifts,
		"Today":      time.Now().Format("2006-01-02"),
	})
}

func (h *WorkerHandler) CreateSubmit(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	kode := strings.TrimSpace(r.FormValue("kode"))
	nama := strings.TrimSpace(r.FormValue("nama"))
	jenis := domain.JenisPekerja(r.FormValue("jenis"))
	shiftIDStr := r.FormValue("shift_id")
	shiftID, _ := strconv.Atoi(shiftIDStr)
	if shiftID <= 0 {
		shiftID = 1 // Default Shift Pagi
	}
	tglMulaiStr := r.FormValue("tgl_mulai")
	tglBerhentiStr := r.FormValue("tgl_berhenti")
	upahHarianStr := r.FormValue("upah_harian")
	gajiBulananStr := r.FormValue("gaji_bulanan")
	alasanUpah := r.FormValue("alasan_upah")

	tglMulai, err := time.Parse("2006-01-02", tglMulaiStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Format tanggal mulai tidak valid")
		http.Redirect(w, r, "/pekerja/tambah", http.StatusSeeOther)
		return
	}

	var tglBerhenti *time.Time
	if tglBerhentiStr != "" {
		tb, err := time.Parse("2006-01-02", tglBerhentiStr)
		if err == nil {
			tglBerhenti = &tb
		}
	}

	upahHarian, err := decimal.NewFromString(upahHarianStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Nilai upah harian tidak valid")
		http.Redirect(w, r, "/pekerja/tambah", http.StatusSeeOther)
		return
	}

	var gajiBulanan *decimal.Decimal
	if jenis == domain.JenisBulanan && gajiBulananStr != "" {
		gb, err := decimal.NewFromString(gajiBulananStr)
		if err == nil {
			gajiBulanan = &gb
		}
	}

	p := &domain.Pekerja{
		Kode:        kode,
		Nama:        nama,
		Jenis:       jenis,
		TglMulai:    tglMulai,
		TglBerhenti: tglBerhenti,
		Aktif:       true,
	}

	err = h.workerService.CreateWorker(r.Context(), actorID, p, upahHarian, gajiBulanan, alasanUpah)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal menambah pekerja: "+err.Error())
		http.Redirect(w, r, "/pekerja/tambah", http.StatusSeeOther)
		return
	}

	// Inisialisasi jadwal shift awal pekerja:
	// - Harian: dialokasikan untuk 2 minggu (minggu mulai kerja dan minggu berikutnya)
	// - Bulanan: dialokasikan untuk 35 hari kerja ke depan
	if h.scheduleService != nil {
		var initSchedules []domain.JadwalShift
		if p.Jenis == domain.JenisBulanan {
			for i := 0; i < 35; i++ {
				tgl := p.TglMulai.AddDate(0, 0, i)
				if tgl.Weekday() != time.Sunday {
					initSchedules = append(initSchedules, domain.JadwalShift{
						PekerjaID: p.ID,
						Tanggal:   tgl,
						ShiftID:   shiftID,
					})
				}
			}
		} else {
			monday := service.GetMondayOfWeek(p.TglMulai)
			for i := 0; i < 14; i++ {
				tgl := monday.AddDate(0, 0, i)
				if tgl.Weekday() != time.Sunday {
					initSchedules = append(initSchedules, domain.JadwalShift{
						PekerjaID: p.ID,
						Tanggal:   tgl,
						ShiftID:   shiftID,
					})
				}
			}
		}
		_ = h.scheduleService.SaveWeeklySchedule(r.Context(), actorID, initSchedules)
	}

	h.sm.SetFlashSuccess(sess, fmt.Sprintf("Pekerja %s (%s) berhasil ditambahkan", p.Nama, p.Kode))
	http.Redirect(w, r, "/pekerja", http.StatusSeeOther)
}

func (h *WorkerHandler) Detail(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	p, err := h.workerService.GetWorkerByID(r.Context(), id)
	if err != nil {
		http.Error(w, "Pekerja tidak ditemukan: "+err.Error(), http.StatusNotFound)
		return
	}

	wageHistory, err := h.workerService.GetWageHistory(r.Context(), id)
	if err != nil {
		http.Error(w, "Gagal memuat riwayat upah: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.renderer.Render(w, r, "pekerja_detail.html", map[string]any{
		"Title":       "Detail Pekerja - " + p.Nama,
		"ActiveMenu":  "pekerja",
		"Worker":      p,
		"WageHistory": wageHistory,
		"Today":       time.Now().Format("2006-01-02"),
	})
}

func (h *WorkerHandler) UpdateForm(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	p, err := h.workerService.GetWorkerByID(r.Context(), id)
	if err != nil {
		http.Error(w, "Pekerja tidak ditemukan: "+err.Error(), http.StatusNotFound)
		return
	}

	h.renderer.Render(w, r, "pekerja_form.html", map[string]any{
		"Title":      "Ubah Data Pekerja - " + p.Nama,
		"ActiveMenu": "pekerja",
		"IsEdit":     true,
		"Worker":     p,
	})
}

func (h *WorkerHandler) UpdateSubmit(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	nama := strings.TrimSpace(r.FormValue("nama"))
	jenis := domain.JenisPekerja(r.FormValue("jenis"))
	tglMulaiStr := r.FormValue("tgl_mulai")
	tglBerhentiStr := r.FormValue("tgl_berhenti")
	aktif := r.FormValue("aktif") == "1"

	tglMulai, err := time.Parse("2006-01-02", tglMulaiStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Format tanggal mulai tidak valid")
		http.Redirect(w, r, fmt.Sprintf("/pekerja/ubah?id=%d", id), http.StatusSeeOther)
		return
	}

	var tglBerhenti *time.Time
	if tglBerhentiStr != "" {
		tb, err := time.Parse("2006-01-02", tglBerhentiStr)
		if err == nil {
			tglBerhenti = &tb
		}
	}

	p := &domain.Pekerja{
		ID:          id,
		Nama:        nama,
		Jenis:       jenis,
		TglMulai:    tglMulai,
		TglBerhenti: tglBerhenti,
		Aktif:       aktif,
	}

	err = h.workerService.UpdateWorker(r.Context(), actorID, p)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal memperbarui data: "+err.Error())
		http.Redirect(w, r, fmt.Sprintf("/pekerja/ubah?id=%d", id), http.StatusSeeOther)
		return
	}

	h.sm.SetFlashSuccess(sess, "Data pekerja berhasil diperbarui")
	http.Redirect(w, r, fmt.Sprintf("/pekerja/detail?id=%d", id), http.StatusSeeOther)
}

func (h *WorkerHandler) AddWageSubmit(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	actorID := sess.UserID

	pekerjaIDStr := r.FormValue("pekerja_id")
	pekerjaID, err := strconv.Atoi(pekerjaIDStr)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	berlakuMulaiStr := r.FormValue("berlaku_mulai")
	upahHarianStr := r.FormValue("upah_harian")
	gajiBulananStr := r.FormValue("gaji_bulanan")
	alasan := r.FormValue("alasan")

	berlakuMulai, err := time.Parse("2006-01-02", berlakuMulaiStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Tanggal berlaku tidak valid")
		http.Redirect(w, r, fmt.Sprintf("/pekerja/detail?id=%d", pekerjaID), http.StatusSeeOther)
		return
	}

	upahHarian, err := decimal.NewFromString(upahHarianStr)
	if err != nil {
		h.sm.SetFlashError(sess, "Upah harian tidak valid")
		http.Redirect(w, r, fmt.Sprintf("/pekerja/detail?id=%d", pekerjaID), http.StatusSeeOther)
		return
	}

	var gajiBulanan *decimal.Decimal
	if gajiBulananStr != "" {
		gb, err := decimal.NewFromString(gajiBulananStr)
		if err == nil {
			gajiBulanan = &gb
		}
	}

	err = h.workerService.AddWageHistory(r.Context(), actorID, pekerjaID, berlakuMulai, upahHarian, gajiBulanan, alasan)
	if err != nil {
		h.sm.SetFlashError(sess, "Gagal menambah upah baru: "+err.Error())
		http.Redirect(w, r, fmt.Sprintf("/pekerja/detail?id=%d", pekerjaID), http.StatusSeeOther)
		return
	}

	h.sm.SetFlashSuccess(sess, "Riwayat upah baru berhasil ditambahkan")
	http.Redirect(w, r, fmt.Sprintf("/pekerja/detail?id=%d", pekerjaID), http.StatusSeeOther)
}
