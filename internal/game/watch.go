package game

import (
	"context"
	"encoding/json"
	"time"
)

// One storage watch per active room on this server. watchMu protects the
// registry and feed fields. Each published room is immutable. Closing changed
// wakes every viewer without waiting for a slow socket to finish writing.
type roomFeed struct {
	viewers int
	current *Room
	tick    *roomTick
	changed chan struct{}
	err     error
	cancel  context.CancelFunc
	done    chan struct{}
}

func (m *Manager) subscribe(id string) *roomFeed {
	m.watchMu.Lock()
	defer m.watchMu.Unlock()
	if f := m.feeds[id]; f != nil {
		f.viewers++
		return f
	}
	if m.feeds == nil {
		m.feeds = make(map[string]*roomFeed)
	}
	// A socket may close while other players keep using this feed.
	ctx, cancel := context.WithCancel(context.Background())
	f := &roomFeed{viewers: 1, changed: make(chan struct{}), cancel: cancel, done: make(chan struct{})}
	m.feeds[id] = f
	go m.watchRoom(ctx, id, f)
	return f
}

func (m *Manager) unsubscribe(id string, f *roomFeed) {
	m.watchMu.Lock()
	f.viewers--
	last := f.viewers == 0
	if last && m.feeds[id] == f {
		delete(m.feeds, id)
	}
	m.watchMu.Unlock()
	if last {
		f.cancel()
		<-f.done
	}
}

func (m *Manager) watchRoom(ctx context.Context, id string, f *roomFeed) {
	defer close(f.done)
	err := m.db.Watch(ctx, rooms+id, func(data []byte) error {
		if data == nil {
			return ErrMissing
		}
		var r Room
		if err := json.Unmarshal(data, &r); err != nil {
			return err
		}
		m.watchMu.Lock()
		f.current = &r
		f.tick = &roomTick{}
		close(f.changed)
		f.changed = make(chan struct{})
		m.watchMu.Unlock()
		return nil
	})
	if err == nil {
		err = ErrMissing
	}
	m.watchMu.Lock()
	// A new connection can retry immediately even if the previous viewers
	// are still handling the end of their stream.
	if m.feeds[id] == f {
		delete(m.feeds, id)
	}
	f.err = err
	close(f.changed)
	m.watchMu.Unlock()
}

// Local timers from one published room share this flag. Only the current
// room writer may inspect or change it (see Link.update). A failed attempt
// leaves it clear so another connection can advance the same deadline.
type roomTick struct{ applied bool }

// RoomUpdate is internal to the server. Only State goes to the browser.
// Lease renewals move deadlines without changing the public sequence.
type RoomUpdate struct {
	State    *Snapshot
	Deadline time.Time
	Seen     time.Time
	Lease    time.Duration
	Tick     func(context.Context) error
}

// BoardUpdates records the board formats negotiated for one connection.
type BoardUpdates struct {
	AllSizes bool // Allow playing deltas below the legacy 1,024-cell threshold.
	Results  bool // Reuse a complete final board until this result ends.
	Compact  bool // Encode larger groups of already visible cells as triples.
}

// Watch projects a separate public snapshot and deadline for this connection.
// Compute board changes against the last emitted view, even if several
// committed room updates were coalesced while this socket was busy.
func (l *Link) Watch(ctx context.Context, updates BoardUpdates, emit func(RoomUpdate) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m := l.manager
	f := m.subscribe(l.RoomID)
	defer m.unsubscribe(l.RoomID, f)
	var seq uint64
	cursor := boardCursor{updates: updates}
	first := true
	for {
		m.watchMu.Lock()
		r, tick, changed, err := f.current, f.tick, f.changed, f.err
		m.watchMu.Unlock()
		if err != nil {
			return err
		}
		// A pre-existing feed can still be behind a just-committed join
		// or resume. Never authorize a viewer against that older roster.
		if r != nil && r.Seq >= l.joinedSeq {
			p := l.player(r)
			if p == nil {
				return ErrReplaced
			}
			u := RoomUpdate{
				Deadline: r.deadlineFor(l.PlayerID),
				Seen:     p.Seen,
				Lease:    r.seatLease(),
				Tick: func(ctx context.Context) error {
					return l.update(ctx, roomChange{tick: tick})
				},
			}
			if first || seq != r.Seq {
				s := r.visibleSnapshot(time.Now(), l.PlayerID, &cursor)
				u.State = &s
				first, seq = false, r.Seq
			}
			if err := emit(u); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}
