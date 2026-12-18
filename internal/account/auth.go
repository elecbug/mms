package account

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/elecbug/mms/internal/storage"
	"golang.org/x/text/unicode/norm"
)

type Input struct {
	Name        string `json:"name"`
	Password    string `json:"password"`
	NewPassword string `json:"newPassword"`
	Invite      string `json:"invite"`
	Credential  string `json:"credential"`
}

type Grant struct {
	Session Session
	Token   string
}

func (s *Service) setPassword(ctx context.Context, c *credential, password string) error {
	if n := utf8.RuneCountInString(password); n < 10 || n > 128 || strings.TrimSpace(password) == "" {
		return ErrPassword
	}
	c.Salt = make([]byte, 16)
	rand.Read(c.Salt)
	hash, err := s.password(ctx, password, c.Salt)
	if err != nil {
		return err
	}
	c.PasswordHash = hash
	return nil
}

func (s *Service) checkPassword(ctx context.Context, name, password string) (credential, error) {
	if utf8.RuneCountInString(password) > 128 {
		return credential{}, ErrLogin
	}
	if err := s.Limit(ctx, "login:"+strings.ToLower(name), 12, 5*time.Minute); err != nil {
		return credential{}, err
	}
	var c credential
	found, err := s.db.Get(ctx, nameKey(name), &c)
	if err != nil {
		return credential{}, err
	}
	// Equal work for unknown names and Google-only accounts.
	if len(c.Salt) == 0 {
		c.Salt = make([]byte, 16)
	}
	hash, err := s.password(ctx, password, c.Salt)
	if err != nil {
		return credential{}, err
	}
	if !found || subtle.ConstantTimeCompare(hash, c.PasswordHash) != 1 {
		return credential{}, ErrLogin
	}
	return c, nil
}

// Authenticate always rotates the session. Password hashing and signature
// verification stay outside retryable database transactions.
func (s *Service) Authenticate(ctx context.Context, method string, in Input, oldToken, nonce string) (Grant, error) {
	in.Name = norm.NFC.String(strings.TrimSpace(in.Name))
	if method != "google" && !(method == "guest" && in.Name == "") && !validName.MatchString(in.Name) {
		return Grant{}, ErrName
	}
	base := credential{Identity: Identity{ID: randomID(), Name: in.Name}}
	lifetime := 30 * 24 * time.Hour
	switch method {
	case "guest":
		base.Guest = true
		if base.Name == "" {
			base.Name = "탐험가" + strings.ToUpper(digest(base.ID)[:4])
		}
		lifetime = 24 * time.Hour
	case "signup":
		if err := s.allowSignup(in.Invite); err != nil {
			return Grant{}, err
		}
		if err := s.setPassword(ctx, &base, in.Password); err != nil {
			return Grant{}, err
		}
	case "login":
		c, err := s.checkPassword(ctx, in.Name, in.Password)
		if err != nil {
			return Grant{}, err
		}
		base = c
	case "google":
		sub, err := s.googleSubject(ctx, in.Credential, nonce)
		if err != nil {
			return Grant{}, err
		}
		base.GoogleKey = "mms_google/" + digest(sub)
	default:
		return Grant{}, ErrLogin
	}

	grant := Grant{Token: randomID()}
	key := tokenKey(grant.Token)
	err := s.db.Run(ctx, func(tx storage.Tx) error {
		c, create := base, method == "signup"
		if method == "google" {
			if err := checkNonce(tx, nonce); err != nil {
				return err
			}
			found, err := tx.Get(c.GoogleKey, &c.Identity)
			if err != nil {
				return err
			}
			if !found {
				if s.options.SignupMode == "closed" {
					return ErrClosed
				}
				if in.Name == "" {
					return ErrGoogleName
				}
				if !validName.MatchString(in.Name) {
					return ErrName
				}
				if err := s.allowSignup(in.Invite); err != nil {
					return err
				}
				create = true
			}
		}
		if !c.Guest {
			if err := registerSession(tx, c, create, key, tokenKey(oldToken)); err != nil {
				return err
			}
		}
		if method == "google" {
			if err := consumeNonce(tx, nonce); err != nil {
				return err
			}
		}
		if oldToken != "" {
			if err := tx.Delete(tokenKey(oldToken)); err != nil {
				return err
			}
		}
		if method == "login" {
			if err := tx.Delete("mms_attempts/" + digest("login:"+strings.ToLower(in.Name))); err != nil {
				return err
			}
		}
		grant.Session = Session{Identity: c.Identity, Google: method == "google", ExpiresAt: time.Now().UTC().Add(lifetime), key: key}
		return tx.Put(key, grant.Session, grant.Session.ExpiresAt)
	})
	if err != nil {
		return Grant{}, err
	}
	return grant, nil
}

// Keep a bounded index of hashed session keys to support atomic revocation.
// Recheck the credential after hashing to reject a concurrent password change.
func registerSession(tx storage.Tx, c credential, create bool, key, oldKey string) error {
	name := nameKey(c.Name)
	var current credential
	ok, err := tx.Get(name, &current)
	if err != nil {
		return err
	}
	if create {
		if ok {
			return ErrTaken
		}
		if c.GoogleKey != "" {
			if err := tx.Put(c.GoogleKey, c.Identity, time.Time{}); err != nil {
				return err
			}
		}
		if err := tx.Put("mms_stats/"+c.ID, Stats{}, time.Time{}); err != nil {
			return err
		}
	} else {
		if !ok || current.ID != c.ID || current.GoogleKey != c.GoogleKey ||
			subtle.ConstantTimeCompare(c.PasswordHash, current.PasswordHash) != 1 {
			return ErrLogin
		}
		c = current
	}
	keys := slices.DeleteFunc(c.SessionKeys, func(k string) bool { return k == oldKey })
	if len(keys) >= 10 {
		if err := tx.Delete(keys[0]); err != nil {
			return err
		}
		keys = keys[1:]
	}
	c.SessionKeys = append(keys, key)
	return tx.Put(name, c, time.Time{})
}

func checkNonce(tx storage.Tx, nonce string) error {
	var used bool
	if found, err := tx.Get("mms_nonces/"+digest(nonce), &used); err != nil {
		return err
	} else if found {
		return ErrGoogle
	}
	return nil
}

func consumeNonce(tx storage.Tx, nonce string) error {
	return tx.Put("mms_nonces/"+digest(nonce), true, time.Now().Add(2*time.Hour))
}

// Manage requires fresh proof of control. Both operations revoke every device.
func (s *Service) Manage(ctx context.Context, method string, in Input, token, nonce string) error {
	session, err := s.Session(ctx, token)
	if err != nil {
		return err
	}
	if session.Guest || (method != "delete" && method != "password") || method == "password" && session.Google {
		return ErrSession
	}
	var proof credential
	if session.Google {
		sub, err := s.googleSubject(ctx, in.Credential, nonce)
		if err != nil {
			return err
		}
		proof.GoogleKey = "mms_google/" + digest(sub)
	} else {
		proof, err = s.checkPassword(ctx, session.Name, in.Password)
		if err != nil {
			return err
		}
	}
	var replacement credential
	if method == "password" {
		if err := s.setPassword(ctx, &replacement, in.NewPassword); err != nil {
			return err
		}
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		if err := session.Check(tx); err != nil {
			return err
		}
		name := nameKey(session.Name)
		var c credential
		ok, err := tx.Get(name, &c)
		if err != nil {
			return err
		}
		if !ok || c.ID != session.ID {
			return ErrSession
		}
		if session.Google {
			if c.GoogleKey != proof.GoogleKey {
				return ErrGoogle
			}
			if err := checkNonce(tx, nonce); err != nil {
				return err
			}
			if err := consumeNonce(tx, nonce); err != nil {
				return err
			}
		} else if proof.ID != c.ID || subtle.ConstantTimeCompare(proof.PasswordHash, c.PasswordHash) != 1 {
			return ErrLogin
		}
		for _, key := range c.SessionKeys {
			if err := tx.Delete(key); err != nil {
				return err
			}
		}
		if method == "password" {
			c.Salt, c.PasswordHash, c.SessionKeys = replacement.Salt, replacement.PasswordHash, nil
			return tx.Put(name, c, time.Time{})
		}
		if c.GoogleKey != "" {
			if err := tx.Delete(c.GoogleKey); err != nil {
				return err
			}
		}
		if err := tx.Delete("mms_stats/" + c.ID); err != nil {
			return err
		}
		return tx.Delete(name)
	})
}
