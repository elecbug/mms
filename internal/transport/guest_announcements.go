package transport

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/account"
)

// One database subscription serves all visible guest tabs on this instance.
// It runs only while there are listeners. No visitor identity is stored.
type guestBroadcast struct {
	mu   sync.Mutex
	feed *guestFeed
}

type guestFeed struct {
	clients map[chan []account.InboxEntry]struct{}
	active  []account.InboxEntry // timed public posts and recent removals
	ready   bool
	cancel  context.CancelFunc
	done    chan struct{}
}

func (s *Server) guestEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "expected GET", http.StatusMethodNotAllowed)
		return
	}
	// Require a same-origin app request, even for a visitor without a cookie.
	if r.Header.Get(sessionHeader) == "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !s.sessionMatches(w, r) {
		return
	}

	// Visitors need no cookie, but an authenticated permanent suspension
	// also applies to the public stream used by the lobby.
	if token := s.cookie(r, "session"); token != "" {
		err := runWithTimeout(r.Context(), func(ctx context.Context) error {
			_, err := s.accounts.LobbyAccess(ctx, token)
			return err
		})
		if err != nil && !errors.Is(err, account.ErrSession) {
			apiError(w, err)
			return
		}
	}

	g := &s.guests
	g.mu.Lock()
	if g.feed == nil {
		ctx, cancel := context.WithCancel(s.ctx)
		g.feed = &guestFeed{clients: make(map[chan []account.InboxEntry]struct{}), cancel: cancel, done: make(chan struct{})}
		go s.watchGuests(ctx, g.feed)
	}
	feed := g.feed
	// Queue immutable batches so even a full initial window takes one slot.
	events := make(chan []account.InboxEntry, 16)
	start := time.Now().UnixMilli()
	feed.clients[events] = struct{}{}
	if feed.ready {
		events <- feed.active
	}
	g.mu.Unlock()

	ctx, cancel := s.eventContext(r.Context())
	defer cancel()
	ready := false
	streamEvents(ctx, w, events, func(enc *json.Encoder, entries []account.InboxEntry) error {
		if !ready {
			ready = true
			if err := enc.Encode(struct{}{}); err != nil {
				return err
			}
		}
		for _, entry := range entries {
			if entry.Removed != "" {
				if err := enc.Encode(map[string]string{"removed": entry.Removed}); err != nil {
					return err
				}
				continue
			}
			// A cached or queued post can expire while the feed is idle.
			if entry.Live && entry.DeliveryUntil != 0 {
				if time.Now().UnixMilli() >= entry.DeliveryUntil {
					continue
				}
			} else if entry.CreatedAt < start {
				continue
			}
			if err := enc.Encode(entry); err != nil {
				return err
			}
		}
		return nil
	})

	g.mu.Lock()
	delete(feed.clients, events)
	last := len(feed.clients) == 0
	if last && g.feed == feed {
		g.feed = nil
		feed.cancel()
	}
	g.mu.Unlock()
	if last {
		<-feed.done
	}
}

func (s *Server) watchGuests(ctx context.Context, feed *guestFeed) {
	defer close(feed.done)
	defer feed.cancel()
	g := &s.guests
	err := s.accounts.WatchGuestFeed(ctx, func(fresh, active []account.InboxEntry) {
		g.mu.Lock()
		defer g.mu.Unlock()
		feed.active = active
		if feed.ready && len(fresh) == 0 {
			return
		}
		for ch := range feed.clients {
			select {
			case ch <- fresh:
			default:
				// Do not let a stalled browser block other guests.
				close(ch)
				delete(feed.clients, ch)
			}
		}
		feed.ready = true
	})
	if err != nil && ctx.Err() == nil {
		log.Printf("guest announcement watch: %v", err)
	}
	g.mu.Lock()
	if g.feed == feed {
		g.feed = nil
	}
	for ch := range feed.clients {
		close(ch)
	}
	g.mu.Unlock()
}
