package transport

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
)

// Short requests let request-based instances go idle between checks. The
// marker binds the page to its cookie. A cursor proves a previous check for
// this audience and session, never permission to open a mailbox.
type notificationRequest struct {
	View         string `json:"view"`
	Restrictions string `json:"restrictions"`
	Cursor       string `json:"cursor"`
}

type notificationReply struct {
	Cursor string               `json:"cursor"`
	Inbox  *account.InboxStatus `json:"inbox,omitempty"`
	Events []any                `json:"events,omitempty"`
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(sessionHeader) == "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var in notificationRequest
	if !s.jsonRequest(w, r, &in) {
		return
	}
	switch in.View {
	case "visitor", "guest", "member", "locked":
	default:
		apiError(w, game.ErrRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	snapshot, err := s.accounts.Notifications(ctx, s.cookie(r, "session"))
	view := "visitor"
	if errors.Is(err, account.ErrSession) && in.View == "visitor" {
		// Session discovery also allows a stale cookie on a signed-out page.
		snapshot = &account.NotificationView{}
	} else if err != nil {
		apiError(w, err)
		return
	} else if snapshot.Session.SuspendUntil == account.PermanentSuspension {
		view = "locked"
	} else if snapshot.Session.Guest {
		view = "guest"
	} else {
		view = "member"
	}
	session := snapshot.Session
	changed := in.View != view || in.Restrictions != restrictionMarker(session)
	if changed || view == "locked" {
		s.notificationResponse(w, r.WithContext(ctx), map[string]bool{"accessChanged": changed})
		return
	}

	key, err := s.cursors.load(ctx, s.db)
	if err != nil {
		apiError(w, err)
		return
	}
	audience := view + "/" + r.Header.Get(sessionHeader)
	after := key.verify(audience, in.Cursor, time.Now())
	var reply notificationReply
	var next int64
	if view == "member" {
		// Count subscription starts, not every refresh, in the shared quota.
		if after == nil {
			if err := s.accounts.Limit(ctx, "inbox:"+session.ID, 60, time.Minute); err != nil {
				apiError(w, err)
				return
			}
		}
		reply.Inbox, next, err = s.accounts.MemberNotifications(ctx, snapshot, after)
	} else {
		var events []account.InboxEntry
		events, next, err = s.accounts.GuestNotifications(ctx, snapshot, after)
		for _, event := range events {
			if event.Removed != "" {
				reply.Events = append(reply.Events, map[string]string{"removed": event.Removed})
			} else {
				reply.Events = append(reply.Events, event)
			}
		}
	}
	if err != nil {
		apiError(w, err)
		return
	}
	if id := snapshot.LobbyPostID; id != nil {
		w.Header().Set("X-MMS-Lobby-Post", strconv.FormatInt(*id, 10))
	}
	reply.Cursor = key.issue(audience, next, time.Now())
	s.notificationResponse(w, r.WithContext(ctx), reply)
}

// All instances use the same random key. No record is written per tab or
// refresh. A transient first-load failure must not poison this process.
type notificationCursors struct {
	mu  sync.Mutex
	key cursorKey
}

type cursorKey []byte

func (c *notificationCursors) load(ctx context.Context, db storage.DB) (cursorKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key != nil {
		return c.key, nil
	}
	const path = "mms_announcements/cursor_key"
	var key cursorKey
	err := db.Run(ctx, func(tx storage.Tx) error {
		key = nil
		ok, err := tx.Get(path, &key)
		if err != nil {
			return err
		}
		if ok {
			if len(key) != 32 {
				return errors.New("invalid notification key")
			}
			return nil
		}
		key = make(cursorKey, 32)
		rand.Read(key)
		return tx.Put(path, key, time.Time{})
	})
	if err != nil {
		return nil, err
	}
	c.key = key
	return c.key, nil
}

const cursorLifetime = 45 * time.Second

func (key cursorKey) signature(audience string, payload []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("mms/notifications/v1\x00" + audience + "\x00"))
	mac.Write(payload)
	return mac.Sum(nil)
}

func (key cursorKey) issue(audience string, after int64, now time.Time) string {
	data := binary.BigEndian.AppendUint64(nil, uint64(now.Add(cursorLifetime).UnixMilli()))
	data = binary.BigEndian.AppendUint64(data, uint64(after))
	return base64.RawURLEncoding.EncodeToString(append(data, key.signature(audience, data)...))
}

// Expired, changed or foreign cursors safely start a fresh subscription.
// Never accept a client-supplied time or a raw announcement number.
func (key cursorKey) verify(audience, cursor string, now time.Time) *int64 {
	if len(cursor) != 64 {
		return nil
	}
	data, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(data) != 16+sha256.Size || !hmac.Equal(data[16:], key.signature(audience, data[:16])) {
		return nil
	}
	if int64(binary.BigEndian.Uint64(data)) <= now.UnixMilli() {
		return nil
	}
	after := int64(binary.BigEndian.Uint64(data[8:]))
	return &after
}
