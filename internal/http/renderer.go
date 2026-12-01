package http

import (
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"time"

	"github.com/shopspring/decimal"
	"project_absensi_slip_gaji/internal/domain"
	"project_absensi_slip_gaji/internal/format"
)

type TemplateRenderer struct {
	templatesDir string
	sm           *SessionManager
	funcMap      template.FuncMap
}

func NewTemplateRenderer(templatesDir string, sm *SessionManager) *TemplateRenderer {
	fm := template.FuncMap{
		"rupiah":        format.RupiahAny,
		"tanggal":       format.Tanggal,
		"tanggalID":     format.TanggalID,
		"dateTimeID":    format.DateTimeID,
		"formatJam":     format.FormatJam,
		"formatDTLocal": format.FormatDTLocal,
		"isAdmin": func(role any) bool {
			if r, ok := role.(domain.Peran); ok {
				return r == domain.PeranAdmin
			}
			if s, ok := role.(string); ok {
				return s == string(domain.PeranAdmin)
			}
			return false
		},
		"isPemilik": func(role any) bool {
			if r, ok := role.(domain.Peran); ok {
				return r == domain.PeranPemilik
			}
			if s, ok := role.(string); ok {
				return s == string(domain.PeranPemilik)
			}
			return false
		},
		"formatDate": func(t time.Time) string {
			return t.Format("02/01/2006")
		},
		"add": func(a, b int) int {
			return a + b
		},
		"today": func() string {
			return time.Now().Format("2006-01-02")
		},
		"derefTime": func(t *time.Time) time.Time {
			if t == nil {
				return time.Time{}
			}
			return *t
		},
		"derefDecimal": func(d *decimal.Decimal) decimal.Decimal {
			if d == nil {
				return decimal.Zero
			}
			return *d
		},
		"addDecimal": func(a, b decimal.Decimal) decimal.Decimal {
			return a.Add(b)
		},
		"totalPotongan": func(pt, pa, pk decimal.Decimal) decimal.Decimal {
			return pt.Add(pa).Add(pk)
		},
		"menitKeJam": func(menit int) string {
			if menit <= 0 {
				return "0"
			}
			jam := float64(menit) / 60.0
			if jam == float64(int(jam)) {
				return fmt.Sprintf("%d", int(jam))
			}
			return fmt.Sprintf("%.1f", jam)
		},
	}

	return &TemplateRenderer{
		templatesDir: templatesDir,
		sm:           sm,
		funcMap:      fm,
	}
}

func (tr *TemplateRenderer) Render(w http.ResponseWriter, r *http.Request, pageTemplate string, data map[string]any) {
	if data == nil {
		data = make(map[string]any)
	}

	sess := GetSessionFromContext(r.Context())
	if sess != nil {
		data["CSRFToken"] = sess.CSRFToken
		data["UserLoggedIn"] = sess.UserID > 0
		data["CurrentUsername"] = sess.Username
		data["CurrentRole"] = sess.Peran

		success, flashErr, warning := tr.sm.PopFlash(sess)
		if success != "" {
			data["FlashSuccess"] = success
		}
		if flashErr != "" {
			data["FlashError"] = flashErr
		}
		if warning != "" {
			data["FlashWarning"] = warning
		}
	}

	layoutFile := filepath.Join(tr.templatesDir, "layout.html")
	pageFile := filepath.Join(tr.templatesDir, pageTemplate)

	tmpl, err := template.New(filepath.Base(layoutFile)).Funcs(tr.funcMap).ParseFiles(layoutFile, pageFile)
	if err != nil {
		http.Error(w, fmt.Sprintf("Gagal memuat template: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	err = tmpl.Execute(w, data)
	if err != nil {
		http.Error(w, fmt.Sprintf("Gagal merender template: %v", err), http.StatusInternalServerError)
	}
}

func (tr *TemplateRenderer) RenderPlain(w http.ResponseWriter, r *http.Request, pageTemplate string, data map[string]any) {
	if data == nil {
		data = make(map[string]any)
	}

	sess := GetSessionFromContext(r.Context())
	if sess != nil {
		data["CSRFToken"] = sess.CSRFToken
		data["UserLoggedIn"] = sess.UserID > 0
		data["CurrentUsername"] = sess.Username
		data["CurrentRole"] = sess.Peran

		success, flashErr, warning := tr.sm.PopFlash(sess)
		if success != "" {
			data["FlashSuccess"] = success
		}
		if flashErr != "" {
			data["FlashError"] = flashErr
		}
		if warning != "" {
			data["FlashWarning"] = warning
		}
	}

	pageFile := filepath.Join(tr.templatesDir, pageTemplate)
	tmpl, err := template.New(filepath.Base(pageFile)).Funcs(tr.funcMap).ParseFiles(pageFile)
	if err != nil {
		http.Error(w, fmt.Sprintf("Gagal memuat template: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	err = tmpl.Execute(w, data)
	if err != nil {
		http.Error(w, fmt.Sprintf("Gagal merender template: %v", err), http.StatusInternalServerError)
	}
}
