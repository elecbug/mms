package account

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

const GoogleLifetime = 10 * time.Minute

// The challenge requires both the host-only cookie and an intent-specific
// nonce signed by Google. The final action also needs a short-lived receipt
// held by that form, so two tabs cannot silently exchange Google accounts.
type googleChallenge struct {
	Intent, SessionKey, Owner            string
	Started                              time.Time
	GoogleKey, EmailKey, Target, Receipt string
}

// Keep lookup records independent of settings that can change at any time.
type googleOwner struct{ ID, Name string }

type GoogleCheck struct {
	NewAccount bool   `json:"newAccount,omitempty"`
	Unlinked   bool   `json:"unlinked,omitempty"`
	Proof      string `json:"proof"`
	Email      string `json:"email"`
	Name       string `json:"name,omitempty"`
}

func nonceKey(secret string) string            { return "mms_nonces/" + digest(secret) }
func googleNonce(intent, secret string) string { return digest(intent + "\x00" + secret) }

func (s *Service) BeginGoogle(ctx context.Context, intent, token string) (secret, nonce string, err error) {
	if s.options.GoogleClientID == "" {
		return "", "", ErrGoogleDisabled
	}
	c := googleChallenge{Intent: intent, Started: time.Now().UTC(), SessionKey: tokenKey(token)}
	switch intent {
	case "signup":
		if s.options.SignupMode == "closed" {
			return "", "", ErrClosed
		}
	case "login", "continue":
	case "link", "delete", "recover", "setup":
		session, err := s.Session(ctx, token)
		if err != nil && !errors.Is(err, ErrSession) {
			return "", "", err
		}
		if err == nil && !session.Guest {
			if intent == "setup" && (!session.Google || session.HasPassword) {
				return "", "", ErrGoogle
			}
			c.Owner = session.ID
		} else if intent != "recover" {
			return "", "", ErrSession
		}
	default:
		return "", "", ErrGoogle
	}
	secret = randomID()
	err = s.db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(nonceKey(secret), c, c.Started.Add(GoogleLifetime))
	})
	return secret, googleNonce(intent, secret), err
}

func loadChallenge(tx storage.Tx, intent, token, secret, proof string) (googleChallenge, error) {
	var c googleChallenge
	if len(secret) != 43 {
		return c, ErrGoogleExpired
	}
	ok, err := tx.Get(nonceKey(secret), &c)
	if err != nil {
		return c, err
	}
	if !ok || c.Intent != intent || c.SessionKey != tokenKey(token) || !time.Now().Before(c.Started.Add(GoogleLifetime)) {
		return c, ErrGoogleExpired
	}
	if c.Owner != "" {
		session := Session{Identity: Identity{ID: c.Owner}, key: c.SessionKey}
		if err := session.Check(tx); err != nil {
			return c, err
		}
	}
	if proof == "" {
		if c.Receipt != "" {
			return c, ErrGoogleExpired
		}
	} else if len(proof) != 43 || subtle.ConstantTimeCompare([]byte(digest(proof)), []byte(c.Receipt)) != 1 {
		return c, ErrGoogleExpired
	}
	return c, nil
}

func (s *Service) proof(tx storage.Tx, intent, token, secret, proof string) (googleChallenge, error) {
	if s.options.GoogleClientID == "" {
		return googleChallenge{}, ErrGoogleDisabled
	}
	if proof == "" {
		return googleChallenge{}, ErrGoogle
	}
	return loadChallenge(tx, intent, token, secret, proof)
}

// VerifyGoogle exchanges a signed ID token for a one-use receipt. Neither the
// token nor the email address is persisted. An email never selects an account.
func (s *Service) VerifyGoogle(ctx context.Context, in Input, token, secret string) (GoogleCheck, error) {
	if s.options.GoogleClientID == "" {
		return GoogleCheck{}, ErrGoogleDisabled
	}
	if len(secret) != 43 || in.Credential == "" {
		return GoogleCheck{}, ErrGoogle
	}
	p, err := s.verify(ctx, in.Credential, s.options.GoogleClientID)
	now := time.Now()
	if err != nil || p == nil || p.Subject == "" || len(p.Subject) > 255 ||
		p.Audience != s.options.GoogleClientID ||
		(p.Issuer != "accounts.google.com" && p.Issuer != "https://accounts.google.com") ||
		p.Expires <= now.Unix() || p.IssuedAt > now.Unix()+60 || p.IssuedAt < now.Add(-GoogleLifetime).Unix() {
		return GoogleCheck{}, ErrGoogle
	}
	nonce, _ := p.Claims["nonce"].(string)
	if subtle.ConstantTimeCompare([]byte(nonce), []byte(googleNonce(in.Intent, secret))) != 1 {
		return GoogleCheck{}, ErrGoogle
	}
	email, _ := p.Claims["email"].(string)
	email = strings.ToLower(email)
	verified, _ := p.Claims["email_verified"].(bool)
	hd, _ := p.Claims["hd"].(string)
	addr, err := mail.ParseAddress(email)
	if !verified || len(email) > 254 || err != nil || addr.Address != email {
		return GoogleCheck{}, ErrGoogleEmail
	}
	// Require a Google-managed address for new bindings. Existing bindings
	// authenticate by immutable subject, including legacy Google-only members.
	binding := in.Intent == "signup" || in.Intent == "link"
	managed := strings.HasSuffix(email, "@gmail.com") || strings.TrimSpace(hd) != ""
	if binding && !managed {
		return GoogleCheck{}, ErrGoogleEmail
	}
	check := GoogleCheck{Proof: randomID(), Email: email}
	err = s.db.Run(ctx, func(tx storage.Tx) error {
		c, err := loadChallenge(tx, in.Intent, token, secret, "")
		if err != nil {
			return err
		}
		if p.IssuedAt < c.Started.Unix() || p.Expires <= time.Now().Unix() {
			return ErrGoogleExpired
		}
		c.GoogleKey = "mms_google/" + digest(p.Subject)
		c.EmailKey = "mms_google/email-" + digest(email)
		c.Receipt = digest(check.Proof)
		// Firestore can retry this callback. Only return the final attempt's
		// resolution of the Google subject.
		check.Name, check.Unlinked, check.NewAccount = "", false, false
		if !binding {
			member, err := c.member(tx)
			switch {
			case err == nil:
				if in.Intent == "recover" && member.AutoName {
					return ErrSetupRequired
				}
				c.Target, check.Name = member.ID, member.Name
			case in.Intent == "continue" && errors.Is(err, ErrGoogleUnknown):
				if s.options.SignupMode == "closed" {
					return ErrClosed
				}
				if !managed {
					return ErrGoogleEmail
				}
				check.NewAccount = true
			case in.Intent == "login" && in.OfferLink && errors.Is(err, ErrGoogleUnknown):
				if !managed {
					return ErrGoogleEmail
				}
				// A first-link receipt cannot log in, register, recover a
				// password or replace an existing Google account.
				c.Intent, check.Unlinked = "link-login", true
			default:
				return err
			}
		}
		if binding || check.Unlinked || check.NewAccount {
			if err := c.available(tx); err != nil {
				return err
			}
		}
		return tx.Put(nonceKey(secret), c, c.Started.Add(GoogleLifetime))
	})
	if err != nil {
		return GoogleCheck{}, err
	}
	return check, nil
}

// Re-read the binding inside the final transaction. A password reset,
// replacement, deletion or re-registration invalidates an earlier receipt.
func (g googleChallenge) member(tx storage.Tx) (credential, error) {
	var identity googleOwner
	var c credential
	ok, err := tx.Get(g.GoogleKey, &identity)
	if err != nil {
		return c, err
	}
	if !ok || (g.Owner != "" && g.Owner != identity.ID) || (g.Target != "" && g.Target != identity.ID) {
		return c, ErrGoogleUnknown
	}
	ok, err = tx.Get(nameKey(identity.Name), &c)
	if err != nil {
		return c, err
	}
	if !ok || c.ID != identity.ID || c.GoogleKey != g.GoogleKey {
		return credential{}, ErrGoogleUnknown
	}
	if !g.Started.After(c.ChangedAt) {
		return credential{}, ErrGoogleExpired
	}
	return c, nil
}

func (g googleChallenge) available(tx storage.Tx) error {
	for _, key := range []string{g.GoogleKey, g.EmailKey} {
		var owner googleOwner
		found, err := tx.Get(key, &owner)
		if err != nil {
			return err
		}
		if found && (g.Owner == "" || owner.ID != g.Owner) {
			return ErrGoogleTaken
		}
	}
	return nil
}

// Call available before the first write in the transaction (Firestore).
func (c *credential) bind(tx storage.Tx, g googleChallenge) error {
	for _, key := range []string{c.GoogleKey, c.EmailKey} {
		if key != "" && key != g.GoogleKey && key != g.EmailKey {
			if err := tx.Delete(key); err != nil {
				return err
			}
		}
	}
	c.GoogleKey, c.EmailKey = g.GoogleKey, g.EmailKey
	return c.saveGoogleOwner(tx)
}

// Keep both lookup records in sync when a member chooses a login ID.
func (c credential) saveGoogleOwner(tx storage.Tx) error {
	for _, key := range []string{c.GoogleKey, c.EmailKey} {
		if key == "" {
			continue
		}
		if err := tx.Put(key, googleOwner{ID: c.ID, Name: c.Name}, time.Time{}); err != nil {
			return err
		}
	}
	return nil
}
