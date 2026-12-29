package game

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

const (
	rooms     = "mms_rooms/"
	retention = 24 * time.Hour
)

var validCode = regexp.MustCompile(`^[A-Z0-9]{6}$`)

type Manager struct {
	db      storage.DB
	config  Config
	writers sync.Map // room ID -> completion channel of the current local update
}

func NewManager(db storage.DB, cfg Config) *Manager { return &Manager{db: db, config: cfg} }

type JoinRequest struct {
	Type     string `json:"type"`
	Mode     string `json:"mode"`
	Room     string `json:"room"`
	Level    string `json:"level"`
	GameMode string `json:"gameMode"`
	Capacity int    `json:"capacity"`
}

func (s Settings) valid(mode string) bool {
	if !slices.Contains(Levels, s.Level) || (s.GameMode != Normal && s.GameMode != Hardcore) {
		return false
	}
	if mode == "practice" {
		return s.Capacity == 1
	}
	return s.Capacity >= 2 && s.Capacity <= len(seatIDs)
}

func (req JoinRequest) settings() Settings {
	s := Settings{GameMode: req.GameMode, Capacity: req.Capacity, Level: req.Level}
	if s.GameMode == "" {
		s.GameMode = Normal
	}
	if s.Level == "" {
		s.Level = "normal"
	}
	if s.Capacity == 0 {
		s.Capacity = 2
		if req.Mode == "practice" {
			s.Capacity = 1
		}
	}
	return s
}

// Independent Firestore documents prevent a busy queue for another rule,
// table size or board from consuming a seat or contending on this one.
func (s Settings) queueKey() string {
	return fmt.Sprintf("mms_queue/%s-%d-%s", s.GameMode, s.Capacity, s.Level)
}

// Link is tied to exactly one WebSocket. The owner is derived from a session,
// never a name, a URL token, or a player ID supplied by the client.
type Link struct {
	RoomID     string
	PlayerID   string
	connection string
	session    account.Session
	manager    *Manager
}

func code() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var b [6]byte
	rand.Read(b[:])
	for i := range b {
		b[i] = alphabet[b[i]&31]
	}
	return string(b[:])
}

func (m *Manager) Connect(ctx context.Context, session account.Session, req JoinRequest) (*Link, error) {
	// Reject guest invitations before looking up the code so the response
	// does not reveal whether a private room exists.
	if session.Guest && (req.Mode == "create" || req.Mode == "join") {
		return nil, ErrPrivateSignIn
	}
	if req.Mode == "any" {
		if req.GameMode != "" || req.Capacity != 0 || req.Level != "" || req.Room != "" {
			return nil, ErrRequest
		}
		return m.joinOpen(ctx, session, nil)
	}
	settings := req.settings()
	if !settings.valid(req.Mode) {
		return nil, ErrRequest
	}
	cfg, err := m.config.Level(settings.Level)
	if err != nil {
		return nil, err
	}
	req.Room = strings.ToUpper(strings.TrimSpace(req.Room))
	switch req.Mode {
	case "join", "resume":
		if !validCode.MatchString(req.Room) {
			return nil, ErrRequest
		}
	case "quick", "create", "practice":
	default:
		return nil, ErrRequest
	}
	link := &Link{connection: rand.Text(), session: session, manager: m}
	err = m.db.Run(ctx, func(tx storage.Tx) error {
		if err := session.Check(tx); err != nil {
			return err
		}
		now := time.Now().UTC()
		var r *Room
		var q queue
		switch req.Mode {
		case "join", "resume":
			r = &Room{}
			found, err := tx.Get(rooms+req.Room, r)
			if err != nil {
				return err
			}
			if !found || req.Mode == "join" && r.Mode != "create" {
				return ErrMissing
			}
			// Old private rooms can still contain guest seats. A resume
			// must enforce the same access policy as a new invitation.
			if session.Guest && r.Mode == "create" {
				return ErrMissing
			}
		case "quick":
			var err error
			if r, q, err = takeWaiting(tx, settings, session.ID, now); err != nil {
				return err
			}
		}
		if r == nil {
			for range 4 {
				id := code()
				var existing Room
				found, err := tx.Get(rooms+id, &existing)
				if err != nil {
					return err
				}
				if !found {
					r = newRoom(id, req.Mode, settings, cfg)
					break
				}
			}
			if r == nil {
				return errors.New("could not allocate a room code")
			}
		}
		oldPhase := r.Phase
		r.advance(now)
		var results map[string]account.Match
		if oldPhase == PhasePlaying && r.Phase == PhaseEnded {
			results = r.results()
		}
		// A reconnect during overlapping grace periods can itself resolve
		// the match. Preserve an earlier result if a new opponent joins.
		beforeJoin := r.Phase
		id, err := r.join(now, session.Identity, link.connection, req.Mode == "resume")
		if err != nil {
			return err
		}
		if beforeJoin == PhasePlaying && r.Phase == PhaseEnded {
			results = r.results()
		}
		link.RoomID, link.PlayerID = r.ID, id
		if err := link.loadBlocks(tx, r); err != nil {
			return err
		}
		if r.Mode == "quick" && r.Phase == PhaseWaiting {
			if req.Mode != "quick" {
				if _, err := tx.Get(r.queueKey(), &q); err != nil {
					return err
				}
			}
			if err := q.sync(tx, r, now); err != nil {
				return err
			}
		}
		if err := r.recordResults(tx, results); err != nil {
			return err
		}
		return tx.Put(rooms+r.ID, r, now.Add(retention))
	})
	if err != nil {
		return nil, err
	}
	return link, nil
}

// The small shared queue normally has at most one entry. Several rooms may
// become available together when opponents leave before pressing Ready.
type queue struct{ Codes []string }

func takeWaiting(tx storage.Tx, settings Settings, owner string, now time.Time) (*Room, queue, error) {
	var q queue
	if _, err := tx.Get(settings.queueKey(), &q); err != nil {
		return nil, q, err
	}
	for len(q.Codes) > 0 {
		id := q.Codes[0]
		var r Room
		ok, err := tx.Get(rooms+id, &r)
		if err != nil {
			return nil, q, err
		}
		if ok && r.Mode == "quick" && r.Settings == settings && r.Phase == PhaseWaiting && len(r.Players) < r.Capacity {
			for _, p := range r.Players {
				if p.Owner == owner || p.Connected && now.Sub(p.Seen) < lease {
					return &r, q, nil
				}
			}
		}
		q.Codes = q.Codes[1:]
	}
	return nil, q, nil
}

func (q queue) sync(tx storage.Tx, r *Room, now time.Time) error {
	q.update(r)
	return q.save(tx, r.queueKey(), now)
}

// Move between public queues in the same transaction as the settings
// change. Firestore requires reading both documents before either write.
func syncWaiting(tx storage.Tx, r *Room, before Settings, now time.Time) error {
	var current, old queue
	if _, err := tx.Get(r.queueKey(), &current); err != nil {
		return err
	}
	if r.Settings != before {
		key := before.queueKey()
		found, err := tx.Get(key, &old)
		if err != nil {
			return err
		}
		if found {
			old.remove(r.ID)
			if err := old.save(tx, key, now); err != nil {
				return err
			}
		}
	}
	return current.sync(tx, r, now)
}

func (q *queue) remove(code string) {
	q.Codes = slices.DeleteFunc(q.Codes, func(id string) bool { return id == code })
}

func (q *queue) update(r *Room) {
	if len(r.Players) > 0 && len(r.Players) < r.Capacity {
		if !slices.Contains(q.Codes, r.ID) {
			q.Codes = append(q.Codes, r.ID)
		}
	} else {
		q.remove(r.ID)
	}
}

func (q queue) save(tx storage.Tx, key string, now time.Time) error {
	if len(q.Codes) == 0 {
		return tx.Delete(key)
	}
	return tx.Put(key, q, now.Add(retention))
}

func (l *Link) player(r *Room) *seat {
	p := r.Players[l.PlayerID]
	if p == nil || p.Owner != l.session.ID || p.Connection != l.connection {
		return nil
	}
	return p
}

// Watch always projects the private room into this viewer's public state.
func (l *Link) Watch(ctx context.Context, emit func(Snapshot, time.Time) error) error {
	return l.manager.db.Watch(ctx, rooms+l.RoomID, func(data []byte) error {
		if data == nil {
			return ErrMissing
		}
		var r Room
		if err := json.Unmarshal(data, &r); err != nil {
			return err
		}
		if l.player(&r) == nil {
			return ErrReplaced
		}
		return emit(r.snapshot(time.Now(), l.PlayerID), r.deadlineFor(l.PlayerID))
	})
}

func (l *Link) Act(ctx context.Context, a Action) error {
	return l.update(ctx, &a, false, false, false)
}
func (l *Link) Tick(ctx context.Context) error      { return l.update(ctx, nil, false, false, false) }
func (l *Link) Heartbeat(ctx context.Context) error { return l.update(ctx, nil, true, false, false) }
func (l *Link) Disconnect(ctx context.Context, leave bool) error {
	return l.update(ctx, nil, false, true, leave)
}

func (l *Link) update(ctx context.Context, a *Action, heartbeat, disconnect, leave bool) error {
	// Avoid competing transactions for the same room on this instance. In
	// particular, simultaneous departures can otherwise all read the room
	// and then time out trying to write it. Other rooms proceed independently.
	// The database transaction still arbitrates between instances.
	writers := &l.manager.writers
	done := make(chan struct{})
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		active, busy := writers.LoadOrStore(l.RoomID, done)
		if !busy {
			break
		}
		select {
		case <-active.(chan struct{}):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	defer func() { writers.Delete(l.RoomID); close(done) }()
	var actionErr error
	err := l.manager.db.Run(ctx, func(tx storage.Tx) error {
		actionErr = nil
		if a != nil && a.Type == "chat" {
			if err := account.CheckChat(tx, l.session); err != nil {
				return err
			}
		} else if !disconnect {
			if err := l.session.Check(tx); err != nil {
				return err
			}
		}
		var r Room
		found, err := tx.Get(rooms+l.RoomID, &r)
		if err != nil {
			return err
		}
		if !found {
			return ErrMissing
		}
		p := l.player(&r)
		if p == nil {
			return ErrReplaced
		}
		now := time.Now().UTC()
		phase, seq, count, settings := r.Phase, r.Seq, len(r.Players), r.Settings
		r.advance(now)
		switch {
		case !p.Connected:
			actionErr = ErrReplaced
		case disconnect:
			r.disconnect(now, p, leave)
		case a != nil && a.Type == "settings":
			actionErr = r.changeSettings(now, p, *a, l.manager.config)
		case a != nil && a.Type == "startAI":
			var fill bool
			fill, actionErr = r.confirmBots(p, *a)
			if fill {
				if err := r.startWithBots(tx, now); err != nil {
					return err
				}
			}
		case a != nil && (phase == r.Phase || a.Type == "chat"):
			actionErr = r.act(now, p, *a)
		}
		if r.Seq == seq && !heartbeat {
			return nil
		}
		if p.Connected {
			p.Seen = now
		}
		if r.Mode == "quick" && r.Phase == PhaseWaiting &&
			(phase != PhaseWaiting || settings != r.Settings || count != len(r.Players)) {
			if err := syncWaiting(tx, &r, settings, now); err != nil {
				return err
			}
		}
		// A leave exactly at the deadline can both start and end a match.
		if phase != PhaseEnded && r.Phase == PhaseEnded {
			if err := r.recordResults(tx, r.results()); err != nil {
				return err
			}
		}
		if len(r.Players) == 0 || r.Mode == "practice" && p.Left {
			return tx.Delete(rooms + r.ID)
		}
		return tx.Put(rooms+r.ID, &r, now.Add(retention))
	})
	if err != nil {
		return err
	}
	return actionErr
}
