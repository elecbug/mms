package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/web"
)

type Options struct {
	Game          game.Config
	Account       account.Options
	SecureCookies bool
	CloudRun      bool
}

type Server struct {
	db       storage.DB
	options  Options
	accounts *account.Service
	games    *game.Manager
	mux      *http.ServeMux
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	sockets  sync.WaitGroup
}

func New(db storage.DB, o Options) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{db: db, options: o, accounts: account.New(db, o.Account), games: game.NewManager(db, o.Game),
		mux: http.NewServeMux(), ctx: ctx, cancel: cancel}
	s.mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok\n") })
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /api/auth/session", s.session)
	s.mux.HandleFunc("GET /api/profile", s.profile)
	s.mux.HandleFunc("POST /api/auth/{method}", s.auth)
	s.mux.HandleFunc("GET /ws", s.socket)
	s.mux.Handle("GET /", http.FileServerFS(web.Files))
	return s
}

// Shutdown also drains hijacked connections, which http.Server.Shutdown does
// not wait for. Each socket releases only its own connection ID.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	done := make(chan struct{})
	go func() { s.sockets.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin-allow-popups")
	csp := "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self';"
	if s.options.Account.GoogleClientID != "" {
		csp += " script-src 'self' https://accounts.google.com/gsi/client; style-src 'self' https://accounts.google.com/gsi/style; connect-src 'self' https://accounts.google.com/gsi/; frame-src https://accounts.google.com/gsi/;"
	}
	h.Set("Content-Security-Policy", csp)
	if s.options.SecureCookies {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	h.Set("Cache-Control", "no-cache")
	if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/ws" || r.URL.Path == "/healthz" {
		h.Set("Cache-Control", "no-store")
	} else if strings.HasPrefix(r.URL.Path, "/assets/") {
		h.Set("Cache-Control", "public, max-age=86400")
	}
	if r.URL.Path == "/assets/" || r.URL.Path == "/assets" {
		http.NotFound(w, r)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) origin(r *http.Request) bool {
	scheme := "http://"
	if r.TLS != nil || s.options.SecureCookies {
		scheme = "https://"
	}
	return len(r.Header.Values("Origin")) == 1 && strings.EqualFold(r.Header.Get("Origin"), scheme+r.Host)
}

func (s *Server) cookieName(name string) string {
	if s.options.SecureCookies {
		return "__Host-mms_" + name
	}
	return "mms_" + name
}

func (s *Server) cookie(r *http.Request, name string) string {
	c, err := r.Cookie(s.cookieName(name))
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) setCookie(w http.ResponseWriter, name, value string, expires time.Time) {
	c := &http.Cookie{Name: s.cookieName(name), Value: value, Expires: expires, Path: "/", HttpOnly: true,
		Secure: s.options.SecureCookies, SameSite: http.SameSiteLaxMode}
	if value == "" {
		c.MaxAge = -1
		c.Expires = time.Unix(1, 0)
	}
	http.SetCookie(w, c)
}

func jsonResponse(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func apiError(w http.ResponseWriter, err error) {
	code, status := "invalid", http.StatusBadRequest
	switch err {
	case account.ErrLogin, account.ErrGoogle, account.ErrSession:
		code, status = "auth", http.StatusUnauthorized
	case account.ErrTaken:
		code, status = "taken", http.StatusConflict
	case account.ErrGoogleName:
		code, status = "google_signup", http.StatusConflict
	case account.ErrInvite, account.ErrClosed:
		code, status = "signup", http.StatusForbidden
	case account.ErrLimit:
		code, status = "limited", http.StatusTooManyRequests
	case account.ErrName, account.ErrPassword, game.ErrRequest:
	default:
		log.Printf("request failed: %v", err)
		err = errors.New("서버에 연결할 수 없어요. 잠시 후 다시 시도해 주세요.")
		code, status = "server", http.StatusServiceUnavailable
	}
	jsonResponse(w, status, map[string]string{"code": code, "error": err.Error()})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var probe bool
	if _, err := s.db.Get(ctx, "mms_health/check", &probe); err != nil || s.ctx.Err() != nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	io.WriteString(w, "ok\n")
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	session, err := s.accounts.Session(ctx, s.cookie(r, "session"))
	if err != nil {
		apiError(w, err)
		return
	}
	if session.Guest {
		apiError(w, account.ErrSession)
		return
	}
	stats, err := s.accounts.Stats(ctx, session)
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, 200, stats)
}

type publicUser struct {
	Name   string `json:"name"`
	Guest  bool   `json:"guest"`
	Google bool   `json:"google"`
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	session, err := s.accounts.Session(ctx, s.cookie(r, "session"))
	var user *publicUser
	if err == nil {
		user = &publicUser{session.Name, session.Guest, session.Google}
	} else if !errors.Is(err, account.ErrSession) {
		apiError(w, err)
		return
	}
	cfg := s.options.Game
	levels := map[string]map[string]int{}
	for _, name := range game.Levels {
		c, _ := cfg.Level(name)
		levels[name] = map[string]int{"width": c.Width, "height": c.Height, "mines": c.MineCount}
	}
	jsonResponse(w, 200, map[string]any{
		"user": user, "signupMode": s.options.Account.SignupMode, "googleClientId": s.options.Account.GoogleClientID,
		"levels": levels, "idleSeconds": cfg.IdleAfter.Seconds(), "graceSeconds": cfg.DisconnectGrace.Seconds(),
		"scoreRate": cfg.ScoreRate, "cellBonus": cfg.CellBonus, "minePenalty": game.MinePenalty,
	})
}

// Cloud Run appends the connecting client to X-Forwarded-For. Ignore other
// forwarded values and never trust this header on the direct local server.
func (s *Server) remoteIP(r *http.Request) string {
	if s.options.CloudRun {
		parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) auth(w http.ResponseWriter, r *http.Request) {
	if !s.origin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if mimeType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mimeType != "application/json" {
		http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
		return
	}
	var in account.Input
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&in) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		apiError(w, game.ErrRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	method := r.PathValue("method")
	token := s.cookie(r, "session")
	switch method {
	case "logout":
		if err := s.accounts.Logout(ctx, token); err != nil {
			apiError(w, err)
			return
		}
		s.setCookie(w, "session", "", time.Time{})
		s.setCookie(w, "nonce", "", time.Time{})
		jsonResponse(w, 200, map[string]bool{"ok": true})
		return
	case "google-nonce":
		if s.options.Account.GoogleClientID == "" {
			apiError(w, account.ErrGoogle)
			return
		}
		nonce := account.GoogleNonce()
		s.setCookie(w, "nonce", nonce, time.Now().Add(10*time.Minute))
		jsonResponse(w, 200, map[string]string{"nonce": nonce})
		return
	case "login", "signup", "google", "guest", "password", "delete":
	default:
		http.NotFound(w, r)
		return
	}
	if err := s.accounts.Limit(ctx, "auth:"+s.remoteIP(r), 60, 5*time.Minute); err != nil {
		apiError(w, err)
		return
	}
	if method == "password" || method == "delete" {
		if err := s.accounts.Manage(ctx, method, in, token, s.cookie(r, "nonce")); err != nil {
			apiError(w, err)
			return
		}
		s.setCookie(w, "session", "", time.Time{})
		s.setCookie(w, "nonce", "", time.Time{})
		jsonResponse(w, 200, map[string]bool{"ok": true})
		return
	}
	grant, err := s.accounts.Authenticate(ctx, method, in, token, s.cookie(r, "nonce"))
	if err != nil {
		apiError(w, err)
		return
	}
	s.setCookie(w, "session", grant.Token, grant.Session.ExpiresAt)
	if method == "google" {
		s.setCookie(w, "nonce", "", time.Time{})
	}
	jsonResponse(w, 200, publicUser{grant.Session.Name, grant.Session.Guest, grant.Session.Google})
}
