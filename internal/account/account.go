// Package account manages opaque browser sessions and player accounts.
package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/elecbug/mms/internal/storage"
	"golang.org/x/crypto/argon2"
	"google.golang.org/api/idtoken"
)

var (
	ErrSession    = errors.New("로그인이 만료됐어요. 다시 접속해 주세요.")
	ErrName       = errors.New("닉네임은 한글, 영문, 숫자, _ 또는 -로 2~16자까지 쓸 수 있어요.")
	ErrTaken      = errors.New("이미 사용 중인 닉네임이에요.")
	ErrPassword   = errors.New("비밀번호는 10~128자로 입력해 주세요.")
	ErrLogin      = errors.New("닉네임이나 비밀번호가 맞지 않아요.")
	ErrGoogle     = errors.New("Google 인증을 다시 시도해 주세요.")
	ErrGoogleName = errors.New("이 계정으로 사용할 닉네임을 정해 주세요.")
	ErrClosed     = errors.New("지금은 신규 가입을 받지 않아요.")
	ErrInvite     = errors.New("초대 코드를 확인해 주세요.")
	ErrLimit      = errors.New("시도가 너무 많아요. 잠시 후 다시 시도해 주세요.")

	validName   = regexp.MustCompile(`^[가-힣a-zA-Z0-9_-]{2,16}$`)
	validInvite = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)
	validClient = regexp.MustCompile(`^[0-9]+-[a-zA-Z0-9_-]+\.apps\.googleusercontent\.com$`)
)

type Options struct {
	SignupMode     string
	InviteCode     string
	GoogleClientID string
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
	return nil
}

type Service struct {
	db        storage.DB
	options   Options
	hashSlots chan struct{}
	verify    func(context.Context, string, string) (*idtoken.Payload, error)
}

func New(db storage.DB, options Options) *Service {
	return &Service{db: db, options: options, hashSlots: make(chan struct{}, 4), verify: idtoken.Validate}
}

type Identity struct {
	ID    string
	Name  string
	Guest bool
}

type Session struct {
	Identity
	Google    bool
	ExpiresAt time.Time
	key       string
}

// Credentials are never part of a session or profile response.
type credential struct {
	Identity
	Salt         []byte
	PasswordHash []byte
	GoogleKey    string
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

func (s *Service) Session(ctx context.Context, token string) (Session, error) {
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
	return session, nil
}

// Check also invalidates already-open sockets after a logout on another tab.
func (s Session) Check(tx storage.Tx) error {
	var current Session
	if s.key == "" {
		return ErrSession
	}
	ok, err := tx.Get(s.key, &current)
	if err != nil {
		return err
	}
	if !ok || s.ID != current.ID || !time.Now().Before(current.ExpiresAt) {
		return ErrSession
	}
	return nil
}

// WatchRevocation also observes logout and password changes made through a
// different server, even when this socket is idle. Do not rely on TTL removal
// to close a connection at its expiration time.
func (s Session) WatchRevocation(ctx context.Context, db storage.DB) error {
	ctx, cancel := context.WithDeadline(ctx, s.ExpiresAt)
	defer cancel()
	err := db.Watch(ctx, s.key, func(data []byte) error {
		if data == nil {
			return ErrSession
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

func GoogleNonce() string { return randomID() }

func (s *Service) googleSubject(ctx context.Context, token, nonce string) (string, error) {
	if s.options.GoogleClientID == "" || len(nonce) != 43 || token == "" {
		return "", ErrGoogle
	}
	payload, err := s.verify(ctx, token, s.options.GoogleClientID)
	if err != nil || payload.Subject == "" || payload.Audience != s.options.GoogleClientID ||
		(payload.Issuer != "accounts.google.com" && payload.Issuer != "https://accounts.google.com") ||
		payload.Claims["nonce"] != nonce || payload.Expires <= time.Now().Unix() || payload.IssuedAt > time.Now().Unix()+60 ||
		payload.IssuedAt < time.Now().Add(-10*time.Minute).Unix() {
		return "", ErrGoogle
	}
	return payload.Subject, nil
}
