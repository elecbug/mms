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

// Watch projects a separate public snapshot and deadline for this connection.
// A coalesced update still contains the complete committed room.
func (l *Link) Watch(ctx context.Context, emit func(Snapshot, time.Time) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m := l.manager
	f := m.subscribe(l.RoomID)
	defer m.unsubscribe(l.RoomID, f)
	for {
		m.watchMu.Lock()
		r, changed, err := f.current, f.changed, f.err
		m.watchMu.Unlock()
		if err != nil {
			return err
		}
		// A pre-existing feed can still be behind a just-committed join
		// or resume. Never authorize a viewer against that older roster.
		if r != nil && r.Seq >= l.joinedSeq {
			if l.player(r) == nil {
				return ErrReplaced
			}
			if err := emit(r.snapshot(time.Now(), l.PlayerID), r.deadlineFor(l.PlayerID)); err != nil {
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
