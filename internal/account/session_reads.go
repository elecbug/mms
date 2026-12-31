package account

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

// Paths are only a prediction for the next batch, never proof of access.
// Guests and permanently locked members need no inbox or profile reads.
type sessionPaths struct{ owner, inbox, stats string }

func (s Session) sessionPaths() sessionPaths {
	var p sessionPaths
	if !s.Guest {
		p.owner = nameKey(s.Name)
		if s.SuspendUntil != PermanentSuspension {
			p.inbox = inboxKey(s.ID)
			p.stats = "mms_stats/" + s.ID
		}
	}
	return p
}

// Retain only document paths, indexed by the hashed session key. Rotate
// lazily so the server never needs a background task between requests.
const sessionHintLimit = 512

type sessionHints struct {
	mu    sync.Mutex
	reset time.Time
	paths map[string]sessionPaths
}

func (h *sessionHints) lookup(key string) (sessionPaths, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if now := time.Now(); !now.Before(h.reset) {
		clear(h.paths)
		h.reset = now.Add(time.Minute)
	}
	p, ok := h.paths[key]
	return p, ok
}

func (h *sessionHints) remember(key string, p sessionPaths) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.paths == nil {
		h.paths = make(map[string]sessionPaths)
	}
	if len(h.paths) < sessionHintLimit {
		h.paths[key] = p
	}
}

func (h *sessionHints) forget(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.paths, key)
}

// sessionRecord checks the browser record. Members must also be checked
// against the owning credential before returning any account data.
func (s *Service) sessionRecord(ctx context.Context, key string) (Session, error) {
	var session Session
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

// readSession always verifies the current device and member ownership.
// A recent path hint lets one read include both records. An optional
// caller can add related documents to the batch, but must supply fresh
// destinations on each attempt and discard them if validation fails.
func (s *Service) readSession(ctx context.Context, token string, related func(sessionPaths, map[string]any)) (Session, *credential, error) {
	if len(token) != 43 {
		return Session{}, nil, ErrSession
	}
	key := tokenKey(token)
	paths, predicted := s.hints.lookup(key)
	for {
		var current Session
		read := make(map[string]any)
		if predicted {
			read[key] = &current
		} else {
			session, err := s.sessionRecord(ctx, key)
			if err != nil {
				return Session{}, nil, err
			}
			current = session
			paths = current.sessionPaths()
		}
		var owner *credential
		if paths.owner != "" {
			owner = &credential{}
			read[paths.owner] = owner
		}
		if related != nil {
			related(paths, read)
		}
		if len(read) > 0 {
			if err := s.db.GetAll(ctx, read); err != nil {
				return Session{}, nil, err
			}
		}
		if !time.Now().Before(current.ExpiresAt) {
			s.hints.forget(key)
			return Session{}, nil, ErrSession
		}
		if predicted && (current.sessionPaths() != paths || current.Guest && !current.GuestIndexed) {
			// Rediscover once after a role, identity or lock change.
			s.hints.forget(key)
			predicted = false
			continue
		}
		current.key = key
		if !current.Guest && (owner == nil || !current.belongsTo(owner)) {
			s.hints.forget(key)
			return Session{}, nil, ErrSession
		}
		if !predicted {
			s.hints.remember(key, paths)
		}
		return current, owner, nil
	}
}

// Read the device and its current owner in the transaction that uses them.
// A predicted path is only a way to save a round trip. Never use its
// contents if the device points elsewhere, including on a transaction retry.
func sessionForUpdate(tx storage.Tx, key, predicted string) (Session, *credential, error) {
	if key == "" {
		return Session{}, nil, ErrSession
	}
	var device Session
	var owner credential
	read := map[string]any{key: &device}
	if predicted != "" {
		read[predicted] = &owner
	}
	if err := tx.GetAll(read); err != nil {
		return Session{}, nil, err
	}
	if !time.Now().Before(device.ExpiresAt) {
		return Session{}, nil, ErrSession
	}
	device.key = key
	if device.Guest {
		return device, nil, nil
	}
	if actual := nameKey(device.Name); actual != predicted {
		owner = credential{}
		if _, err := tx.Get(actual, &owner); err != nil {
			return Session{}, nil, err
		}
	}
	if !device.belongsTo(&owner) {
		return Session{}, nil, ErrSession
	}
	return device, &owner, nil
}

// Use for operations that can authenticate inside their existing transaction.
// Lobby updates are available during temporary suspensions. Administration
// always requires an active member and the configured, stable account ID.
func (s *Service) updateSession(ctx context.Context, token string, adminOnly bool, action func(storage.Tx, Session, *credential) error) error {
	if len(token) != 43 {
		return ErrSession
	}
	key := tokenKey(token)
	hint, known := s.hints.lookup(key)
	if !adminOnly {
		// Language and outfit saves can arrive together from separate tabs.
		// The hint only selects a queue. Always verify both records after
		// the wait, even if this device has switched or signed out.
		target := hint.owner
		if target == "" {
			target = key
		}
		release, err := storage.LockWriter(ctx, &s.settingsWriters, target)
		if err != nil {
			return err
		}
		defer release()
	}
	var paths sessionPaths
	err := s.db.Run(ctx, func(tx storage.Tx) error {
		device, owner, err := sessionForUpdate(tx, key, hint.owner)
		if err != nil {
			return err
		}
		if adminOnly {
			if device.suspended() || owner != nil && owner.suspended() {
				return ErrSession
			}
			if owner == nil || !s.IsAdmin(owner.Identity) {
				return ErrAdmin
			}
		} else if device.SuspendUntil == PermanentSuspension || owner != nil && owner.SuspendUntil == PermanentSuspension {
			return ErrSuspended
		}
		paths = device.sessionPaths()
		return action(tx, device, owner)
	})
	if err == nil && (!known || hint != paths) {
		s.hints.remember(key, paths)
	} else if err == ErrSession {
		s.hints.forget(key)
	}
	return err
}
