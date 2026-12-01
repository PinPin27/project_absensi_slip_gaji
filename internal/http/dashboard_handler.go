package http

import (
	"net/http"

	"project_absensi_slip_gaji/internal/repository"
)

type DashboardHandler struct {
	dashboardRepo *repository.DashboardRepository
	renderer      *TemplateRenderer
}

func NewDashboardHandler(dashboardRepo *repository.DashboardRepository, renderer *TemplateRenderer) *DashboardHandler {
	return &DashboardHandler{
		dashboardRepo: dashboardRepo,
		renderer:      renderer,
	}
}

func (h *DashboardHandler) Index(w http.ResponseWriter, r *http.Request) {
	stats, err := h.dashboardRepo.GetStats(r.Context())
	if err != nil {
		http.Error(w, "Gagal mengambil data dasbor: "+err.Error(), http.StatusInternalServerError)
		return
	}

	data := map[string]any{
		"Title":                    "Dasbor",
		"ActiveMenu":               "dashboard",
		"ActivePeriods":            stats.ActivePeriods,
		"ActivePeriodName":         stats.ActivePeriodName,
		"ActivePeriodStatus":       stats.ActivePeriodStatus,
		"TotalActiveWorkers":       stats.TotalActiveWorkers,
		"MissingAttendanceCount":   stats.MissingAttendanceCount,
		"AnomalousAttendanceCount": stats.AnomalousAttendanceCount,
		"PendingPeriods":           stats.PendingPeriods,
		"PendingApprovalCount":     stats.PendingApprovalCount,
		"LastClosedTotal":          stats.LastClosedTotal,
		"LastClosedOvertime":       stats.LastClosedOvertime,
	}

	h.renderer.Render(w, r, "dashboard.html", data)
}
