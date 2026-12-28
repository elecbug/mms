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
	OfferLink     bool     `json:"offerLink,omitempty"`
	Avatar        Avatar   `json:"avatar"`
	Wardrobe      Wardrobe `json:"wardrobe,omitempty"`
	Name          string   `json:"name"`
	Item          string   `json:"item,omitempty"`
	Text          string   `json:"text,omitempty"`
	IncludeGuests bool     `json:"includeGuests,omitempty"`
	Live          bool     `json:"live,omitempty"`
	Password      string   `json:"password"`
	NewPassword   string   `json:"newPassword"`
	Invite        string   `json:"invite"`
	Credential    string   `json:"credential"`
	Intent        string   `json:"intent"`
	Proof         string   `json:"proof"`
	Language      string   `json:"language"`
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

func clearLoginAttempts(tx storage.Tx, name string) error {
	return tx.Delete("mms_attempts/" + digest("login:"+strings.ToLower(name)))
}

// Password hashing stays outside retryable transactions. Re-read the account
// in the transaction before rotating a session or making an account change.
func (s *Service) Authenticate(ctx context.Context, method string, in Input, oldToken, secret string) (Grant, error) {
	in.Name = norm.NFC.String(strings.TrimSpace(in.Name))
	if method != "google" && method != "continue" && !(method == "guest" && in.Name == "") && !validName.MatchString(in.Name) {
		return Grant{}, ErrName
	}
	if err := in.Wardrobe.check(in.Avatar, nil, false); err != nil {
		return Grant{}, err
	}
	base := credential{Identity: Identity{ID: randomID(), Name: in.Name, Avatar: in.Avatar}}
	lifetime := 30 * 24 * time.Hour
	switch method {
	case "guest":
		base.Guest = true
		if base.Name == "" {
			prefix := "탐험가"
			if in.Language == "en" {
				prefix = "Explorer"
			}
			base.Name = prefix + strings.ToUpper(digest(base.ID)[:4])
		}
		lifetime = 24 * time.Hour
	case "signup":
		// Older clients submit a name and password after Google verification.
		if err := s.allowSignup(in.Invite); err != nil {
			return Grant{}, err
		}
		if s.options.GoogleClientID == "" {
			return Grant{}, ErrGoogleDisabled
		}
		if in.Proof == "" || secret == "" {
			return Grant{}, ErrGoogle
		}
		if err := s.setPassword(ctx, &base, in.Password); err != nil {
			return Grant{}, err
		}
	case "setup":
		if len(oldToken) != 43 || len(secret) != 43 || len(in.Proof) != 43 {
			return Grant{}, ErrGoogle
		}
		if err := s.setPassword(ctx, &base, in.NewPassword); err != nil {
			return Grant{}, err
		}
	case "login", "link-login":
		if method == "link-login" && (secret == "" || in.Proof == "") {
			return Grant{}, ErrGoogle
		}
		c, err := s.checkPassword(ctx, in.Name, in.Password)
		if err != nil {
			return Grant{}, err
		}
		base = c
	case "google", "continue":
		// Only a new, verified "continue" identity may register here.
	default:
		return Grant{}, ErrLogin
	}
	grant := Grant{Token: randomID()}
	key := tokenKey(grant.Token)
	err := s.db.Run(ctx, func(tx storage.Tx) error {
		c := base
		switch method {
		case "signup", "continue", "google", "setup":
			intent := method
			if method == "google" {
				intent = "login"
			}
			g, err := s.proof(tx, intent, oldToken, secret, in.Proof)
			if err != nil {
				return err
			}
			// A receipt issued for an existing account must never create a
			// replacement, even if that account was deleted in the meantime.
			if method == "signup" || (method == "continue" && g.Target == "") {
				c.AutoName = method == "continue"
				if err := s.register(tx, &c, g, in); err != nil {
					return err
				}
				break
			}
			c, err = g.member(tx)
			if err != nil {
				return err
			}
			if err := s.checkEquipment(&c, tx.Get); err != nil {
				return err
			}
			if method == "setup" {
				if g.Owner != c.ID || len(c.PasswordHash) != 0 {
					return ErrGoogleExpired
				}
				if err := c.setupLogin(tx, base, g.SessionKey); err != nil {
					return err
				}
			}
		case "login", "link-login":
			var current credential
			ok, err := tx.Get(nameKey(base.Name), &current)
			if err != nil {
				return err
			}
			if !ok || !samePassword(base, current) {
				return ErrLogin
			}
			c = current
			if err := s.checkEquipment(&c, tx.Get); err != nil {
				return err
			}
			if method == "link-login" {
				g, err := s.proof(tx, "link-login", oldToken, secret, in.Proof)
				if err != nil {
					return err
				}
				// Only an authenticated member can replace an existing binding.
				if c.GoogleKey != "" {
					return ErrGoogleLinked
				}
				if !g.Started.After(c.ChangedAt) {
					return ErrGoogleExpired
				}
				if err := g.available(tx); err != nil {
					return err
				}
				if err := c.bind(tx, g); err != nil {
					return err
				}
				if err := c.revoke(tx, ""); err != nil {
					return err
				}
			}
		}
		if !c.Guest {
			if c.suspended() {
				return ErrSuspended
			}
			// This may read other sessions on login, before any writes.
			// Signup, first links and login setup have no other devices left.
			if err := c.addSession(tx, tokenKey(oldToken), key); err != nil {
				return err
			}
			if err := tx.Put(nameKey(c.Name), c, time.Time{}); err != nil {
				return err
			}
		}
		if method == "login" || method == "link-login" || method == "signup" || method == "setup" {
			if err := clearLoginAttempts(tx, c.Name); err != nil {
				return err
			}
		}
		if method != "guest" && method != "login" {
			if err := tx.Delete(nonceKey(secret)); err != nil {
				return err
			}
		}
		if oldToken != "" {
			if err := tx.Delete(tokenKey(oldToken)); err != nil {
				return err
			}
		}
		grant.Session = Session{Identity: c.Identity, ExpiresAt: time.Now().UTC().Add(lifetime), key: key}
		grant.Session.apply(c)
		return grant.Session.save(tx)
	})
	if err != nil {
		return Grant{}, err
	}
	return grant, nil
}

func (s *Service) register(tx storage.Tx, c *credential, g googleChallenge, in Input) error {
	// Named signups were checked before hashing. For Google sign-in we
	// only know whether signup is needed after resolving the receipt.
	if c.AutoName {
		if err := s.allowSignup(in.Invite); err != nil {
			return err
		}
	}
	if in.Language == "" {
		in.Language = "auto"
	}
	if !validLanguage(in.Language) {
		return ErrLanguage
	}
	c.Language = in.Language
	if err := g.available(tx); err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		if c.AutoName {
			// Never turn a Google address, subject or guest nickname into a
			// public name. Reserve it under the same rules as a chosen ID.
			c.Name = "Cat-" + strings.ToUpper(digest(randomID())[:8])
		}
		if taken, err := tx.Get(nameKey(c.Name), &struct{}{}); err != nil {
			return err
		} else if !taken {
			break
		}
		if !c.AutoName || attempt >= 4 {
			return ErrTaken
		}
	}
	if err := startInbox(tx, c.ID); err != nil {
		return err
	}
	if err := c.bind(tx, g); err != nil {
		return err
	}
	c.ChangedAt = time.Now().UTC()
	return tx.Put("mms_stats/"+c.ID, Stats{Coins: new(startingCoins), Wardrobe: in.Wardrobe}, time.Time{})
}

// A Google-only member can choose a public login ID once. Move the name
// record atomically while keeping all data keyed by the immutable account ID.
func (c *credential) setupLogin(tx storage.Tx, login credential, currentKey string) error {
	oldKey, newKey := nameKey(c.Name), nameKey(login.Name)
	if oldKey != newKey {
		if taken, err := tx.Get(newKey, &struct{}{}); err != nil {
			return err
		} else if taken {
			return ErrTaken
		}
		if err := tx.Delete(oldKey); err != nil {
			return err
		}
		if err := tx.Put(memberIndexKey(c.ID), newKey, time.Time{}); err != nil {
			return err
		}
	}
	c.Name, c.AutoName = login.Name, false
	c.Salt, c.PasswordHash = login.Salt, login.PasswordHash
	if err := c.saveGoogleOwner(tx); err != nil {
		return err
	}
	// Authenticate rotates and deletes the current session itself.
	return c.revoke(tx, currentKey)
}

func (s *Session) save(tx storage.Tx) error {
	if s.Guest && !s.GuestIndexed {
		// The ephemeral ID identifies exactly one guest session. A display
		// name can be shared by several guests or a registered member.
		if err := tx.Put(guestIndexKey(s.ID), s.key, s.ExpiresAt); err != nil {
			return err
		}
		s.GuestIndexed = true
	}
	return tx.Put(s.key, *s, s.ExpiresAt)
}

// Logout, expiry or switching accounts can leave inactive keys in the
// bounded revocation index. Check for a vacant slot only at capacity.
func (c *credential) addSession(tx storage.Tx, oldKey, key string) error {
	const maxDevices = 10
	keys := slices.DeleteFunc(c.SessionKeys, func(k string) bool { return k == oldKey })
	if len(keys) >= maxDevices {
		for i, k := range keys {
			var device Session
			found, err := tx.Get(k, &device)
			if err != nil {
				return err
			}
			if !found || device.ID != c.ID || !time.Now().Before(device.ExpiresAt) {
				keys = slices.Delete(keys, i, i+1)
				break
			}
		}
		if len(keys) >= maxDevices {
			if err := tx.Delete(keys[0]); err != nil {
				return err
			}
			keys = keys[1:]
		}
	}
	c.SessionKeys = append(keys, key)
	return nil
}

func samePassword(a, b credential) bool {
	return a.ID == b.ID && len(a.PasswordHash) > 0 && subtle.ConstantTimeCompare(a.PasswordHash, b.PasswordHash) == 1
}

func (c *credential) revoke(tx storage.Tx, keep string) error {
	for _, key := range c.SessionKeys {
		if key != keep {
			if err := tx.Delete(key); err != nil {
				return err
			}
		}
	}
	c.SessionKeys = nil
	if keep != "" {
		c.SessionKeys = []string{keep}
	}
	c.ChangedAt = time.Now().UTC()
	return nil
}

// Manage requires current credentials. A first link and a replacement need
// the account password AND fresh Google proof. A recovered password can also
// be the first password of a legacy Google-only account.
func (s *Service) Manage(ctx context.Context, method string, in Input, token, secret string) error {
	if method == "reset" {
		return s.resetPassword(ctx, in, token, secret)
	}
	session, err := s.Session(ctx, token)
	if err != nil {
		return err
	}
	if session.Guest || (method != "link" && method != "password" && method != "delete") {
		return ErrSession
	}
	googleDelete := method == "delete" && in.Proof != ""
	var proof, replacement credential
	if !googleDelete {
		proof, err = s.checkPassword(ctx, session.Name, in.Password)
		if err != nil {
			return err
		}
	}
	if method == "password" {
		if err := s.setPassword(ctx, &replacement, in.NewPassword); err != nil {
			return err
		}
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		c, err := session.account(tx)
		if err != nil {
			return err
		}
		if !googleDelete && !samePassword(proof, c) {
			return ErrLogin
		}
		if method == "link" || googleDelete {
			g, err := s.proof(tx, method, token, secret, in.Proof)
			if err != nil {
				return err
			}
			if g.Owner != c.ID || !g.Started.After(c.ChangedAt) {
				return ErrGoogleExpired
			}
			if googleDelete {
				if _, err := g.member(tx); err != nil {
					return err
				}
			} else {
				if err := g.available(tx); err != nil {
					return err
				}
				if err := c.bind(tx, g); err != nil {
					return err
				}
			}
			if err := tx.Delete(nonceKey(secret)); err != nil {
				return err
			}
		}
		var keep string
		if method == "link" {
			keep = session.key
		}
		if err := c.revoke(tx, keep); err != nil {
			return err
		}
		if err := clearLoginAttempts(tx, c.Name); err != nil {
			return err
		}
		if method == "delete" {
			for _, key := range []string{c.GoogleKey, c.EmailKey, "mms_stats/" + c.ID, "mms_chat_blocks/" + c.ID, memberIndexKey(c.ID), inboxKey(c.ID), nameKey(c.Name)} {
				if key != "" {
					if err := tx.Delete(key); err != nil {
						return err
					}
				}
			}
			return nil
		}
		if method == "password" {
			c.Salt, c.PasswordHash = replacement.Salt, replacement.PasswordHash
		}
		return tx.Put(nameKey(c.Name), c, time.Time{})
	})
}

func (s *Service) resetPassword(ctx context.Context, in Input, token, secret string) error {
	if secret == "" || in.Proof == "" {
		return ErrGoogleExpired
	}
	var replacement credential
	if err := s.setPassword(ctx, &replacement, in.NewPassword); err != nil {
		return err
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		g, err := s.proof(tx, "recover", token, secret, in.Proof)
		if err != nil {
			return err
		}
		c, err := g.member(tx)
		if err != nil {
			return err
		}
		if c.AutoName {
			return ErrSetupRequired
		}
		if err := c.revoke(tx, ""); err != nil {
			return err
		}
		c.Salt, c.PasswordHash = replacement.Salt, replacement.PasswordHash
		if err := tx.Delete(nonceKey(secret)); err != nil {
			return err
		}
		if token != "" && g.Owner == "" {
			if err := tx.Delete(tokenKey(token)); err != nil {
				return err
			}
		}
		if err := clearLoginAttempts(tx, c.Name); err != nil {
			return err
		}
		return tx.Put(nameKey(c.Name), c, time.Time{})
	})
}
