// Package account manages opaque browser sessions and player accounts.
package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/storage"
	"golang.org/x/crypto/argon2"
	"google.golang.org/api/idtoken"
)

var (
	ErrSession        = errors.New("로그인이 만료됐어요. 다시 접속해 주세요.")
	ErrName           = errors.New("닉네임은 한글, 영문, 숫자, _ 또는 -로 2~16자까지 쓸 수 있어요.")
	ErrTaken          = errors.New("이미 사용 중인 닉네임이에요.")
	ErrPassword       = errors.New("비밀번호는 10~128자로 입력해 주세요.")
	ErrLogin          = errors.New("닉네임이나 비밀번호가 맞지 않아요.")
	ErrGoogle         = errors.New("Google 인증을 다시 시도해 주세요.")
	ErrGoogleDisabled = errors.New("Google 인증이 설정되지 않았어요. 기존 비밀번호로 로그인하거나 게스트로 이용해 주세요.")
	ErrGoogleUnknown  = errors.New("이 Google 계정과 연결된 회원을 찾을 수 없어요.")
	ErrGoogleTaken    = errors.New("이미 다른 회원에게 연결된 Google 계정이에요.")
	ErrGoogleEmail    = errors.New("인증된 Gmail 또는 Google Workspace 계정을 사용해 주세요.")
	ErrGoogleExpired  = errors.New("Google 인증이 만료됐어요. 다시 인증해 주세요.")
	ErrSetupRequired  = errors.New("Google로 로그인한 뒤 계정 관리에서 아이디와 비밀번호를 설정해 주세요.")
	ErrLanguage       = errors.New("지원하지 않는 언어 설정이에요.")
	ErrClosed         = errors.New("지금은 신규 가입을 받지 않아요.")
	ErrInvite         = errors.New("초대 코드를 확인해 주세요.")
	ErrLimit          = errors.New("시도가 너무 많아요. 잠시 후 다시 시도해 주세요.")

	validName    = regexp.MustCompile(`^[가-힣a-zA-Z0-9_-]{2,16}$`)
	validAdminID = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	validInvite  = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)
	validClient  = regexp.MustCompile(`^[0-9]+-[a-zA-Z0-9_-]+\.apps\.googleusercontent\.com$`)
)

type Options struct {
	AdminID        string
	SignupMode     string
	InviteCode     string
	GoogleClientID string
	// Production uses Google's verifier. Tests supply an isolated identity provider.
	VerifyGoogle func(context.Context, string, string) (*idtoken.Payload, error)
	// The room service prepares a write before enforcement so that moderation
	// can commit both changes in a single read-before-write transaction.
	PrepareChatRemoval func(storage.Tx, ChatReport) (func() error, error)
}

func (o Options) Validate() error {
	switch o.SignupMode {
	case "open", "closed":
	case "invite":
		if !validInvite.MatchString(o.InviteCode) {
			return errors.New("MMS_INVITE_CODE must contain 8 ASCII letters or digits")
		}
	default:
		return errors.New("MMS_SIGNUP_MODE must be open, invite, or closed")
	}
	if o.GoogleClientID != "" && !validClient.MatchString(o.GoogleClientID) {
		return errors.New("invalid MMS_GOOGLE_CLIENT_ID")
	}
	if o.AdminID != "" && !validAdminID.MatchString(o.AdminID) {
		return errors.New("invalid MMS_ADMIN_ID")
	}
	return nil
}

type Service struct {
	db           storage.DB
	options      Options
	hashSlots    chan struct{}
	alerts       notificationHints
	inboxWriters sync.Map // member ID -> completion of a local mailbox update
	verify       func(context.Context, string, string) (*idtoken.Payload, error)
}

func New(db storage.DB, options Options) *Service {
	verify := options.VerifyGoogle
	if verify == nil {
		verify = idtoken.Validate
	}
	return &Service{db: db, options: options, hashSlots: make(chan struct{}, 4), verify: verify}
}

type Identity struct {
	ID     string
	Name   string
	Guest  bool
	Avatar Avatar
}

// Resolve the role from the current server configuration, never from a
// persisted session, a reusable display name, or an inventory record.
func (s *Service) IsAdmin(user Identity) bool {
	return !user.Guest && s.options.AdminID != "" && user.ID == s.options.AdminID
}

type Session struct {
	Identity
	restrictions      // Guest restrictions follow this session only.
	GuestIndexed bool `json:",omitempty"`
	Google       bool
	HasPassword  bool
	Language     string
	ExpiresAt    time.Time
	key          string
}

// Credentials are never part of a session or profile response.
type credential struct {
	Identity
	restrictions
	Salt         []byte
	PasswordHash []byte
	AutoName     bool `json:",omitempty"` // Temporary public name until the member chooses a login ID.
	GoogleKey    string
	EmailKey     string
	Language     string
	ChangedAt    time.Time
	SessionKeys  []string
}

func digest(value string) string {
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:])
}

func randomID() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func nameKey(name string) string   { return "mms_names/" + digest(strings.ToLower(name)) }
func tokenKey(token string) string { return "mms_sessions/" + digest(token) }

// Session authorizes entry to any game, including solo practice.
func (s *Service) Session(ctx context.Context, token string) (Session, error) {
	session, err := s.SessionStatus(ctx, token)
	if err == nil && session.suspended() {
		return Session{}, ErrSession
	}
	return session, err
}

// LobbyAccess allows temporarily suspended players to use their profile,
// wardrobe, and inbox. A permanent suspension only permits the login notice.
// This access check omits the outfit. Use SessionStatus for display and
// Session for game entry, both of which verify equipped rewards.
func (s *Service) LobbyAccess(ctx context.Context, token string) (Session, error) {
	session, err := s.sessionStatus(ctx, token, false)
	if err == nil && session.SuspendUntil == PermanentSuspension {
		return Session{}, ErrSuspended
	}
	return session, err
}

// sessionRecord checks the browser record. Members must also be checked
// against the owning credential before returning any account data.
func (s *Service) sessionRecord(ctx context.Context, token string) (Session, error) {
	if len(token) != 43 {
		return Session{}, ErrSession
	}
	var session Session
	key := tokenKey(token)
	ok, err := s.db.Get(ctx, key, &session)
	if err != nil {
		return Session{}, err
	}
	if !ok || !time.Now().Before(session.ExpiresAt) {
		return Session{}, ErrSession
	}
	session.key = key
	if session.Guest && !session.GuestIndexed {
		// A guest session issued before reporting was enabled may still
		// have up to a day left. Never recreate a logged-out session.
		err := s.db.Run(ctx, func(tx storage.Tx) error {
			current, err := session.current(tx)
			if err != nil {
				return err
			}
			if err := current.save(tx); err != nil {
				return err
			}
			session = current
			return nil
		})
		if err != nil {
			return Session{}, err
		}
	}
	return session, nil
}

// A password reset or account link may have revoked this device
// between the two reads, while leaving the account ID unchanged.
func (s Session) belongsTo(c *credential) bool {
	return s.ID == c.ID && slices.Contains(c.SessionKeys, s.key)
}

// SessionStatus authenticates a browser for its own sign-in status only.
func (s *Service) SessionStatus(ctx context.Context, token string) (Session, error) {
	return s.sessionStatus(ctx, token, true)
}

func (s *Service) sessionStatus(ctx context.Context, token string, withAvatar bool) (Session, error) {
	session, err := s.sessionRecord(ctx, token)
	if err != nil {
		return Session{}, err
	}
	// Read account settings from their source so all devices, including
	// sessions issued before account linking, see the current preferences.
	if !session.Guest {
		var c credential
		found, err := s.db.Get(ctx, nameKey(session.Name), &c)
		if err != nil {
			return Session{}, err
		}
		if !found || !session.belongsTo(&c) {
			return Session{}, ErrSession
		}
		if withAvatar {
			if err := s.checkEquipment(&c, func(key string, dst any) (bool, error) {
				return s.db.Get(ctx, key, dst)
			}); err != nil {
				return Session{}, err
			}
		}
		session.apply(c)
	}
	if !withAvatar {
		session.Avatar = Avatar{}
	}
	return session, nil
}

// Check also invalidates already-open sockets after a logout on another tab.
func (s Session) Check(tx storage.Tx) error {
	current, err := s.current(tx)
	if err == nil && current.suspended() {
		return ErrSession
	}
	return err
}

func (s Session) current(tx storage.Tx) (Session, error) {
	var current Session
	if s.key == "" {
		return current, ErrSession
	}
	ok, err := tx.Get(s.key, &current)
	if err != nil {
		return Session{}, err
	}
	if !ok || !s.matches(current) {
		return Session{}, ErrSession
	}
	current.key = s.key
	return current, nil
}

func (s Session) matches(current Session) bool {
	return s.ID == current.ID && s.Guest == current.Guest && time.Now().Before(current.ExpiresAt) &&
		current.SuspendUntil != PermanentSuspension
}

// WatchRevocation also observes logout and password changes made through a
// different server, even when this socket is idle. Do not rely on TTL removal
// to close a connection at its expiration time.
func (s Session) WatchRevocation(ctx context.Context, db storage.DB) error {
	return s.watchAccess(ctx, db, true)
}

var ErrRestrictionsChanged = errors.New("session restrictions changed")

// WatchLobbyChanges lets an active inbox client refresh its private notice
// when moderation changes, without disconnecting muted players from games.
func (s Session) WatchLobbyChanges(ctx context.Context, db storage.DB) error {
	return s.watchAccess(ctx, db, false)
}

func (s Session) watchAccess(ctx context.Context, db storage.DB, playing bool) error {
	ctx, cancel := context.WithDeadline(ctx, s.ExpiresAt)
	defer cancel()
	err := db.Watch(ctx, s.key, func(data []byte) error {
		if data == nil {
			return ErrSession
		}
		var limits restrictions
		if err := json.Unmarshal(data, &limits); err != nil {
			return err
		}
		if playing && limits.suspended() {
			return ErrSession
		}
		if now := time.Now().UnixMilli(); !playing && limits.active(now) != s.restrictions.active(now) {
			return ErrRestrictionsChanged
		}
		return nil
	})
	if !time.Now().Before(s.ExpiresAt) {
		return ErrSession
	}
	return err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.db.Run(ctx, func(tx storage.Tx) error { return tx.Delete(tokenKey(token)) })
}

func (s *Service) allowSignup(code string) error {
	switch s.options.SignupMode {
	case "open":
		return nil
	case "invite":
		if validInvite.MatchString(code) && subtle.ConstantTimeCompare([]byte(code), []byte(s.options.InviteCode)) == 1 {
			return nil
		}
		return ErrInvite
	default:
		return ErrClosed
	}
}

func (s *Service) password(ctx context.Context, password string, salt []byte) ([]byte, error) {
	select {
	case s.hashSlots <- struct{}{}:
		defer func() { <-s.hashSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
		return nil, ErrLimit
	}
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32), nil
}

// Limit shares a short fixed window across instances. Store a digest instead
// of the supplied address or account name. Expiration is enforced on read.
func (s *Service) Limit(ctx context.Context, scope string, max int, window time.Duration) error {
	key := "mms_attempts/" + digest(scope)
	return s.db.Run(ctx, func(tx storage.Tx) error {
		var rec struct {
			Count int
			Until time.Time
		}
		ok, err := tx.Get(key, &rec)
		if err != nil {
			return err
		}
		if !ok {
			rec.Until = time.Now().Add(window)
		}
		if rec.Count >= max {
			return ErrLimit
		}
		rec.Count++
		return tx.Put(key, rec, rec.Until)
	})
}

func (s *Session) apply(c credential) {
	s.restrictions = c.restrictions
	s.Avatar = c.Avatar
	s.Google = c.GoogleKey != ""
	s.HasPassword = len(c.PasswordHash) > 0
	s.Language = c.Language
	if s.Language == "" {
		s.Language = "auto"
	}
}

func validLanguage(language string) bool {
	return language == "auto" || language == "ko" || language == "en"
}

// SetLanguage changes only a member's preference. Guests use browser storage.
func (s *Service) SetLanguage(ctx context.Context, token, language string) error {
	if !validLanguage(language) {
		return ErrLanguage
	}
	session, err := s.LobbyAccess(ctx, token)
	if err != nil {
		return err
	}
	if session.Guest {
		return ErrSession
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		c, err := session.account(tx)
		if err != nil {
			return err
		}
		c.Language = language
		return tx.Put(nameKey(c.Name), c, time.Time{})
	})
}

func (s Session) account(tx storage.Tx) (credential, error) {
	if _, err := s.current(tx); err != nil {
		return credential{}, err
	}
	var c credential
	ok, err := tx.Get(nameKey(s.Name), &c)
	if err != nil {
		return c, err
	}
	if !ok || s.Guest || s.ID != c.ID || c.SuspendUntil == PermanentSuspension {
		return credential{}, ErrSession
	}
	return c, nil
}
