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

type streamOptions struct {
	BoardDeltas  bool `json:"boardDeltas"`
	EventDeltas  bool `json:"eventDeltas"`
	PlayerDeltas bool `json:"playerDeltas"`
	ChatDeltas   bool `json:"chatDeltas"`
}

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
		streamOptions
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
		// Departures on different instances can contend for the same room.
		// Allow the usual game transaction budget even after the socket closes.
		err := runWithTimeout(context.Background(), func(ctx context.Context) error {
			return link.Disconnect(ctx, left)
		})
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
		left, next = s.play(c, link, session, actions, req.streamOptions)
		if next == nil {
			return
		}
		link = next
	}
}

const pingInterval = 20 * time.Second

// Only this connection's own committed activity can replace a renewal.
// Keep sending every control ping. Renew regular seats within 30 seconds
// and finished solo seats around the midpoint of their longer lease.
func heartbeatDue(now, seen time.Time, soloResult bool) bool {
	age := now.Sub(seen)
	threshold := pingInterval / 2
	if soloResult {
		threshold = game.SoloResultLease / 2
	}
	return age < 0 || age >= threshold
}

// Compare the last two lists visible to this viewer. A missed update,
// private hit or rolling window can drop several earlier events at once.
func retainedTail[T comparable](previous, next []T) int {
	for n := min(len(previous), len(next)); n > 0; n-- {
		if slices.Equal(previous[len(previous)-n:], next[:n]) {
			return n
		}
	}
	return 0
}

type eventCursor struct {
	room  string
	round int
	tail  []game.Event
}

func (c *eventCursor) reduce(s *game.Snapshot) {
	if s.Phase != game.PhasePlaying {
		*c = eventCursor{}
		return
	}
	if c.room == s.RoomID && c.round == s.Round {
		s.KeepEvents = retainedTail(c.tail, s.Events)
	}
	c.room, c.round, c.tail = s.RoomID, s.Round, s.Events
	s.Events = s.Events[s.KeepEvents:]
}

type chatCursor struct {
	room, phase, returnedBy string
	roster                  uint64
	round                   int
	tail                    []game.ChatMessage
}

// Compare only this connection's filtered rows. Reopening a waiting room
// can reset the displayed chat while a player is still reading results.
// Always send a full list on entry and an explicit [] when it clears.
func (c *chatCursor) reduce(s *game.Snapshot, deltas bool) {
	if s.Mode == "practice" {
		return
	}
	previous := c.tail
	if c.room != s.RoomID || s.Phase == game.PhaseWaiting && (c.phase != s.Phase || c.returnedBy != s.ReturnedBy) {
		previous = nil
	}
	sameView := c.roster == s.Roster && c.phase == s.Phase && c.round == s.Round
	c.room, c.phase, c.returnedBy = s.RoomID, s.Phase, s.ReturnedBy
	c.roster, c.round = s.Roster, s.Round
	if previous != nil && slices.Equal(previous, s.Chat) {
		s.Chat = nil
		return
	}
	if s.Chat == nil {
		s.Chat = []game.ChatMessage{}
	}
	c.tail = s.Chat
	if deltas && sameView {
		if n := retainedTail(previous, s.Chat); n > 0 && n < len(s.Chat) {
			s.KeepChat = n
			s.Chat = s.Chat[n:]
		}
	}
}

// Keep the full visible list on this socket. Each outgoing snapshot owns
// its player slice, so we can compact it in place after comparing seats.
type playerCursor struct {
	room    string
	round   int
	roster  uint64
	players []game.Player
}

func samePlayer(a, b game.Player) bool {
	// LastOpen is copied for every projection. Compare its value too.
	if a.LastOpen != b.LastOpen {
		if a.LastOpen == nil || b.LastOpen == nil || *a.LastOpen != *b.LastOpen {
			return false
		}
		a.LastOpen, b.LastOpen = nil, nil
	}
	return a == b
}

func (c *playerCursor) reduce(s *game.Snapshot) {
	if s.Phase != game.PhasePlaying {
		*c = playerCursor{}
		return
	}
	if c.room != s.RoomID || c.round != s.Round || c.roster != s.Roster ||
		!slices.EqualFunc(c.players, s.Players, func(a, b game.Player) bool { return a.ID == b.ID }) {
		c.room, c.round, c.roster = s.RoomID, s.Round, s.Roster
		c.players = append(c.players[:0], s.Players...)
		return
	}
	changed := s.Players[:0]
	for i, player := range s.Players {
		if !samePlayer(c.players[i], player) {
			c.players[i] = player
			changed = append(changed, player)
		}
	}
	if len(changed) < len(c.players) {
		s.PartialPlayers, s.Players = true, changed
	}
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
func (s *Server) play(c *websocket.Conn, link *game.Link, session account.Session, actions <-chan game.Action, opts streamOptions) (bool, *game.Link) {
	ctx, cancel := context.WithCancel(s.ctx)
	updates := make(chan game.RoomUpdate, 1)
	failed := make(chan error, 2)
	var watchers sync.WaitGroup
	watchers.Go(func() { failed <- session.WatchRevocation(ctx, s.db) })
	watchers.Go(func() {
		failed <- link.Watch(ctx, opts.BoardDeltas, func(u game.RoomUpdate) error {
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
	var soloResult bool
	var events eventCursor
	var players playerCursor
	var chat chatCursor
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
				soloResult = state.SoloResult
				if opts.EventDeltas {
					events.reduce(state)
				}
				if opts.PlayerDeltas {
					players.reduce(state)
				}
				chat.reduce(state, opts.ChatDeltas)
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
			if heartbeatDue(time.Now(), seen, soloResult) {
				err = runWithTimeout(ctx, link.Heartbeat)
			}
		}
		if err != nil && !report(c, err, false) {
			return false, nil
		}
	}
}
