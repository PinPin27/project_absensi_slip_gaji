package http

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"project_absensi_slip_gaji/internal/format"
	"project_absensi_slip_gaji/internal/service"

	"github.com/shopspring/decimal"
)

// HANDLER KASBON: PENERIMA PERMINTAAN DARI BROWSER.
type CashAdvanceHandler struct {
	cashService   *service.CashAdvanceService
	workerService *service.WorkerService
	sm            *SessionManager
	renderer      *TemplateRenderer
}

// MEMBUAT HANDLER KASBON.
func NewCashAdvanceHandler(cashService *service.CashAdvanceService, workerService *service.WorkerService, sm *SessionManager, renderer *TemplateRenderer) *CashAdvanceHandler {
	return &CashAdvanceHandler{cashService: cashService, workerService: workerService, sm: sm, renderer: renderer}
}

// HALAMAN DAFTAR KASBON.
func (h *CashAdvanceHandler) Index(w http.ResponseWriter, r *http.Request) {
	kasbon, err := h.cashService.GetAllKasbon(r.Context())
	if err != nil {
		http.Error(w, "Gagal memuat data kasbon: "+err.Error(), http.StatusInternalServerError)
		return
	}
	h.renderer.Render(w, r, "kasbon_list.html", map[string]any{"Title": "Daftar Kasbon", "ActiveMenu": "kasbon", "Kasbon": kasbon})
}

// HALAMAN FORM TAMBAH KASBON.
func (h *CashAdvanceHandler) CreateForm(w http.ResponseWriter, r *http.Request) {
	aktif := true
	workers, err := h.workerService.GetAllWorkers(r.Context(), "", &aktif)
	if err != nil {
		http.Error(w, "Gagal memuat daftar pekerja: "+err.Error(), http.StatusInternalServerError)
		return
	}
	h.renderer.Render(w, r, "kasbon_form.html", map[string]any{"Title": "Catat Kasbon", "ActiveMenu": "kasbon", "Workers": workers})
}

// PROSES SIMPAN KASBON DARI FORM.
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

// HALAMAN RIWAYAT KASBON 1 PEKERJA.
func (h *CashAdvanceHandler) Detail(w http.ResponseWriter, r *http.Request) {
	workerID, _ := strconv.Atoi(r.URL.Query().Get("pekerja_id"))
	history, err := h.cashService.GetWorkerHistory(r.Context(), workerID)
	if err != nil {
		http.Error(w, "Gagal memuat riwayat kasbon: "+err.Error(), http.StatusInternalServerError)
		return
	}
	h.renderer.Render(w, r, "kasbon_detail.html", map[string]any{"Title": "Riwayat Kasbon", "ActiveMenu": "kasbon", "Kasbon": history})
}
