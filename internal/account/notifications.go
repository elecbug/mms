package account

import (
	"context"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

// NotificationView lives for one request. Looking up the session first
// determines the keys for the second, batched read. Never load statistics
// to restore equipped items for a response containing only counters.
type NotificationView struct {
	Session Session
	box     mailbox
	latest  int64
	feed    []InboxEntry
}

func (s *Service) Notifications(ctx context.Context, token string) (*NotificationView, error) {
	session, err := s.sessionRecord(ctx, token)
	if err != nil {
		return nil, err
	}
	view := &NotificationView{Session: session}
	if session.Guest {
		return view, nil
	}
	var owner credential
	read := map[string]any{nameKey(session.Name): &owner}
	if session.SuspendUntil != PermanentSuspension {
		read[inboxKey(session.ID)] = &view.box
		read[announcementHead] = &view.latest
		read[announcementFeed] = &view.feed
	}
	if err := s.db.GetAll(ctx, read); err != nil {
		return nil, err
	}
	if !session.belongsTo(&owner) || !time.Now().Before(session.ExpiresAt) {
		return nil, ErrSession
	}
	view.Session.apply(owner)
	return view, nil
}

// GuestNotifications returns the public part of the feed. A nil cursor
// starts a new visit. Only the server can establish a previous position.
func (s *Service) GuestNotifications(ctx context.Context, after *int64) ([]InboxEntry, int64, error) {
	var posts []InboxEntry
	if _, err := s.db.Get(ctx, announcementFeed, &posts); err != nil {
		return nil, 0, err
	}
	var cursor feedCursor
	if after != nil {
		cursor.ready, cursor.last = true, *after
	}
	now := time.Now().UnixMilli()
	public, _ := guestPosts(posts, now)
	fresh := cursor.consume(public, now)
	return fresh, cursor.last, nil
}

// MemberNotifications reads counters and imports new announcements when
// necessary. A quiet tab needs no write, transaction or background watch.
// The mailbox's LastLive deduplicates delivery across devices and servers.
func (s *Service) MemberNotifications(ctx context.Context, view *NotificationView, after *int64) (*InboxStatus, int64, error) {
	session := view.Session
	if session.Guest || session.key == "" || session.SuspendUntil == PermanentSuspension {
		return nil, 0, ErrSession
	}
	b, latest, feed := &view.box, view.latest, view.feed

	// Remember the baseline while this tab stays visible, including when
	// pending popups fill the mailbox. On reconnect only timed posts qualify.
	var baseline int64
	if after != nil {
		baseline = *after
	} else if len(feed) != 0 {
		baseline = feed[len(feed)-1].ID
	}
	now := time.Now().UnixMilli()
	var live []InboxEntry
	var removed bool
	for _, post := range feed {
		if post.Removed != "" {
			removed = removed || post.ID > b.Revision
		} else if post.Live && post.ID > b.LastLive && !post.expired(now) && (post.ID > baseline || post.DeliveryUntil != 0) {
			live = append(live, post)
		}
	}
	if !removed && (b.countAfter(b.ShownThrough) >= inboxLimit || (latest <= b.LastAnnouncement && len(live) == 0)) {
		return b.status(), baseline, nil
	}

	// Retry delivery against the committed state. A withdrawal, concurrent
	// claim, cutoff or a second tab may have won the race since the batch read.
	var status *InboxStatus
	err := s.updateInbox(ctx, session, func(tx storage.Tx, box *mailbox) (bool, error) {
		before := box.LastLive
		if _, err := box.importLive(tx, live); err != nil {
			return false, err
		}
		status = box.status()
		return before != box.LastLive, nil
	})
	return status, baseline, err
}
