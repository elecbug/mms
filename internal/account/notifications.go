package account

import (
	"context"
	"time"
)

// NotificationView lives for one request. Never load statistics to restore
// equipped items for a response containing only counters.
type NotificationView struct {
	Session     Session
	LobbyPostID *int64 // Member-local ID. Zero means there is no current lobby post.
	box         mailbox
	latest      int64
	feed        []InboxEntry
}

func (s *Service) Notifications(ctx context.Context, token string) (*NotificationView, error) {
	var view NotificationView
	session, owner, err := s.readSession(ctx, token, func(paths sessionPaths, read map[string]any) {
		view = NotificationView{}
		if paths.inbox != "" {
			read[paths.inbox] = &view.box
			read[announcementHead] = &view.latest
		}
		if paths.owner == "" || paths.inbox != "" {
			read[announcementFeed] = &view.feed
		}
	})
	if err != nil {
		return nil, err
	}
	if owner != nil {
		session.apply(*owner)
	}
	view.Session = session
	return &view, nil
}

// GuestNotifications returns the public part of the feed. A nil cursor
// starts a new visit. Only the server can establish a previous position.
func (s *Service) GuestNotifications(ctx context.Context, view *NotificationView, after *int64) ([]InboxEntry, int64, error) {
	posts := view.feed
	if !view.Session.Guest {
		// A signed-out visitor has no session to batch with the feed.
		if _, err := s.db.Get(ctx, announcementFeed, &posts); err != nil {
			return nil, 0, err
		}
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

// Offer a cheap comparison when a member first visits or has pending mail.
// Use the same mailbox as the counters, including the winning transaction
// on a retry. Quiet refreshes need no extra scan or header.
func (v *NotificationView) memberStatus(b *mailbox, first bool) *InboxStatus {
	status := b.status()
	v.LobbyPostID = nil
	if status.Latest != 0 && (first || status.Pending) {
		var id int64
		if post := b.latestPost(time.Now().UnixMilli()); post != nil {
			id = post.ID
		}
		v.LobbyPostID = &id
	}
	return status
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
	if !removed && (b.full() || (latest <= b.LastAnnouncement && len(live) == 0)) {
		return view.memberStatus(b, after == nil), baseline, nil
	}

	// Retry delivery against the committed state. A withdrawal, concurrent
	// claim, cutoff or a second tab may have won the race since the batch read.
	var status *InboxStatus
	err := s.updateInbox(ctx, session, func(box *inboxUpdate) (bool, error) {
		before := box.LastLive
		if _, err := box.importLive(live); err != nil {
			return false, err
		}
		status = view.memberStatus(&box.mailbox, after == nil)
		return before != box.LastLive, nil
	})
	return status, baseline, err
}
