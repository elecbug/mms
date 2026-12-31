package transport

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
)

// Like profiles, inboxes are private to the account in the current session.
// No endpoint accepts an account ID from the browser.
func (s *Server) member(ctx context.Context, r *http.Request) (account.Session, error) {
	session, err := s.accounts.LobbyAccess(ctx, s.cookie(r, "session"))
	if err == nil && session.Guest {
		return account.Session{}, account.ErrSession
	}
	return session, err
}

func lobbyPostHeader(w http.ResponseWriter, id int64) {
	w.Header().Set("X-MMS-Lobby-Post", strconv.FormatInt(id, 10))
}

func (s *Server) inbox(w http.ResponseWriter, r *http.Request) {
	if !s.sessionMatches(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	session, err := s.member(ctx, r)
	if err != nil {
		apiError(w, err)
		return
	}
	box, err := s.accounts.Inbox(ctx, session)
	if err != nil {
		apiError(w, err)
		return
	}
	lobbyPostHeader(w, box.LobbyPostID)
	jsonResponse(w, 200, struct {
		account.Inbox
		Admin bool `json:"admin"`
	}{box, s.accounts.IsAdmin(session.Identity)})
}

func (s *Server) announcements(w http.ResponseWriter, r *http.Request) {
	// A same-origin GET from the browser can omit Origin.
	if len(r.Header.Values("Origin")) > 0 && !s.origin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !s.sessionMatches(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	entries, err := s.accounts.Announcements(ctx, s.cookie(r, "session"))
	if err != nil {
		apiError(w, err)
		return
	}
	if entries == nil {
		entries = []account.InboxEntry{}
	}
	jsonResponse(w, http.StatusOK, map[string][]account.InboxEntry{"entries": entries})
}

func (s *Server) deleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	// The same announcement has a different local ID in each inbox.
	var in struct {
		Key string `json:"key"`
	}
	if !s.jsonRequest(w, r, &in) {
		return
	}
	if in.Key == "" {
		apiError(w, game.ErrRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.accounts.Limit(ctx, "auth:"+s.remoteIP(r), 60, 5*time.Minute); err != nil {
		apiError(w, err)
		return
	}
	if err := s.accounts.DeleteAnnouncement(ctx, s.cookie(r, "session"), in.Key); err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) latestAnnouncement(w http.ResponseWriter, r *http.Request) {
	if !s.sessionMatches(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	session, err := s.member(ctx, r)
	if err != nil {
		apiError(w, err)
		return
	}
	entry, err := s.accounts.LatestAnnouncement(ctx, session)
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]*account.InboxEntry{"entry": entry})
}

func (s *Server) updateInbox(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID    int64  `json:"id"`
		Token string `json:"token"`
	}
	if !s.jsonRequest(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	session, err := s.member(ctx, r)
	if err != nil {
		apiError(w, err)
		return
	}
	var result any = map[string]bool{"ok": true}
	switch r.PathValue("action") {
	case "claim":
		result, err = s.accounts.ClaimNotice(ctx, session)
	case "ack":
		err = s.accounts.AcknowledgeNotice(ctx, session, in.ID, in.Token)
	case "read":
		err = s.accounts.ReadInbox(ctx, session, in.ID)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		apiError(w, err)
		return
	}
	jsonResponse(w, 200, result)
}

// The initial snapshot covers missed events, including messages received
// while offline or between Cloud Run connections. A blank line keeps idle
// streams alive without polling the database or sending private text.
func (s *Server) inboxEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "expected GET", http.StatusMethodNotAllowed)
		return
	}
	if !s.sessionMatches(w, r) {
		return
	}
	var session account.Session
	err := runWithTimeout(r.Context(), func(ctx context.Context) error {
		var err error
		session, err = s.member(ctx, r)
		if err != nil {
			return err
		}
		return s.accounts.Limit(ctx, "inbox:"+session.ID, 60, time.Minute)
	})
	if err != nil {
		apiError(w, err)
		return
	}

	// A member may have missed a lift while a mobile browser was asleep.
	// Older clients that do not supply a marker keep the original stream.
	if seen := r.Header.Get(restrictionHeader); seen != "" && seen != restrictionMarker(session) {
		jsonResponse(w, http.StatusOK, map[string]bool{"accessChanged": true})
		return
	}

	ctx, cancel := s.eventContext(r.Context())
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	var watchers sync.WaitGroup
	defer watchers.Wait()
	defer cancel()
	updates := make(chan account.InboxStatus)
	watchers.Go(func() {
		if session.WatchLobbyChanges(ctx, s.db) != account.ErrRestrictionsChanged {
			cancel()
			return
		}
		// A server restart also closes the stream. Send an explicit signal
		// only for a restriction change, without including private evidence.
		select {
		case updates <- account.InboxStatus{AccessChanged: true}:
		case <-ctx.Done():
		}
	})
	watchers.Go(func() {
		defer cancel()
		err := s.accounts.WatchInbox(ctx, session, func(status account.InboxStatus) error {
			select {
			case updates <- status:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		if err != nil && ctx.Err() == nil {
			log.Printf("inbox watch: %v", err)
		}
	})

	streamEvents(ctx, w, updates, func(enc *json.Encoder, status account.InboxStatus) error {
		if status.AccessChanged {
			defer cancel()
		}
		return enc.Encode(status)
	})
}

// HTTP/1 client cancellation may never reach a Cloud Run container.
// Bound legacy subscriptions on the server without shortening game sockets.
func (s *Server) eventContext(parent context.Context) (context.Context, context.CancelFunc) {
	if s.options.CloudRun {
		return context.WithTimeout(parent, 30*time.Second)
	}
	return context.WithCancel(parent)
}

func streamEvents[T any](ctx context.Context, w http.ResponseWriter, updates <-chan T, write func(*json.Encoder, T) error) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	controller := http.NewResponseController(w)
	controller.SetWriteDeadline(time.Time{})
	encoder := json.NewEncoder(w)
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		var status T
		var update bool
		var err error
		select {
		case <-ctx.Done():
			return
		case status, update = <-updates:
			if !update {
				return
			}
		case <-heartbeat.C:
		}
		if ctx.Err() != nil {
			return
		}
		// Bound each write rather than the lifetime of this response.
		controller.SetWriteDeadline(time.Now().Add(writeWait))
		if update {
			err = write(encoder, status)
		} else {
			_, err = io.WriteString(w, "\n")
		}
		if err != nil || controller.Flush() != nil {
			return
		}
		controller.SetWriteDeadline(time.Time{})
	}
}
