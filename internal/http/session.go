package http

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"project_absensi_slip_gaji/internal/domain"
)

type contextKey string

const (
	sessionContextKey contextKey = "session_data"
	SessionCookieName            = "sid"
)

type SessionData struct {
	ID           string
	UserID       int
	Username     string
	Peran        domain.Peran
	CSRFToken    string
	CreatedAt    time.Time
	ExpiresAt    time.Time
	FlashSuccess string
	FlashError   string
	FlashWarning string
}

type SessionManager struct {
	mu       sync.RWMutex
	sessions map[string]*SessionData
}

func NewSessionManager() *SessionManager {
	sm := &SessionManager{
		sessions: make(map[string]*SessionData),
	}
	// Routine pembersihan sesi kadaluarsa
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		for range ticker.C {
			sm.cleanup()
		}
	}()
	return sm
}

func (sm *SessionManager) cleanup() {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	now := time.Now()
	for id, sess := range sm.sessions {
		if now.After(sess.ExpiresAt) {
			delete(sm.sessions, id)
		}
	}
}

func generateRandomToken(bytesLen int) string {
	b := make([]byte, bytesLen)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (sm *SessionManager) CreateSession(w http.ResponseWriter, user *domain.Pengguna) *SessionData {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	id := generateRandomToken(32)
	csrfToken := generateRandomToken(32)

	sess := &SessionData{
		ID:        id,
		UserID:    user.ID,
		Username:  user.Username,
		Peran:     user.Peran,
		CSRFToken: csrfToken,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}
	sm.sessions[id] = sess

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400,
	})

	return sess
}

func (sm *SessionManager) CreateAnonymousSession(w http.ResponseWriter) *SessionData {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	id := generateRandomToken(32)
	csrfToken := generateRandomToken(32)

	sess := &SessionData{
		ID:        id,
		CSRFToken: csrfToken,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(2 * time.Hour),
	}
	sm.sessions[id] = sess

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7200,
	})

	return sess
}

func (sm *SessionManager) GetSession(r *http.Request) *SessionData {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil
	}

	sm.mu.RLock()
	defer sm.mu.RUnlock()

	sess, exists := sm.sessions[cookie.Value]
	if !exists || time.Now().After(sess.ExpiresAt) {
		return nil
	}
	return sess
}

func (sm *SessionManager) DestroySession(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(SessionCookieName)
	if err == nil && cookie.Value != "" {
		sm.mu.Lock()
		delete(sm.sessions, cookie.Value)
		sm.mu.Unlock()
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (sm *SessionManager) PopFlash(sess *SessionData) (string, string, string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	s, e, w := sess.FlashSuccess, sess.FlashError, sess.FlashWarning
	sess.FlashSuccess = ""
	sess.FlashError = ""
	sess.FlashWarning = ""
	return s, e, w
}

func (sm *SessionManager) SetFlashSuccess(sess *SessionData, msg string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sess.FlashSuccess = msg
}

func (sm *SessionManager) SetFlashError(sess *SessionData, msg string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sess.FlashError = msg
}

func (sm *SessionManager) SetFlashWarning(sess *SessionData, msg string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sess.FlashWarning = msg
}

func SetSessionInContext(ctx context.Context, sess *SessionData) context.Context {
	return context.WithValue(ctx, sessionContextKey, sess)
}

func GetSessionFromContext(ctx context.Context) *SessionData {
	val := ctx.Value(sessionContextKey)
	if val == nil {
		return nil
	}
	if s, ok := val.(*SessionData); ok {
		return s
	}
	return nil
}
