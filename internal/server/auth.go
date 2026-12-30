package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
)

const (
	sessionCookie = "relix_session"
	sessionIdle   = 12 * time.Hour

	minPasswordLength = 8
	maxPasswordBytes  = 72 // bcrypt ignores everything after this

	loginBurst    = 5
	loginInterval = 12 * time.Second
	maxLoginPeers = 10_000
)

// Slow on purpose, to make guessing expensive. Tests lower it.
var passwordCost = 12

// sessions holds dashboard sign-ins in memory, so a restart signs everyone out.
type sessions struct {
	mu     sync.Mutex
	byID   map[string]session
	logins map[string]*rate.Limiter
}

// A session is only valid for the password it was opened with.
type session struct {
	passwordHash string
	expires      time.Time
}

func (s *sessions) open(passwordHash string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for id, old := range s.byID {
		if now.After(old.expires) {
			delete(s.byID, id)
		}
	}
	if s.byID == nil {
		s.byID = make(map[string]session)
	}
	id := rand.Text()
	s.byID[id] = session{passwordHash, now.Add(sessionIdle)}
	return id
}

// valid reports whether the session is live for this password, and keeps it alive if so.
func (s *sessions) valid(id, passwordHash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.byID[id]
	if !ok || passwordHash == "" || found.passwordHash != passwordHash || time.Now().After(found.expires) {
		delete(s.byID, id)
		return false
	}
	found.expires = time.Now().Add(sessionIdle)
	s.byID[id] = found
	return true
}

func (s *sessions) close(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, id)
}

// allowLogin limits password guesses per peer. It uses the connection's address,
// because X-Forwarded-For can be made up by the client.
func (s *sessions) allowLogin(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.logins == nil || len(s.logins) > maxLoginPeers {
		s.logins = make(map[string]*rate.Limiter)
	}
	peer := peerAddr(r)
	limiter, ok := s.logins[peer]
	if !ok {
		limiter = rate.NewLimiter(rate.Every(loginInterval), loginBurst)
		s.logins[peer] = limiter
	}
	return limiter.Allow()
}

func (s *sessions) resetLogins(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.logins, peerAddr(r))
}

func peerAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// sameOrigin rejects requests that another site made with the visitor's cookie.
func sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return true
	case "": // older browsers, and any browser on plain HTTP
	default:
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

func (h *handler) isGlobalKey(key string) bool {
	return h.apiKey != "" && subtle.ConstantTimeCompare([]byte(key), []byte(h.apiKey)) == 1
}

func (h *handler) signedIn(r *http.Request, passwordHash string) bool {
	cookie, err := r.Cookie(sessionCookie)
	return err == nil && sameOrigin(r) && h.sessions.valid(cookie.Value, passwordHash)
}

// requestKey is the API key of a request. Many tools can only send a bearer token.
func requestKey(r *http.Request) string {
	if key := r.Header.Get("X-API-Key"); key != "" {
		return key
	}
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return strings.TrimSpace(key)
}

// fullAccess reports whether the request may use everything: it carries the global key or
// a dashboard session. There is no access without one of them, not even before setup.
func (h *handler) fullAccess(r *http.Request) (bool, error) {
	if h.isGlobalKey(requestKey(r)) {
		return true, nil
	}
	if _, err := r.Cookie(sessionCookie); err != nil {
		return false, nil
	}
	hash, err := h.mgr.DashboardPassword(r.Context())
	if err != nil {
		return false, err
	}
	return h.signedIn(r, hash), nil
}

func (h *handler) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		full, err := h.fullAccess(r)
		if err != nil {
			authFailed(w, err)
			return
		}
		if !full {
			jsonError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// authDevice allows full access or a device-specific key
// (access only when the key's device_id matches the route's {id} path value).
func (h *handler) authDevice(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		full, err := h.fullAccess(r)
		if err != nil {
			authFailed(w, err)
			return
		}
		if full {
			next(w, r)
			return
		}
		deviceID, err := h.mgr.LookupDeviceKey(r.Context(), requestKey(r))
		if err != nil || deviceID == "" {
			jsonError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.PathValue("id") != deviceID {
			jsonError(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func authFailed(w http.ResponseWriter, err error) {
	slog.Error("auth check failed", "err", err)
	jsonError(w, "could not check access", http.StatusInternalServerError)
}

type authState struct {
	SetupRequired bool `json:"setup_required"` // needs the API key, to show the server is theirs
	SignedIn      bool `json:"signed_in"`
}

func (h *handler) getAuth(w http.ResponseWriter, r *http.Request) {
	hash, err := h.mgr.DashboardPassword(r.Context())
	if err != nil {
		authFailed(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonOK(w, authState{
		SetupRequired: hash == "",
		SignedIn:      h.signedIn(r, hash),
	})
}

// authForm wraps the endpoints that take a password: only the dashboard itself may call them.
func authForm(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			jsonError(w, "cross-origin request refused", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

func (h *handler) loginAllowed(w http.ResponseWriter, r *http.Request) bool {
	if h.sessions.allowLogin(r) {
		return true
	}
	w.Header().Set("Retry-After", "12")
	jsonError(w, "too many attempts; wait a few seconds and try again", http.StatusTooManyRequests)
	return false
}

// hashPassword checks the length rules and answers the request itself when it reports false.
func hashPassword(w http.ResponseWriter, password string) (string, bool) {
	if utf8.RuneCountInString(password) < minPasswordLength {
		jsonError(w, "password must be at least 8 characters", http.StatusBadRequest)
		return "", false
	}
	if len(password) > maxPasswordBytes {
		jsonError(w, "password must be 72 bytes or fewer", http.StatusBadRequest)
		return "", false
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), passwordCost)
	if err != nil {
		authFailed(w, err)
		return "", false
	}
	return string(hash), true
}

func (h *handler) startSession(w http.ResponseWriter, r *http.Request, passwordHash string) {
	http.SetCookie(w, newSessionCookie(r, h.sessions.open(passwordHash)))
	jsonOK(w, authState{SignedIn: true})
}

// newSessionCookie has no lifetime, so the browser drops it when it closes.
func newSessionCookie(r *http.Request, id string) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteStrictMode,
	}
}

func (h *handler) setupPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
		APIKey   string `json:"api_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "password required", http.StatusBadRequest)
		return
	}
	if !h.loginAllowed(w, r) {
		return
	}
	if !h.isGlobalKey(req.APIKey) {
		jsonError(w, "wrong API key", http.StatusUnauthorized)
		return
	}
	hash, ok := hashPassword(w, req.Password)
	if !ok {
		return
	}
	created, err := h.mgr.CreateDashboardPassword(r.Context(), hash)
	if err != nil {
		authFailed(w, err)
		return
	}
	if !created {
		jsonError(w, "a password has already been set", http.StatusConflict)
		return
	}
	h.sessions.resetLogins(r)
	h.startSession(w, r, hash)
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "password required", http.StatusBadRequest)
		return
	}
	if !h.loginAllowed(w, r) {
		return
	}
	hash, err := h.mgr.DashboardPassword(r.Context())
	if err != nil {
		authFailed(w, err)
		return
	}
	if hash == "" {
		jsonError(w, "no password has been set yet", http.StatusConflict)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		jsonError(w, "wrong password", http.StatusUnauthorized)
		return
	}
	h.sessions.resetLogins(r)
	h.startSession(w, r, hash)
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		h.sessions.close(cookie.Value)
	}
	expired := newSessionCookie(r, "")
	expired.MaxAge = -1
	http.SetCookie(w, expired)
	w.WriteHeader(http.StatusNoContent)
}

// changePassword signs out every other session, because they belong to the old password.
func (h *handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "current_password and new_password required", http.StatusBadRequest)
		return
	}
	old, err := h.mgr.DashboardPassword(r.Context())
	if err != nil {
		authFailed(w, err)
		return
	}
	if !h.signedIn(r, old) {
		jsonError(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !h.loginAllowed(w, r) {
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(old), []byte(req.Current)) != nil {
		jsonError(w, "wrong current password", http.StatusForbidden)
		return
	}
	hash, ok := hashPassword(w, req.New)
	if !ok {
		return
	}
	replaced, err := h.mgr.ReplaceDashboardPassword(r.Context(), old, hash)
	if err != nil {
		authFailed(w, err)
		return
	}
	if !replaced {
		jsonError(w, "the password was just changed elsewhere", http.StatusConflict)
		return
	}
	h.sessions.resetLogins(r)
	h.startSession(w, r, hash)
}
