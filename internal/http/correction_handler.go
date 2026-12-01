package http

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/service"
)

type CorrectionHandler struct {
	correctionService *service.CorrectionService
	sm                *SessionManager
	renderer          *TemplateRenderer
}

func NewCorrectionHandler(
	correctionService *service.CorrectionService,
	sm *SessionManager,
	renderer *TemplateRenderer,
) *CorrectionHandler {
	return &CorrectionHandler{
		correctionService: correctionService,
		sm:                sm,
		renderer:          renderer,
	}
}

// Index menampilkan daftar riwayat koreksi gaji (ADMIN & PEMILIK)
func (h *CorrectionHandler) Index(w http.ResponseWriter, r *http.Request) {
	corrections, err := h.correctionService.GetAllCorrections(r.Context())
	if err != nil {
		http.Error(w, "Gagal memuat riwayat koreksi: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.renderer.Render(w, r, "koreksi_list.html", map[string]any{
		"Title":       "Riwayat Koreksi Gaji",
		"ActiveMenu":  "koreksi",
		"Corrections": corrections,
	})
}

// CreateForm menampilkan form tambah koreksi gaji Cara A (MANUAL, hanya ADMIN)
func (h *CorrectionHandler) CreateForm(w http.ResponseWriter, r *http.Request) {
	workers, closedPeriods, err := h.correctionService.GetFormData(r.Context())
	if err != nil {
		sess := GetSessionFromContext(r.Context())
		h.sm.SetFlashError(sess, "Gagal memuat data form koreksi: "+err.Error())
		http.Redirect(w, r, "/koreksi", http.StatusSeeOther)
		return
	}

	h.renderer.Render(w, r, "koreksi_form.html", map[string]any{
		"Title":         "Tambah Koreksi Gaji (Manual)",
		"ActiveMenu":    "koreksi",
		"Workers":       workers,
		"ClosedPeriods": closedPeriods,
	})
}

// CreateSubmit memproses simpan koreksi manual baru (hanya ADMIN)
func (h *CorrectionHandler) CreateSubmit(w http.ResponseWriter, r *http.Request) {
	sess := GetSessionFromContext(r.Context())
	if err := r.ParseForm(); err != nil {
		h.sm.SetFlashError(sess, "Gagal membaca form input koreksi")
		http.Redirect(w, r, "/koreksi", http.StatusSeeOther)
		return
	}

	pekerjaID, err1 := strconv.Atoi(r.FormValue("pekerja_id"))
	periodeAsalID, err2 := strconv.Atoi(r.FormValue("periode_asal_id"))
	selisihStr := strings.TrimSpace(r.FormValue("selisih"))
	// Hapus titik pemisah ribuan jika ada format angka lokal
	selisihClean := strings.ReplaceAll(selisihStr, ".", "")
	selisihClean = strings.ReplaceAll(selisihClean, ",", ".")
	selisih, err3 := decimal.NewFromString(selisihClean)
	alasan := strings.TrimSpace(r.FormValue("alasan"))

	if err1 != nil || err2 != nil || err3 != nil {
		h.sm.SetFlashError(sess, "Data formulir koreksi tidak valid. Pastikan nominal terisi dengan benar.")
		http.Redirect(w, r, "/koreksi/tambah", http.StatusSeeOther)
		return
	}

	actorID := sess.UserID
	if err := h.correctionService.CreateManualCorrection(r.Context(), actorID, pekerjaID, periodeAsalID, selisih, alasan); err != nil {
		h.sm.SetFlashError(sess, err.Error())
		http.Redirect(w, r, "/koreksi/tambah", http.StatusSeeOther)
		return
	}

	h.sm.SetFlashSuccess(sess, fmt.Sprintf("Koreksi manual berhasil disimpan dan dialokasikan ke periode terbuka berikutnya"))
	http.Redirect(w, r, "/koreksi", http.StatusSeeOther)
}

