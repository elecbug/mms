package transport

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

const (
	onlineWindow = 90 * time.Second
	onlineSync   = 10 * time.Second
	onlineKey    = "mms_presence/online"
	// Bound both the local cache and the size of the shared JSON document.
	onlineLimit = 10000
)

// Cloud Run may route every heartbeat to a different instance. Merge activity
// by an anonymous browser key, never by adding instance totals. The shared
// document is refreshed on demand, at most once per interval per instance.
type presence struct {
	writers  sync.Map
	seen     map[string]int64
	nextSync time.Time
	lastErr  error
}

func (p *presence) visit(ctx context.Context, db storage.DB, key string, now time.Time) (int, error) {
	release, err := storage.LockWriter(ctx, &p.writers, onlineKey)
	if err != nil {
		return 0, err
	}
	defer release()
	if p.seen == nil {
		p.seen = make(map[string]int64)
	}
	cutoff := now.Add(-onlineWindow).Unix()
	expired := func(_ string, seen int64) bool { return seen <= cutoff }
	// Make room for this visitor before checking the limit. Only sweep
	// on sync so a full cache doesn't turn every heartbeat into a scan.
	if len(p.seen) >= onlineLimit && !now.Before(p.nextSync) {
		maps.DeleteFunc(p.seen, expired)
	}
	previous, known := p.seen[key]
	if known || len(p.seen) < onlineLimit {
		p.seen[key] = max(previous, now.Unix())
	}
	if now.Before(p.nextSync) {
		return len(p.seen), p.lastErr
	}

	var merged map[string]int64
	err = db.Run(ctx, func(tx storage.Tx) error {
		// Start over if Firestore retries this transaction.
		merged = make(map[string]int64)
		if _, err := tx.Get(onlineKey, &merged); err != nil {
			return err
		}
		size := len(merged)
		maps.DeleteFunc(merged, expired)
		changed := len(merged) != size
		for id, seen := range p.seen {
			if seen > cutoff && seen > merged[id] && (merged[id] != 0 || len(merged) < onlineLimit) {
				merged[id] = seen
				changed = true
			}
		}
		// Another instance may already have recorded this browser in
		// the same second. The shared window already covers that visit.
		if !changed {
			return nil
		}
		return tx.Put(onlineKey, merged, now.Add(onlineWindow))
	})
	// A closing tab can cancel an in-flight merge. Do not cache its
	// request error or add an unconfirmed visitor to the next merge.
	if err != nil && ctx.Err() == context.Canceled {
		if known {
			p.seen[key] = previous
		} else {
			delete(p.seen, key)
		}
		return 0, ctx.Err()
	}
	p.lastErr = err
	p.nextSync = now.Add(onlineSync)
	if p.lastErr == nil {
		p.seen = merged
	}
	return len(p.seen), p.lastErr
}

func (s *Server) online(w http.ResponseWriter, r *http.Request) {
	if !s.origin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	n, err := s.visit(w, r)
	if err != nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]int{"online": n})
}

// Both callers check the origin before refreshing the same anonymous key.
func (s *Server) visit(w http.ResponseWriter, r *http.Request) (int, error) {
	// The short-lived cookie spans tabs and survives sign-in or sign-out.
	// No account ID, session token, name or IP enters the presence record.
	now := time.Now()
	browser := s.cookie(r, "presence")
	if len(browser) < 22 || len(browser) > 64 {
		browser = rand.Text()
	}
	s.setCookie(w, "presence", browser, now.Add(onlineWindow))
	sum := sha256.Sum256([]byte(browser))
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	return s.presence.visit(ctx, s.db, hex.EncodeToString(sum[:8]), now)
}

// The hint is a header so older revisions can ignore it without rejecting
// the notification JSON. A failed count must never suppress a valid reply.
func (s *Server) notificationResponse(w http.ResponseWriter, r *http.Request, reply any) {
	if r.Header.Get("X-MMS-Presence") == "1" {
		if n, err := s.visit(w, r); err == nil {
			w.Header().Set("X-MMS-Online", strconv.Itoa(n))
		}
	}
	jsonResponse(w, http.StatusOK, reply)
}
