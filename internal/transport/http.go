package transport

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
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
	presence presence
	guests   guestBroadcast
	cursors  notificationCursors
	mux      *http.ServeMux
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	sockets  sync.WaitGroup
}

func New(db storage.DB, o Options) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	o.Account.PrepareChatRemoval = game.PrepareChatRemoval
	s := &Server{db: db, options: o, accounts: account.New(db, o.Account), games: game.NewManager(db, o.Game),
		mux: http.NewServeMux(), ctx: ctx, cancel: cancel}
	s.mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok\n") })
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /api/auth/session", s.session)
	s.mux.HandleFunc("GET /api/profile", s.profile)
	s.mux.HandleFunc("POST /api/perks/ack", s.ackPerks)
	s.mux.HandleFunc("POST /api/perks/claim", s.claimPerk)
	s.mux.HandleFunc("POST /api/shop/buy", s.buyItem)
	s.mux.HandleFunc("POST /api/auth/gift-coins", s.giftCoins)
	s.mux.HandleFunc("GET /api/chat/blocks", s.chatBlocks)
	s.mux.HandleFunc("POST /api/chat/{action}", s.moderateChat)
	s.mux.HandleFunc("GET /api/restrictions", s.activeRestrictions)
	s.mux.HandleFunc("POST /api/restrictions/lift", s.liftRestrictions)
	s.mux.HandleFunc("GET /api/restrictions/events", s.restrictionEvents)
	s.mux.HandleFunc("GET /api/reports", s.reports)
	s.mux.HandleFunc("POST /api/reports/review", s.reviewReport)
	s.mux.HandleFunc("POST /api/reports/delete", s.deleteReport)
	s.mux.HandleFunc("GET /api/inbox", s.inbox)
	s.mux.HandleFunc("POST /api/notifications", s.notifications)
	s.mux.HandleFunc("GET /api/inbox/events", s.inboxEvents)
	s.mux.HandleFunc("GET /api/announcements", s.announcements)
	s.mux.HandleFunc("POST /api/announcements/delete", s.deleteAnnouncement)
	s.mux.HandleFunc("GET /api/announcements/events", s.guestEvents)
	s.mux.HandleFunc("GET /api/announcements/latest", s.latestAnnouncement)
	s.mux.HandleFunc("POST /api/inbox/{action}", s.updateInbox)
	s.mux.HandleFunc("POST /api/presence", s.online)
	s.mux.HandleFunc("POST /api/auth/{method}", s.auth)
	s.mux.HandleFunc("GET /ws", s.socket)
	s.mux.Handle("GET /", web.Client)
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
	if s.options.Account.GoogleClientID != "" && r.URL.Path == "/google.html" {
		// GIS injects a stylesheet, inline icon styles and a data: logo.
		// Keep those permissions confined to the isolated button document.
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		csp = "default-src 'self'; object-src 'none'; frame-ancestors 'self'; base-uri 'none'; form-action 'self';" +
			" script-src 'self' https://accounts.google.com/gsi/client; style-src 'self' 'unsafe-inline' https://accounts.google.com/gsi/style;" +
			" img-src 'self' data:; connect-src 'self' https://accounts.google.com/gsi/; frame-src https://accounts.google.com/gsi/;"
	}
	h.Set("Content-Security-Policy", csp)
	if s.options.SecureCookies {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	h.Set("Cache-Control", "no-cache")
	if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/ws" || r.URL.Path == "/healthz" {
		h.Set("Cache-Control", "no-store")
	}
	if r.URL.Path == "/api/auth/session" || r.URL.Path == "/api/presence" ||
		r.URL.Path == "/api/notifications" && r.Header.Get("X-MMS-Presence") == "1" {
		h.Set("X-MMS-Client-Version", web.Client.Version)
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

const (
	sessionHeader  = "X-MMS-Session"
	sessionChanged = "계정이 변경됐어요. 다시 시도해 주세요."
)

// Cookies are shared across tabs, while a displayed profile belongs to the
// session that loaded it. This version marker is neither a credential nor the
// database key. Session authentication still requires the HttpOnly cookie.
func sessionMarker(token string) string {
	if token == "" {
		return "none"
	}
	sum := sha256.Sum256([]byte("mms/browser-session/v1\x00" + token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Server) sessionMatches(w http.ResponseWriter, r *http.Request) bool {
	// Older clients omit this optional precondition.
	values := r.Header.Values(sessionHeader)
	if len(values) == 0 || len(values) == 1 && values[0] == sessionMarker(s.cookie(r, "session")) {
		return true
	}
	jsonResponse(w, http.StatusConflict, map[string]string{"code": "session_changed", "error": sessionChanged})
	return false
}

func (s *Server) setCookie(w http.ResponseWriter, name, value string, expires time.Time) {
	if name == "session" {
		w.Header().Set(sessionHeader, sessionMarker(value))
	}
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

// A hidden tab aborts outstanding polls. Only suppress the failure when
// both the client request and the underlying operation were canceled.
func requestError(w http.ResponseWriter, r *http.Request, err error) {
	if !storage.IsCanceled(r.Context(), err) {
		apiError(w, err)
	}
}

func apiError(w http.ResponseWriter, err error) {
	code, status := "invalid", http.StatusBadRequest
	switch err {
	case account.ErrLogin:
		code, status = "login", http.StatusUnauthorized
	case account.ErrSession:
		code, status = "session", http.StatusUnauthorized
	case account.ErrGoogle:
		code, status = "google", http.StatusUnauthorized
	case account.ErrGoogleDisabled:
		code, status = "google_disabled", http.StatusForbidden
	case account.ErrGoogleExpired:
		code, status = "google_expired", http.StatusUnauthorized
	case account.ErrGoogleEmail:
		code, status = "google_email", http.StatusForbidden
	case account.ErrGoogleTaken:
		code, status = "google_taken", http.StatusConflict
	case account.ErrGoogleUnknown:
		code, status = "google_unknown", http.StatusConflict
	case account.ErrSetupRequired:
		code, status = "setup_required", http.StatusConflict
	case account.ErrTaken:
		code, status = "taken", http.StatusConflict
	case account.ErrInvite:
		code, status = "invite", http.StatusForbidden
	case account.ErrClosed:
		code, status = "closed", http.StatusForbidden
	case account.ErrLimit:
		code, status = "limited", http.StatusTooManyRequests
	case account.ErrName, account.ErrRecipientFormat:
		code = "name"
	case account.ErrPassword:
		code = "password"
	case account.ErrLanguage:
		code = "language"
	case account.ErrAvatar:
		code = "avatar"
	case account.ErrLocked:
		code, status = "locked", http.StatusForbidden
	case account.ErrAchievement:
		code = "achievement"
	case account.ErrAchievementLocked:
		code, status = "achievement_locked", http.StatusForbidden
	case account.ErrAdmin:
		code, status = "admin_required", http.StatusForbidden
	case account.ErrSuspended:
		code, status = "suspended", http.StatusForbidden
	case account.ErrRestrictionChanged:
		code, status = "restriction_changed", http.StatusConflict
	case account.ErrReportInvalid:
		code = "report_invalid"
	case account.ErrReportDuplicate, account.ErrReportReviewed, account.ErrReportTarget:
		code, status = "report_conflict", http.StatusConflict
	case account.ErrReportMissing, game.ErrChatMissing:
		code, status = "chat_missing", http.StatusNotFound
	case account.ErrReportFull, game.ErrBlocksFull:
		code, status = "moderation_full", http.StatusTooManyRequests
	case account.ErrMessage:
		code = "message"
	case account.ErrAnnouncementDeadline:
		code = "announcement_deadline"
	case account.ErrAnnouncementMissing:
		code, status = "announcement_missing", http.StatusNotFound
	case account.ErrInboxFull:
		code, status = "inbox_full", http.StatusConflict
	case account.ErrNotice:
		code, status = "notice", http.StatusConflict
	case account.ErrGiftSelf:
		code = "gift_self"
	case account.ErrGiftRecipient:
		code, status = "gift_recipient", http.StatusNotFound
	case account.ErrGiftOwned:
		code, status = "gift_owned", http.StatusConflict
	case account.ErrGiftUnavailable:
		code, status = "gift_unavailable", http.StatusConflict
	case account.ErrCoinGiftAmount:
		code = "coin_gift_amount"
	case account.ErrCoinGiftRequest:
		code = "coin_gift_request"
	case account.ErrCoinGiftConflict:
		code, status = "coin_gift_conflict", http.StatusConflict
	case account.ErrCoinGiftBalance:
		code, status = "coin_gift_balance", http.StatusConflict
	case account.ErrShopItem:
		code = "shop_item"
	case account.ErrShopOwned:
		code, status = "shop_owned", http.StatusConflict
	case account.ErrPriceChanged:
		code, status = "price_changed", http.StatusConflict
	case account.ErrInsufficientCoins:
		code, status = "insufficient_coins", http.StatusConflict
	case game.ErrRequest:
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

type perkSummary struct {
	Achievements   map[string]account.Achievement `json:"achievements"`
	PendingPerks   map[string]int64               `json:"pendingPerks,omitempty"`
	PerkConditions map[string]map[string]string   `json:"perkConditions,omitempty"`
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	if !s.sessionMatches(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	session, stats, err := s.accounts.MemberProfile(ctx, s.cookie(r, "session"))
	if err != nil {
		requestError(w, r, err)
		return
	}
	if r.URL.Query().Get("view") == "perks" {
		// The badge also needs unclaimed achievements after the one-time
		// cards are dismissed. Only the cards need translated conditions.
		reply := perkSummary{Achievements: stats.Achievements, PendingPerks: stats.PendingPerks}
		if len(reply.PendingPerks) != 0 {
			reply.PerkConditions = stats.PerkConditions()
		}
		jsonResponse(w, http.StatusOK, reply)
		return
	}
	s.sendProfile(w, session, stats)
}

func (s *Server) claimPerk(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if !s.jsonRequest(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	session, err := s.member(ctx, r)
	if err == nil {
		err = s.accounts.ClaimPerk(ctx, session, in.ID)
	}
	if err != nil {
		apiError(w, err)
		return
	}
	stats, err := s.accounts.Stats(ctx, session)
	if err != nil {
		requestError(w, r, err)
		return
	}
	s.sendProfile(w, session, stats)
}

func (s *Server) sendProfile(w http.ResponseWriter, session account.Session, stats account.Stats) {
	// Only the signed-in member sees their own stable ID and current role.
	admin := s.accounts.IsAdmin(session.Identity)
	jsonResponse(w, 200, struct {
		account.Stats
		AccountID      string                       `json:"accountId"`
		Admin          bool                         `json:"admin"`
		Decorations    []string                     `json:"decorations"`
		Shop           []account.ShopItem           `json:"shop"`
		PerkConditions map[string]map[string]string `json:"perkConditions,omitempty"`
	}{stats, session.ID, admin, stats.Decorations(admin), account.ShopItems(), stats.PerkConditions()})
}

func (s *Server) ackPerks(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PendingPerks map[string]int64 `json:"pendingPerks"`
	}
	if !s.jsonRequest(w, r, &in) {
		return
	}
	if len(in.PendingPerks) == 0 {
		apiError(w, game.ErrRequest)
		return
	}
	for id, at := range in.PendingPerks {
		if id == "" || at <= 0 {
			apiError(w, game.ErrRequest)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	session, err := s.member(ctx, r)
	if err == nil {
		err = s.accounts.AcknowledgePerks(ctx, session, in.PendingPerks)
	}
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]bool{"ok": true})
}

type publicUser struct {
	Avatar       account.Avatar              `json:"avatar"`
	Name         string                      `json:"name"`
	Guest        bool                        `json:"guest"`
	Google       bool                        `json:"google"`
	HasPassword  bool                        `json:"hasPassword"`
	Language     string                      `json:"language"`
	MuteUntil    int64                       `json:"muteUntil,omitempty"`
	SuspendUntil int64                       `json:"suspendUntil,omitempty"`
	Permanent    bool                        `json:"permanent,omitempty"`
	ServerTime   int64                       `json:"serverTime,omitempty"`
	Restrictions []account.RestrictionNotice `json:"restrictions,omitempty"`
}

func (s *Server) visibleUser(ctx context.Context, session account.Session) (*publicUser, error) {
	user := &publicUser{Name: session.Name, Guest: session.Guest, Google: session.Google, HasPassword: session.HasPassword, Language: session.Language, Avatar: session.Avatar}
	now := time.Now().UnixMilli()
	if session.MuteUntil > now {
		user.MuteUntil = session.MuteUntil
	}
	if session.SuspendUntil > now {
		user.SuspendUntil = session.SuspendUntil
		user.Permanent = session.SuspendUntil == account.PermanentSuspension
	}
	if user.MuteUntil != 0 || user.SuspendUntil != 0 {
		user.ServerTime = now
		notices, err := s.accounts.RestrictionNotices(ctx, session)
		if err != nil {
			return nil, err
		}
		user.Restrictions = notices
	}
	return user, nil
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	token := s.cookie(r, "session")
	session, err := s.accounts.SessionStatus(ctx, token)
	var user *publicUser
	if err == nil {
		user, err = s.visibleUser(ctx, session)
	}
	if err != nil && !errors.Is(err, account.ErrSession) {
		apiError(w, err)
		return
	}
	w.Header().Set(sessionHeader, sessionMarker(token))
	cfg := s.options.Game
	levels := map[string]map[string]int{}
	for _, name := range game.Levels {
		c, _ := cfg.Level(name)
		levels[name] = map[string]int{"width": c.Width, "height": c.Height, "mines": c.MineCount}
	}
	jsonResponse(w, 200, map[string]any{
		"user": user, "signupMode": s.options.Account.SignupMode, "googleClientId": s.options.Account.GoogleClientID,
		"levels": levels, "idleSeconds": cfg.IdleAfter.Seconds(), "graceSeconds": cfg.DisconnectGrace.Seconds(),
		"normalScoring": cfg.NormalScoring(),
		"scoreRate":     cfg.ScoreRate, "cellBonus": cfg.CellBonus, "minePenalty": game.MinePenalty,
		"stunSeconds": game.MineStun.Seconds(), "botLevels": game.BotLevels, "shop": account.ShopItems(),
	})
}

// Use only the last hop appended by our proxy, including when the chain is
// split across several header fields. The local server has no trusted proxy.
func (s *Server) remoteIP(r *http.Request) string {
	if s.options.CloudRun {
		if fields := r.Header.Values("X-Forwarded-For"); len(fields) > 0 {
			last := fields[len(fields)-1]
			if ip := net.ParseIP(strings.TrimSpace(last[strings.LastIndexByte(last, ',')+1:])); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) jsonRequest(w http.ResponseWriter, r *http.Request, in any) bool {
	if !s.origin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return false
	}
	if mimeType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mimeType != "application/json" {
		http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
		return false
	}
	if !s.sessionMatches(w, r) {
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	decoder.DisallowUnknownFields()
	if decoder.Decode(in) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		apiError(w, game.ErrRequest)
		return false
	}
	return true
}

func (s *Server) auth(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		account.Input
		DeliveryUntil json.RawMessage `json:"deliveryUntil"`
	}
	if !s.jsonRequest(w, r, &payload) {
		return
	}
	in := payload.Input
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	method := r.PathValue("method")
	token := s.cookie(r, "session")
	if (in.IncludeGuests || in.Live || payload.DeliveryUntil != nil) && method != "announcement" {
		apiError(w, game.ErrRequest)
		return
	}
	switch method {
	case "logout":
		if err := s.accounts.Logout(ctx, token); err != nil {
			apiError(w, err)
			return
		}
		s.setCookie(w, "session", "", time.Time{})
		jsonResponse(w, 200, map[string]bool{"ok": true})
		return
	case "login", "signup", "google", "setup", "guest", "password", "delete", "link", "reset", "language", "avatar", "recipient", "gift", "message", "announcement", "google-nonce", "google-verify":
	default:
		http.NotFound(w, r)
		return
	}
	scope := "auth:"
	if method == "google-nonce" || method == "google-verify" {
		scope = "google:"
	}
	if err := s.accounts.Limit(ctx, scope+s.remoteIP(r), 60, 5*time.Minute); err != nil {
		apiError(w, err)
		return
	}
	ok := func() { jsonResponse(w, 200, map[string]bool{"ok": true}) }
	switch method {
	case "announcement":
		if in.Name != "" || in.Item != "" || (payload.DeliveryUntil != nil && !in.Live) {
			apiError(w, game.ErrRequest)
			return
		}
		var err error
		switch {
		case payload.DeliveryUntil != nil:
			// Only omission means "connected now". Reject null, zero and
			// malformed dates rather than silently changing the audience.
			var until int64
			if json.Unmarshal(payload.DeliveryUntil, &until) != nil || until <= 0 {
				apiError(w, account.ErrAnnouncementDeadline)
				return
			}
			err = s.accounts.SendLiveAnnouncementUntil(ctx, token, in.Text, in.IncludeGuests, until)
		case in.Live:
			err = s.accounts.SendLiveAnnouncement(ctx, token, in.Text, in.IncludeGuests)
		default:
			err = s.accounts.SendAnnouncement(ctx, token, in.Text, in.IncludeGuests)
		}
		if err != nil {
			apiError(w, err)
			return
		}
		ok()
		return
	case "recipient":
		if err := s.accounts.CheckRecipient(ctx, token, in.Name); err != nil {
			apiError(w, err)
			return
		}
		ok()
		return
	case "message":
		if err := s.accounts.SendMessage(ctx, token, in.Name, in.Text); err != nil {
			apiError(w, err)
			return
		}
		ok()
		return
	case "gift":
		if err := s.accounts.SendGift(ctx, token, in.Name, in.Item); err != nil {
			apiError(w, err)
			return
		}
		ok()
		return
	case "language":
		if err := s.accounts.SetLanguage(ctx, token, in.Language); err != nil {
			apiError(w, err)
			return
		}
		ok()
		return
	case "avatar":
		if err := s.accounts.SetOutfit(ctx, token, in.Avatar, in.Wardrobe); err != nil {
			apiError(w, err)
			return
		}
		ok()
		return
	case "google-nonce":
		secret, nonce, err := s.accounts.BeginGoogle(ctx, in.Intent, token)
		if err != nil {
			apiError(w, err)
			return
		}
		s.setCookie(w, "google_"+in.Intent, secret, time.Now().Add(account.GoogleLifetime))
		jsonResponse(w, 200, map[string]string{"nonce": nonce})
		return
	case "google-verify":
		check, err := s.accounts.VerifyGoogle(ctx, in, token, s.cookie(r, "google_"+in.Intent))
		if err != nil {
			apiError(w, err)
			return
		}
		jsonResponse(w, 200, check)
		return
	}

	intent := map[string]string{
		"google": "login", "signup": "signup",
		"setup": "setup", "link": "link", "reset": "recover", "delete": "delete",
	}[method]
	var secret string
	if intent != "" {
		secret = s.cookie(r, "google_"+intent)
	}
	clearChallenge := func() {
		if secret != "" {
			s.setCookie(w, "google_"+intent, "", time.Time{})
		}
	}
	if method == "password" || method == "delete" || method == "link" || method == "reset" {
		if err := s.accounts.Manage(ctx, method, in, token, secret); err != nil {
			apiError(w, err)
			return
		}
		if method != "link" {
			s.setCookie(w, "session", "", time.Time{})
		}
		clearChallenge()
		ok()
		return
	}
	grant, err := s.accounts.Authenticate(ctx, method, in, token, secret)
	if err != nil {
		apiError(w, err)
		return
	}
	s.setCookie(w, "session", grant.Token, grant.Session.ExpiresAt)
	clearChallenge()
	user, err := s.visibleUser(ctx, grant.Session)
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, 200, user)
}
