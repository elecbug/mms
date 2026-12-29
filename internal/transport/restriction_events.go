package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/account"
)

const restrictionHeader = "X-MMS-Restrictions"

func restrictionMarker(session account.Session) string {
	now := time.Now().UnixMilli()
	mute, suspend := session.MuteUntil, session.SuspendUntil
	if mute <= now {
		mute = 0
	}
	if suspend <= now {
		suspend = 0
	}
	return fmt.Sprintf("%d:%d", mute, suspend)
}

// Members receive access changes through their inbox. Restricted guests and
// permanently suspended accounts have no inbox stream to carry that signal.
func (s *Server) restrictionEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "expected GET", http.StatusMethodNotAllowed)
		return
	}
	if r.Header.Get(sessionHeader) == "" || len(r.Header.Values("Origin")) > 0 && !s.origin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !s.sessionMatches(w, r) {
		return
	}
	var session account.Session
	err := runWithTimeout(r.Context(), func(ctx context.Context) error {
		var err error
		session, err = s.accounts.SessionStatus(ctx, s.cookie(r, "session"))
		if err != nil {
			return err
		}
		return s.accounts.Limit(ctx, "restrictions:"+session.ID, 60, time.Minute)
	})
	if err != nil {
		apiError(w, err)
		return
	}

	// Compare against the last session response on every connection. A lift
	// may already have happened while the browser was offline or hidden.
	marker := restrictionMarker(session)
	eligible := session.Guest && marker != "0:0" || session.SuspendUntil == account.PermanentSuspension
	if !eligible || r.Header.Get(restrictionHeader) != marker {
		jsonResponse(w, http.StatusOK, map[string]bool{"accessChanged": true})
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	var watchers sync.WaitGroup
	defer watchers.Wait()
	defer cancel()
	updates := make(chan bool, 1)
	updates <- false
	watchers.Go(func() {
		defer close(updates)
		err := session.WatchLobbyChanges(ctx, s.db)
		if err == account.ErrRestrictionsChanged || err == account.ErrSession {
			select {
			case updates <- true:
			case <-ctx.Done():
			}
		}
	})
	streamEvents(ctx, w, updates, func(enc *json.Encoder, changed bool) error {
		return enc.Encode(map[string]bool{"accessChanged": changed})
	})
}
