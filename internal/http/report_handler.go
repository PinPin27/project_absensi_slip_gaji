package http

import (
	"fmt"
	"net/http"
	"strconv"

	"project_absensi_slip_gaji/internal/service"
)

type ReportHandler struct {
	reportService *service.ReportService
	sm            *SessionManager
	renderer      *TemplateRenderer
}

func NewReportHandler(
	reportService *service.ReportService,
	sm *SessionManager,
	renderer *TemplateRenderer,
) *ReportHandler {
	return &ReportHandler{
		reportService: reportService,
		sm:            sm,
		renderer:      renderer,
	}
}

// SlipIndex menampilkan daftar slip gaji untuk periode yang dipilih (ADMIN & PEMILIK)
func (h *ReportHandler) SlipIndex(w http.ResponseWriter, r *http.Request) {
	periods, err := h.reportService.GetAvailablePeriods(r.Context())
	if err != nil {
		http.Error(w, "Gagal memuat periode: "+err.Error(), http.StatusInternalServerError)
		return
	}

	selectedPeriodID := 0
	if pIDStr := r.URL.Query().Get("periode_id"); pIDStr != "" {
		selectedPeriodID, _ = strconv.Atoi(pIDStr)
	} else if len(periods) > 0 {
		selectedPeriodID = periods[0].ID
	}

	var slips any
	if selectedPeriodID > 0 {
		sList, err := h.reportService.GetAllSlipsForPeriod(r.Context(), selectedPeriodID)
		if err == nil {
			slips = sList
		}
	}

	h.renderer.Render(w, r, "slip_list.html", map[string]any{
		"Title":            "Slip Gaji",
		"ActiveMenu":       "slip",
		"Periods":          periods,
		"SelectedPeriodID": selectedPeriodID,
		"Slips":            slips,
	})
}

// SlipDetail menampilkan tampilan layar satu slip gaji pekerja
func (h *ReportHandler) SlipDetail(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("hasil_gaji_id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "ID hasil gaji tidak valid", http.StatusBadRequest)
		return
	}

	slip, err := h.reportService.GetSlipByID(r.Context(), id)
	if err != nil {
		http.Error(w, "Gagal memuat data slip gaji: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.renderer.Render(w, r, "slip_detail.html", map[string]any{
		"Title":      fmt.Sprintf("Slip Gaji - %s (%s)", slip.Pekerja.Nama, slip.Pekerja.Kode),
		"ActiveMenu": "slip",
		"Slip":       slip,
	})
}

// SlipPDF menghasilkan file PDF untuk diunduh / dibuka di browser
func (h *ReportHandler) SlipPDF(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("hasil_gaji_id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "ID hasil gaji tidak valid", http.StatusBadRequest)
		return
	}

	pdfBytes, data, err := h.reportService.GenerateSlipPDF(r.Context(), id)
	if err != nil {
		http.Error(w, "Gagal generate slip PDF: "+err.Error(), http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("slip_%s_%s.pdf", data.Pekerja.Kode, data.Periode.TglSelesai.Format("20060102"))
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(pdfBytes)))
	_, _ = w.Write(pdfBytes)
}

// SlipPrintAll menampilkan semua slip gaji dalam satu periode untuk dicetak (CSS print, satu slip per halaman)
func (h *ReportHandler) SlipPrintAll(w http.ResponseWriter, r *http.Request) {
	pIDStr := r.URL.Query().Get("periode_id")
	periodID, err := strconv.Atoi(pIDStr)
	if err != nil {
		http.Error(w, "ID periode tidak valid", http.StatusBadRequest)
		return
	}

	slips, err := h.reportService.GetAllSlipsForPeriod(r.Context(), periodID)
	if err != nil {
		http.Error(w, "Gagal memuat slip gaji: "+err.Error(), http.StatusInternalServerError)
		return
	}

	h.renderer.RenderPlain(w, r, "slip_cetak_semua.html", map[string]any{
		"Title":      "Cetak Semua Slip Gaji",
		"ActiveMenu": "slip",
		"PeriodID":   periodID,
		"Slips":      slips,
	})
}

// RekapIndex menampilkan rekapitulasi biaya gaji dan lembur periode di layar (ADMIN & PEMILIK)
func (h *ReportHandler) RekapIndex(w http.ResponseWriter, r *http.Request) {
	periods, err := h.reportService.GetAvailablePeriods(r.Context())
	if err != nil {
		http.Error(w, "Gagal memuat periode: "+err.Error(), http.StatusInternalServerError)
		return
	}

	selectedPeriodID := 0
	if pIDStr := r.URL.Query().Get("periode_id"); pIDStr != "" {
		selectedPeriodID, _ = strconv.Atoi(pIDStr)
	} else if len(periods) > 0 {
		selectedPeriodID = periods[0].ID
	}

	var rekap any
	if selectedPeriodID > 0 {
		rData, err := h.reportService.GetRekapPeriode(r.Context(), selectedPeriodID)
		if err == nil {
			rekap = rData
		}
	}

	h.renderer.Render(w, r, "rekap.html", map[string]any{
		"Title":            "Rekapitulasi Biaya Gaji & Lembur",
		"ActiveMenu":       "rekap",
		"Periods":          periods,
		"SelectedPeriodID": selectedPeriodID,
		"Rekap":            rekap,
	})
}

// RekapPDF mengekspor rekapitulasi biaya gaji periode ke PDF
func (h *ReportHandler) RekapPDF(w http.ResponseWriter, r *http.Request) {
	pIDStr := r.URL.Query().Get("periode_id")
	periodID, err := strconv.Atoi(pIDStr)
	if err != nil {
		http.Error(w, "ID periode tidak valid", http.StatusBadRequest)
		return
	}

	pdfBytes, data, err := h.reportService.GenerateRekapPDF(r.Context(), periodID)
	if err != nil {
		http.Error(w, "Gagal generate rekap PDF: "+err.Error(), http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("rekap_gaji_%s_%s.pdf", data.Periode.Jenis, data.Periode.TglSelesai.Format("20060102"))
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(pdfBytes)))
	_, _ = w.Write(pdfBytes)
}
