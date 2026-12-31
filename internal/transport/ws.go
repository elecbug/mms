package transport

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"
)

const writeWait = 5 * time.Second

type outgoing struct {
	Type     string         `json:"type"`
	PlayerID string         `json:"playerId,omitempty"`
	RoomID   string         `json:"roomId,omitempty"`
	State    *game.Snapshot `json:"state,omitempty"`
	Error    string         `json:"error,omitempty"`
	Code     string         `json:"code,omitempty"`
	Reason   string         `json:"reason,omitempty"`
}

func write(c *websocket.Conn, msg outgoing) error {
	_ = c.SetWriteDeadline(time.Now().Add(writeWait))
	return c.WriteJSON(msg)
}

func report(c *websocket.Conn, err error, joining bool) bool {
	var rule game.RuleError
	msg := outgoing{Type: "error", Code: "rule", Error: err.Error()}
	switch {
	case errors.Is(err, account.ErrSession):
		msg.Code = "session"
	case errors.Is(err, game.ErrReplaced):
		msg.Code = "replaced"
	case errors.Is(err, account.ErrLimit):
		msg.Code = "limited"
	case errors.Is(err, account.ErrChatMuted):
		// Keep the match open and refresh the private restriction notice.
		msg.Reason = "chat_muted"
	case errors.As(err, &rule):
		if joining || err == game.ErrMissing {
			msg.Code = "room"
		}
		// Keep the original room/rule distinction for older clients. An
		// empty search leaves an existing matchmaking connection intact.
		if errors.Is(err, game.ErrNoOpenRoom) {
			msg.Reason = "no_open_room"
		}
	case errors.Is(err, context.Canceled):
		return false
	default:
		log.Printf("game connection: %v", err)
		msg.Code, msg.Error = "retry", "연결을 복구하고 있어요."
	}
	return write(c, msg) == nil && msg.Code == "rule"
}

func runWithTimeout(ctx context.Context, f func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return f(ctx)
}

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	if !s.origin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !websocket.IsWebSocketUpgrade(r) || r.URL.RawQuery != "" {
		http.Error(w, "expected a WebSocket upgrade", 400)
		return
	}
	token := s.cookie(r, "session")
	var session account.Session
	err := runWithTimeout(r.Context(), func(ctx context.Context) error {
		var err error
		session, err = s.accounts.Session(ctx, token)
		if err != nil {
			return err
		}
		return s.accounts.Limit(ctx, "join:"+session.ID, 40, time.Minute)
	})
	if err != nil {
		apiError(w, err)
		return
	}
	s.mu.Lock()
	if s.ctx.Err() != nil {
		s.mu.Unlock()
		http.Error(w, "restarting", 503)
		return
	}
	s.sockets.Add(1)
	s.mu.Unlock()
	defer s.sockets.Done()

	upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second, CheckOrigin: s.origin}
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	stop := context.AfterFunc(s.ctx, func() {
		_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseServiceRestart, "restart"), time.Now().Add(time.Second))
		c.Close()
	})
	defer stop()
	// A failed handshake or an idle unauthenticated client cannot occupy a seat.
	c.SetReadLimit(2048)
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	var req struct {
		game.JoinRequest
		SessionMarker string `json:"sessionMarker"`
		BoardDeltas   bool   `json:"boardDeltas"`
	}
	if err := c.ReadJSON(&req); err != nil || req.Type != "join" {
		report(c, game.ErrRequest, true)
		return
	}
	if req.SessionMarker != "" && req.SessionMarker != sessionMarker(token) {
		_ = write(c, outgoing{Type: "error", Code: "session", Error: sessionChanged})
		return
	}
	var link *game.Link
	err = runWithTimeout(s.ctx, func(ctx context.Context) error {
		var err error
		link, err = s.games.Connect(ctx, session, req.JoinRequest)
		return err
	})
	if err != nil {
		report(c, err, true)
		return
	}
	left := false
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := link.Disconnect(ctx, left)
		if err != nil && err != game.ErrReplaced && err != game.ErrMissing {
			log.Printf("release player: %v", err)
		}
		if left && err == nil {
			_ = write(c, outgoing{Type: "left"})
		}
	}()
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	actions := make(chan game.Action, 8)
	go readActions(ctx, c, actions)
	for {
		if err = write(c, outgoing{Type: "welcome", RoomID: link.RoomID, PlayerID: link.PlayerID}); err != nil {
			return
		}
		var next *game.Link
		left, next = s.play(c, link, session, actions, req.BoardDeltas)
		if next == nil {
			return
		}
		link = next
	}
}

const pingInterval = 20 * time.Second

// Only this connection's own committed activity can replace a renewal.
// Keep sending every control ping. With no further activity the next ping
// renews a lease at most 30 seconds old, well before the 60-second limit.
func heartbeatDue(now, seen time.Time) bool {
	age := now.Sub(seen)
	return age < 0 || age >= pingInterval/2
}

// During one round, revealed cells never close or change owners. The cursor
// belongs to a single viewer and connection, so a reconnect gets a full board
// even when this server never saw the previous connection. Compare the actual
// snapshots since the database can coalesce several turns into one update.
type boardCursor struct {
	round int
	seen  []bool
	marks map[int]string
}

func (b *boardCursor) reduce(s *game.Snapshot, allSizes bool) {
	// Older clients only expect deltas on boards of at least 1,024 tiles.
	if s.Phase != game.PhasePlaying || (!allSizes && s.Width*s.Height < 1024) {
		*b = boardCursor{}
		return
	}
	if b.seen == nil || b.round != s.Round {
		*b = boardCursor{round: s.Round, seen: make([]bool, s.Width*s.Height)}
	} else {
		s.Delta = true
	}
	opened := s.Revealed[:0]
	for _, c := range s.Revealed {
		i := c.Y*s.Width + c.X
		if !b.seen[i] {
			b.seen[i] = true
			opened = append(opened, c)
		}
	}
	s.Revealed = opened
	current := make(map[int]string, len(s.Marks))
	changed := s.Marks[:0]
	for _, m := range s.Marks {
		i := m.Y*s.Width + m.X
		current[i] = m.State
		if b.marks[i] != m.State {
			changed = append(changed, m)
		}
	}
	for i := range b.marks {
		if current[i] == "" {
			changed = append(changed, game.PublicMark{X: i % s.Width, Y: i / s.Width})
		}
	}
	s.Marks = changed
	b.marks = current
}

func readActions(ctx context.Context, c *websocket.Conn, out chan<- game.Action) {
	defer close(out)
	_ = c.SetReadDeadline(time.Now().Add(50 * time.Second))
	c.SetPongHandler(func(string) error { return c.SetReadDeadline(time.Now().Add(50 * time.Second)) })
	limit := rate.NewLimiter(15, 25)
	for {
		kind, b, err := c.ReadMessage()
		if err != nil {
			return
		}
		if !limit.Allow() {
			_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "rate limit"), time.Now().Add(writeWait))
			return
		}
		var a game.Action
		if kind != websocket.TextMessage || json.Unmarshal(b, &a) != nil {
			a = game.Action{}
		}
		select {
		case out <- a:
		case <-ctx.Done():
			return
		}
	}
}

// Use one JSON writer, a bounded reader and a cancellable snapshot stream.
// A slow client can only block its own connection. The server schedules the
// next real deadline instead of polling Firestore every frame.
func (s *Server) play(c *websocket.Conn, link *game.Link, session account.Session, actions <-chan game.Action, boardDeltas bool) (bool, *game.Link) {
	ctx, cancel := context.WithCancel(s.ctx)
	updates := make(chan game.RoomUpdate, 1)
	failed := make(chan error, 2)
	var watchers sync.WaitGroup
	watchers.Go(func() { failed <- session.WatchRevocation(ctx, s.db) })
	watchers.Go(func() {
		failed <- link.Watch(ctx, func(u game.RoomUpdate) error {
			select {
			case updates <- u:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	})
	defer func() { cancel(); watchers.Wait() }()
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	timer := time.NewTimer(time.Minute)
	timer.Stop()
	defer timer.Stop()
	var tick func(context.Context) error
	var seen time.Time
	var cursor boardCursor
	var chat []game.ChatMessage
	var previousPhase, returnedBy string
	for {
		var err error
		select {
		case <-ctx.Done():
			return false, nil
		case err = <-failed:
			report(c, err, false)
			return false, nil
		case u := <-updates:
			seen, tick = u.Seen, u.Tick
			if u.Deadline.IsZero() {
				timer.Stop()
			} else {
				timer.Reset(max(time.Millisecond, time.Until(u.Deadline)))
			}
			if state := u.State; state != nil {
				cursor.reduce(state, boardDeltas)
				// Omit unchanged chat. Send an explicit [] on reconnect
				// or when the only sender has left a waiting room.
				// A reopened waiting room may be rendered after the local
				// result screen. Give it a complete chat history on entry.
				if state.Phase == game.PhaseWaiting && (previousPhase != game.PhaseWaiting || returnedBy != state.ReturnedBy) {
					chat = nil
				}
				previousPhase, returnedBy = state.Phase, state.ReturnedBy
				if chat != nil && slices.Equal(chat, state.Chat) {
					state.Chat = nil
				} else if state.Mode != "practice" {
					if state.Chat == nil {
						state.Chat = []game.ChatMessage{}
					}
					chat = state.Chat
				}
				if write(c, outgoing{Type: "state", State: state}) != nil {
					return false, nil
				}
			}
		case a, ok := <-actions:
			if !ok {
				return false, nil
			}
			switch a.Type {
			case "leave":
				return true, nil
			case "any":
				var next *game.Link
				err = runWithTimeout(ctx, func(ctx context.Context) error {
					if err := s.accounts.Limit(ctx, "switch:"+session.ID, 20, time.Minute); err != nil {
						return err
					}
					var err error
					next, err = s.games.SwitchOpen(ctx, link)
					return err
				})
				if err == nil {
					return false, next
				}
			case "ping":
				if write(c, outgoing{Type: "pong"}) != nil {
					return false, nil
				}
			case "ready", "returnWaiting", "settings", "startAI", "reveal", "chord", "mark", "resign", "chat":
				err = runWithTimeout(ctx, func(ctx context.Context) error { return link.Act(ctx, a) })
			default:
				err = game.ErrRequest
			}
		case <-timer.C:
			err = runWithTimeout(ctx, tick)
		case <-ping.C:
			if c.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)) != nil {
				return false, nil
			}
			if heartbeatDue(time.Now(), seen) {
				err = runWithTimeout(ctx, link.Heartbeat)
			}
		}
		if err != nil && !report(c, err, false) {
			return false, nil
		}
	}
}
