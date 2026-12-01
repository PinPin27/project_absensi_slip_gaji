package http

import (
    "fmt"
    "net/http"
    "strconv"
    "time"

    "github.com/shopspring/decimal"
    "project_absensi_slip_gaji/internal/format"
    "project_absensi_slip_gaji/internal/service"
)

type CashAdvanceHandler struct {
    cashService   *service.CashAdvanceService
    workerService *service.WorkerService
    sm            *SessionManager
    renderer      *TemplateRenderer
}

func NewCashAdvanceHandler(cashService *service.CashAdvanceService, workerService *service.WorkerService, sm *SessionManager, renderer *TemplateRenderer) *CashAdvanceHandler {
    return &CashAdvanceHandler{cashService: cashService, workerService: workerService, sm: sm, renderer: renderer}
}

// Index displays list of all kasbon entries
func (h *CashAdvanceHandler) Index(w http.ResponseWriter, r *http.Request) {
    kasbon, err := h.cashService.GetAllKasbon(r.Context())
    if err != nil {
        http.Error(w, "Gagal memuat data kasbon: "+err.Error(), http.StatusInternalServerError)
        return
    }
    h.renderer.Render(w, r, "kasbon_list.html", map[string]any{"Title": "Daftar Kasbon", "ActiveMenu": "kasbon", "Kasbon": kasbon})
}

// CreateForm shows form to record a new kasbon
func (h *CashAdvanceHandler) CreateForm(w http.ResponseWriter, r *http.Request) {
    aktif := true
    workers, err := h.workerService.GetAllWorkers(r.Context(), "", &aktif)
    if err != nil {
        http.Error(w, "Gagal memuat daftar pekerja: "+err.Error(), http.StatusInternalServerError)
        return
    }
    h.renderer.Render(w, r, "kasbon_form.html", map[string]any{"Title": "Catat Kasbon", "ActiveMenu": "kasbon", "Workers": workers})
}

// CreateSubmit processes the new kasbon submission
func (h *CashAdvanceHandler) CreateSubmit(w http.ResponseWriter, r *http.Request) {
    sess := GetSessionFromContext(r.Context())
    if err := r.ParseForm(); err != nil {
        h.sm.SetFlashError(sess, "Gagal membaca form")
        http.Redirect(w, r, "/kasbon", http.StatusSeeOther)
        return
    }
    workerID, _ := strconv.Atoi(r.FormValue("pekerja_id"))
    tanggalStr := r.FormValue("tanggal")
    tanggal, err := time.Parse("2006-01-02", tanggalStr)
    if err != nil {
        h.sm.SetFlashError(sess, "Tanggal tidak valid")
        http.Redirect(w, r, "/kasbon", http.StatusSeeOther)
        return
    }
    jumlah, err := decimal.NewFromString(r.FormValue("jumlah"))
    if err != nil {
        h.sm.SetFlashError(sess, "Jumlah tidak valid")
        http.Redirect(w, r, "/kasbon", http.StatusSeeOther)
        return
    }
    keterangan := r.FormValue("keterangan")
    actorID := sess.UserID
    if err := h.cashService.RecordKasbon(r.Context(), actorID, workerID, tanggal, jumlah, keterangan); err != nil {
        h.sm.SetFlashError(sess, err.Error())
    } else {
        h.sm.SetFlashSuccess(sess, fmt.Sprintf("Kasbon %s berhasil dicatat", format.Rupiah(jumlah)))
    }
    http.Redirect(w, r, "/kasbon", http.StatusSeeOther)
}

// Detail shows kasbon history for a specific worker
func (h *CashAdvanceHandler) Detail(w http.ResponseWriter, r *http.Request) {
    workerID, _ := strconv.Atoi(r.URL.Query().Get("pekerja_id"))
    history, err := h.cashService.GetWorkerHistory(r.Context(), workerID)
    if err != nil {
        http.Error(w, "Gagal memuat riwayat kasbon: "+err.Error(), http.StatusInternalServerError)
        return
    }
    h.renderer.Render(w, r, "kasbon_detail.html", map[string]any{"Title": "Riwayat Kasbon", "ActiveMenu": "kasbon", "Kasbon": history})
}
