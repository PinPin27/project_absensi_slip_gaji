package http

import (
    "fmt"
    "net/http"
    "strconv"
    "time"

    "project_absensi_slip_gaji/internal/service"
)

type PeriodHandler struct {
    periodService *service.PeriodService
    sm            *SessionManager
    renderer      *TemplateRenderer
}

func NewPeriodHandler(periodService *service.PeriodService, sm *SessionManager, renderer *TemplateRenderer) *PeriodHandler {
    return &PeriodHandler{periodService: periodService, sm: sm, renderer: renderer}
}

// Index displays list of periods, optionally filtered by status
func (h *PeriodHandler) Index(w http.ResponseWriter, r *http.Request) {
    filter := r.URL.Query().Get("status")
    periods, err := h.periodService.GetAllPeriods(r.Context(), filter)
    if err != nil {
        http.Error(w, "Gagal memuat periode: "+err.Error(), http.StatusInternalServerError)
        return
    }
    h.renderer.Render(w, r, "periode_list.html", map[string]any{"Title": "Daftar Periode", "ActiveMenu": "periode", "Periode": periods, "FilterStatus": filter})
}

// CreateForm shows form to add a new period
func (h *PeriodHandler) CreateForm(w http.ResponseWriter, r *http.Request) {
    h.renderer.Render(w, r, "periode_form.html", map[string]any{"Title": "Tambah Periode", "ActiveMenu": "periode"})
}

// CreateSubmit handles posting a new period
func (h *PeriodHandler) CreateSubmit(w http.ResponseWriter, r *http.Request) {
    sess := GetSessionFromContext(r.Context())
    if err := r.ParseForm(); err != nil {
        h.sm.SetFlashError(sess, "Gagal membaca form periode")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    jenis := r.FormValue("jenis")
    mulaiStr := r.FormValue("tgl_mulai")
    selesaiStr := r.FormValue("tgl_selesai")
    mulai, err1 := time.Parse("2006-01-02", mulaiStr)
    selesai, err2 := time.Parse("2006-01-02", selesaiStr)
    if err1 != nil || err2 != nil {
        h.sm.SetFlashError(sess, "Tanggal tidak valid")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    actorID := sess.UserID
    if err := h.periodService.CreatePeriod(r.Context(), actorID, jenis, mulai, selesai); err != nil {
        h.sm.SetFlashError(sess, err.Error())
    } else {
        h.sm.SetFlashSuccess(sess, fmt.Sprintf("Periode %s (%s s/d %s) berhasil dibuat", jenis, mulaiStr, selesaiStr))
    }
    http.Redirect(w, r, "/periode", http.StatusSeeOther)
}

// Preview shows payroll preview for a period (GET /periode/pratinjau?id=...)
func (h *PeriodHandler) Preview(w http.ResponseWriter, r *http.Request) {
    idStr := r.URL.Query().Get("id")
    id, err := strconv.Atoi(idStr)
    if err != nil {
        http.Error(w, "ID periode tidak valid", http.StatusBadRequest)
        return
    }
    preview, err := h.periodService.GetPeriodPreview(r.Context(), id)
    if err != nil {
        http.Error(w, "Gagal memuat pratinjau: "+err.Error(), http.StatusInternalServerError)
        return
    }
    h.renderer.Render(w, r, "periode_pratinjau.html", map[string]any{"Title": "Pratinjau Periode", "ActiveMenu": "periode", "Preview": preview})
}

// Calculate handles POST /periode/hitung with period_id and optional confirm flag
func (h *PeriodHandler) Calculate(w http.ResponseWriter, r *http.Request) {
    sess := GetSessionFromContext(r.Context())
    if err := r.ParseForm(); err != nil {
        h.sm.SetFlashError(sess, "Gagal membaca form hitung")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    idStr := r.FormValue("periode_id")
    id, err := strconv.Atoi(idStr)
    if err != nil {
        h.sm.SetFlashError(sess, "ID periode tidak valid")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    confirm := r.FormValue("confirm") == "1"
    actorID := sess.UserID
    if err := h.periodService.CalculatePayroll(r.Context(), actorID, id, confirm); err != nil {
        h.sm.SetFlashError(sess, err.Error())
    } else {
        h.sm.SetFlashSuccess(sess, "Perhitungan gaji periode selesai")
    }
    http.Redirect(w, r, "/periode", http.StatusSeeOther)
}

// SubmitForClosure handles POST /periode/ajukan (hanya ADMIN)
func (h *PeriodHandler) SubmitForClosure(w http.ResponseWriter, r *http.Request) {
    sess := GetSessionFromContext(r.Context())
    if err := r.ParseForm(); err != nil {
        h.sm.SetFlashError(sess, "Gagal membaca form pengajuan penutupan")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    idStr := r.FormValue("periode_id")
    id, err := strconv.Atoi(idStr)
    if err != nil {
        h.sm.SetFlashError(sess, "ID periode tidak valid")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    actorID := sess.UserID
    if err := h.periodService.AjukanTutup(r.Context(), actorID, id); err != nil {
        h.sm.SetFlashError(sess, err.Error())
    } else {
        h.sm.SetFlashSuccess(sess, fmt.Sprintf("Periode #%d berhasil diajukan untuk disetujui Pemilik", id))
    }
    http.Redirect(w, r, fmt.Sprintf("/periode/pratinjau?id=%d", id), http.StatusSeeOther)
}

// ConfirmClosureForm shows confirmation page to PEMILIK before permanently closing a period
func (h *PeriodHandler) ConfirmClosureForm(w http.ResponseWriter, r *http.Request) {
    idStr := r.URL.Query().Get("id")
    id, err := strconv.Atoi(idStr)
    if err != nil {
        http.Error(w, "ID periode tidak valid", http.StatusBadRequest)
        return
    }
    preview, err := h.periodService.GetPeriodPreview(r.Context(), id)
    if err != nil {
        http.Error(w, "Gagal memuat data periode: "+err.Error(), http.StatusInternalServerError)
        return
    }
    if preview.Periode.Status != "CALCULATED" {
        sess := GetSessionFromContext(r.Context())
        h.sm.SetFlashError(sess, "Hanya periode berstatus CALCULATED yang dapat ditutup")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    h.renderer.Render(w, r, "periode_konfirmasi_tutup.html", map[string]any{
        "Title":      "Konfirmasi Penutupan Periode",
        "ActiveMenu": "periode",
        "Preview":    preview,
    })
}

// ApproveAndCloseSubmit handles POST /periode/setujui-tutup (hanya PEMILIK)
func (h *PeriodHandler) ApproveAndCloseSubmit(w http.ResponseWriter, r *http.Request) {
    sess := GetSessionFromContext(r.Context())
    if err := r.ParseForm(); err != nil {
        h.sm.SetFlashError(sess, "Gagal membaca form persetujuan tutup")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    idStr := r.FormValue("periode_id")
    id, err := strconv.Atoi(idStr)
    if err != nil {
        h.sm.SetFlashError(sess, "ID periode tidak valid")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    actorID := sess.UserID
    if err := h.periodService.SetujuiDanTutup(r.Context(), actorID, id); err != nil {
        h.sm.SetFlashError(sess, err.Error())
        http.Redirect(w, r, fmt.Sprintf("/periode/pratinjau?id=%d", id), http.StatusSeeOther)
        return
    }
    h.sm.SetFlashSuccess(sess, fmt.Sprintf("Periode #%d berhasil disetujui dan DITUTUP permanen", id))
    http.Redirect(w, r, "/periode", http.StatusSeeOther)
}

// Close handles POST /periode/tutup - legacy/redirect
func (h *PeriodHandler) Close(w http.ResponseWriter, r *http.Request) {
    sess := GetSessionFromContext(r.Context())
    if err := r.ParseForm(); err != nil {
        h.sm.SetFlashError(sess, "Gagal membaca form tutup")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    idStr := r.FormValue("periode_id")
    id, err := strconv.Atoi(idStr)
    if err != nil {
        h.sm.SetFlashError(sess, "ID periode tidak valid")
        http.Redirect(w, r, "/periode", http.StatusSeeOther)
        return
    }
    actorID := sess.UserID
    if err := h.periodService.SetujuiDanTutup(r.Context(), actorID, id); err != nil {
        h.sm.SetFlashError(sess, err.Error())
    } else {
        h.sm.SetFlashSuccess(sess, fmt.Sprintf("Periode #%d berhasil ditutup", id))
    }
    http.Redirect(w, r, "/periode", http.StatusSeeOther)
}
