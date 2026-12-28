package account

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

// Publish once, independent of the number of members. The small sequence
// document lets signups and connected tabs skip reading the standard history.
const (
	announcementHead = "mms_announcements/latest"
	announcementLog  = "mms_announcements/history"
	// Only active streams consume this window. Live posts must never
	// displace a standard post from the backlog for absent members.
	announcementFeed = "mms_announcements/feed"
)

func publishAnnouncement(tx storage.Tx, entry InboxEntry) error {
	// Use one publication order for both audiences, even on different
	// instances. Only standard announcements advance the offline cursor.
	var history, feed []InboxEntry
	if _, err := tx.Get(announcementFeed, &feed); err != nil {
		return err
	}
	var latest int64
	if entry.Live {
		if _, err := tx.Get(announcementHead, &latest); err != nil {
			return err
		}
	} else {
		if _, err := tx.Get(announcementLog, &history); err != nil {
			return err
		}
		if n := len(history); n > 0 {
			latest = history[n-1].ID
		}
	}
	if n := len(feed); n > 0 {
		latest = max(latest, feed[n-1].ID)
	}
	entry.ID = latest + 1
	entry.CreatedAt = time.Now().UnixMilli()
	appendPost := func(key string, posts []InboxEntry) error {
		posts = append(posts, entry)
		return tx.Put(key, posts[max(0, len(posts)-inboxLimit):], time.Time{})
	}
	if entry.Live || entry.IncludeGuests {
		if err := appendPost(announcementFeed, feed); err != nil || entry.Live {
			return err
		}
	}
	if err := appendPost(announcementLog, history); err != nil {
		return err
	}
	return tx.Put(announcementHead, entry.ID, time.Time{})
}

// Serialize signup with publication, without relying on wall clocks or
// credential change times. Existing members start at zero.
func startInbox(tx storage.Tx, id string) error {
	var latest int64
	if _, err := tx.Get(announcementHead, &latest); err != nil || latest == 0 {
		return err
	}
	return tx.Put(inboxKey(id), mailbox{LastAnnouncement: latest}, time.Time{})
}

// A member's local IDs, popup lease and read cursor stay independent of
// the global sequence. Save imported entries and the cursor atomically.
func (b *mailbox) collectAnnouncements(tx storage.Tx) error {
	if b.latest()-b.ShownThrough >= inboxLimit {
		return nil
	}
	var latest int64
	if _, err := tx.Get(announcementHead, &latest); err != nil || latest <= b.LastAnnouncement {
		return err
	}
	var history []InboxEntry
	if _, err := tx.Get(announcementLog, &history); err != nil {
		return err
	}
	for _, entry := range history {
		if entry.ID <= b.LastAnnouncement {
			continue
		}
		if err := b.addAnnouncement(entry); err != nil {
			if err == ErrInboxFull {
				// Resume as soon as another notification is acknowledged.
				break
			}
			return err
		}
		b.LastAnnouncement = entry.ID
	}
	return nil
}

func (b *mailbox) addAnnouncement(entry InboxEntry) error {
	entry.IncludeGuests = false
	if err := b.add(entry, entry.CreatedAt); err != nil {
		return err
	}
	// The two watches can arrive in either order. Retain the newest
	// published post even if private mail pushes it out of the inbox.
	if entry.ID > max(b.LastAnnouncement, b.LastLive) {
		post := b.Entries[0]
		b.LobbyPost = &post
	}
	return nil
}

func (s *Service) LatestAnnouncement(ctx context.Context, session Session) (*InboxEntry, error) {
	var post *InboxEntry
	err := s.updateInbox(ctx, session, func(b *mailbox) (bool, error) {
		post = b.LobbyPost
		if post != nil {
			return false, nil
		}
		// Backfill older accounts once, using only their delivered mail.
		for i := range b.Entries {
			if b.Entries[i].Announcement {
				post = &b.Entries[i]
				b.LobbyPost = post
				return true, nil
			}
		}
		return false, nil
	})
	return post, err
}

// Each connected tab has its own baseline. The account cursor prevents
// two browsers or two servers from delivering the same live event twice.
func (s *Service) deliverLive(ctx context.Context, session Session, posts []InboxEntry) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return s.updateInbox(ctx, session, func(b *mailbox) (bool, error) {
		before := b.LastLive
		for _, post := range posts {
			if post.ID <= b.LastLive {
				continue
			}
			if err := b.addAnnouncement(post); err != nil {
				if err == ErrInboxFull {
					break
				}
				return false, err
			}
			b.LastLive = post.ID
		}
		return before != b.LastLive, nil
	})
}

// Each stream starts from its own first snapshot and receives only later
// publications. A single storage update can include multiple announcements.
type feedCursor struct {
	ready bool
	last  int64
}

func (c *feedCursor) advance(raw []byte) ([]InboxEntry, error) {
	var posts []InboxEntry
	if raw != nil {
		if err := json.Unmarshal(raw, &posts); err != nil {
			return nil, err
		}
	}
	var fresh []InboxEntry
	for _, entry := range posts {
		if entry.ID <= c.last {
			continue
		}
		c.last = entry.ID
		if c.ready && entry.Announcement {
			fresh = append(fresh, entry)
		}
	}
	c.ready = true
	return fresh, nil
}

// Only explicitly public announcements may be sent to a guest.
func (s *Service) WatchGuestAnnouncements(ctx context.Context, emit func([]InboxEntry)) error {
	var cursor feedCursor
	return s.db.Watch(ctx, announcementFeed, func(raw []byte) error {
		initial := !cursor.ready
		posts, err := cursor.advance(raw)
		if err != nil {
			return err
		}
		var public []InboxEntry
		for _, entry := range posts {
			if entry.IncludeGuests {
				public = append(public, InboxEntry{
					ID: entry.ID, CreatedAt: entry.CreatedAt, Text: entry.Text, Announcement: true, Live: entry.Live,
				})
			}
		}
		if initial || len(public) > 0 {
			emit(public)
		}
		return nil
	})
}

// WatchInbox combines the initial snapshots and all later updates. The
// client only receives counters. Message text requires an authenticated read.
func (s *Service) WatchInbox(ctx context.Context, session Session, emit func(InboxStatus) error) error {
	if session.Guest || session.key == "" {
		return ErrSession
	}
	ctx, cancel := context.WithCancelCause(ctx)
	var watches sync.WaitGroup
	defer watches.Wait()
	defer cancel(nil)
	watch := func(key string) <-chan []byte {
		ch := make(chan []byte)
		watches.Go(func() {
			cancel(s.db.Watch(ctx, key, func(raw []byte) error {
				select {
				case ch <- raw:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}))
		})
		return ch
	}
	inbox, announcements := watch(inboxKey(session.ID)), watch(announcementHead)
	feed := watch(announcementFeed)
	var events feedCursor
	var live []InboxEntry
	var status, last *InboxStatus
	var cursor, lastLive, pending int64
	latest := int64(-1)
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case raw := <-feed:
			posts, err := events.advance(raw)
			if err != nil {
				return err
			}
			for _, post := range posts {
				if post.Live && len(live) < inboxLimit {
					live = append(live, post)
				}
			}
		case raw := <-announcements:
			latest = 0
			if raw != nil {
				if err := json.Unmarshal(raw, &latest); err != nil {
					return err
				}
			}
		case raw := <-inbox:
			// Keep only counters from the member's inbox between events.
			var box mailbox
			if raw != nil {
				if err := json.Unmarshal(raw, &box); err != nil {
					return err
				}
			}
			cursor, lastLive = box.LastAnnouncement, box.LastLive
			pending = box.latest() - box.ShownThrough
			status = &InboxStatus{
				LastGift: box.LastGift,
				Latest:   box.latest(), Pending: pending > 0,
				Unread: min(len(box.Entries), int(box.latest()-box.ReadThrough)),
			}
		}
		if status == nil || latest < 0 || !events.ready {
			continue
		}
		// A full inbox may free space after a popup is acknowledged.
		// Only this connection retains the pending live deliveries.
		for len(live) > 0 && live[0].ID <= lastLive {
			live = live[1:]
		}
		if len(live) > 0 && pending < inboxLimit {
			if err := s.deliverLive(ctx, session, live); err != nil {
				return err
			}
			continue
		}
		if latest > cursor && pending < inboxLimit {
			// Import under the same session check as a claim. The inbox watch
			// will deliver the resulting snapshot, including any concurrent mail.
			if err := s.syncInbox(ctx, session); err != nil {
				return err
			}
			continue
		}
		if last == nil || *last != *status {
			if err := emit(*status); err != nil {
				return err
			}
			last = status
		}
	}
}

func (s *Service) syncInbox(ctx context.Context, session Session) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	_, err := s.Inbox(ctx, session)
	return err
}
