package transport

import (
	"context"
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
	clients map[chan any]int64 // subscription start in milliseconds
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

	g := &s.guests
	g.mu.Lock()
	if g.feed == nil {
		ctx, cancel := context.WithCancel(s.ctx)
		g.feed = &guestFeed{clients: make(map[chan any]int64), cancel: cancel, done: make(chan struct{})}
		go s.watchGuests(ctx, g.feed)
	}
	feed := g.feed
	events := make(chan any, 16)
	feed.clients[events] = time.Now().UnixMilli()
	if feed.ready {
		events <- struct{}{}
	}
	g.mu.Unlock()

	streamEvents(r.Context(), w, events)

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
	err := s.accounts.WatchGuestAnnouncements(ctx, func(entries []account.InboxEntry) {
		g.mu.Lock()
		defer g.mu.Unlock()
	clients:
		for ch, start := range feed.clients {
			if !feed.ready {
				ch <- struct{}{} // baseline established, no history
			}
			for _, entry := range entries {
				if entry.CreatedAt < start {
					continue
				}
				select {
				case ch <- entry:
				default:
					// Do not let a stalled browser block other guests.
					close(ch)
					delete(feed.clients, ch)
					continue clients
				}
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
