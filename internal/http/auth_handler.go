package http

import (
	"errors"
	"net/http"

	"project_absensi_slip_gaji/internal/service"
)

type AuthHandler struct {
	authService *service.AuthService
	sm          *SessionManager
	renderer    *TemplateRenderer
}

func NewAuthHandler(authService *service.AuthService, sm *SessionManager, renderer *TemplateRenderer) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		sm:          sm,
		renderer:    renderer,
	}
}

func (h *AuthHandler) LoginForm(w http.ResponseWriter, r *http.Request) {
	sess := h.sm.GetSession(r)
	if sess != nil && sess.UserID > 0 {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}

	h.renderer.RenderPlain(w, r, "login.html", map[string]any{
		"Title": "Masuk ke Sistem",
	})
}

func (h *AuthHandler) LoginSubmit(w http.ResponseWriter, r *http.Request) {
	username := r.FormValue("username")
	password := r.FormValue("password")

	user, err := h.authService.Authenticate(r.Context(), username, password)
	if err != nil {
		sess := h.sm.GetSession(r)
		errMsg := "Terjadi kesalahan saat masuk"
		if errors.Is(err, service.ErrInvalidCredentials) {
			errMsg = "Nama pengguna atau kata sandi tidak valid"
		} else if errors.Is(err, service.ErrUserInactive) {
			errMsg = "Akun telah dinonaktifkan. Hubungi administrator."
		}

		if sess != nil {
			h.sm.SetFlashError(sess, errMsg)
		}

		h.renderer.RenderPlain(w, r, "login.html", map[string]any{
			"Title":    "Masuk ke Sistem",
			"Username": username,
		})
		return
	}

	// Login berhasil, buat sesi login baru
	sess := h.sm.CreateSession(w, user)
	h.sm.SetFlashSuccess(sess, "Selamat datang, "+user.Username)

	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	h.sm.DestroySession(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
