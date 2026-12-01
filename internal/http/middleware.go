package http

import (
	"net/http"

	"project_absensi_slip_gaji/internal/domain"
)

type Middleware struct {
	sm       *SessionManager
	renderer *TemplateRenderer
}

func NewMiddleware(sm *SessionManager, renderer *TemplateRenderer) *Middleware {
	return &Middleware{
		sm:       sm,
		renderer: renderer,
	}
}

// SessionMiddleware memuat sesi dari cookie ke context request
func (m *Middleware) SessionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess := m.sm.GetSession(r)
		if sess == nil {
			// Buat sesi anonim untuk memfasilitasi CSRF token pada halaman publik seperti login
			sess = m.sm.CreateAnonymousSession(w)
		}
		ctx := SetSessionInContext(r.Context(), sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// CSRFMiddleware memvalidasi token CSRF pada request POST/PUT/DELETE
func (m *Middleware) CSRFMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete {
			sess := GetSessionFromContext(r.Context())
			submittedToken := r.FormValue("csrf_token")
			if submittedToken == "" {
				submittedToken = r.Header.Get("X-CSRF-Token")
			}

			if sess == nil || submittedToken == "" || submittedToken != sess.CSRFToken {
				http.Error(w, "Token CSRF tidak valid atau kadaluarsa. Silakan muat ulang halaman.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAuth memastikan pengguna sudah login
func (m *Middleware) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := GetSessionFromContext(r.Context())
		if sess == nil || sess.UserID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

// RequireRole membatasi hak akses halaman berdasarkan peran pengguna (ADMIN / PEMILIK).
// Jika peran tidak sesuai, menampilkan halaman 403 Forbidden.
func (m *Middleware) RequireRole(roles []domain.Peran, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := GetSessionFromContext(r.Context())
		if sess == nil || sess.UserID == 0 {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		allowed := false
		for _, role := range roles {
			if sess.Peran == role {
				allowed = true
				break
			}
		}

		if !allowed {
			w.WriteHeader(http.StatusForbidden)
			m.renderer.Render(w, r, "403.html", map[string]any{
				"Title": "Akses Ditolak",
			})
			return
		}

		next(w, r)
	}
}
