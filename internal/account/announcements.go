package account

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

// Publish once, independent of the number of members. The small sequence
// document lets signups and connected tabs skip reading the standard history.
const (
	announcementHead = "mms_announcements/latest"
	announcementLog  = "mms_announcements/history"
	// Visible checks and older streams use this window. Live posts must never
	// displace a standard post from the backlog for absent members.
	announcementFeed = "mms_announcements/feed"
	// JavaScript Date cannot represent larger Unix millisecond timestamps.
	maxAnnouncementDeadline = 8_640_000_000_000_000
)

func (e InboxEntry) expired(now int64) bool {
	return e.DeliveryUntil != 0 && e.DeliveryUntil <= now
}

// Keep separate bounded windows for active deadlines, one-time events and
// deletions. Withdrawing a post cannot displace an unrelated notification.
func feedWindow(posts []InboxEntry, now int64) []InboxEntry {
	timed, ordinary, removed := 0, 0, 0
	start := len(posts)
	for i := len(posts) - 1; i >= 0; i-- {
		post := posts[i]
		if post.Removed != "" {
			if removed == inboxLimit {
				continue
			}
			removed++
		} else if post.DeliveryUntil != 0 {
			if post.expired(now) || timed == inboxLimit {
				continue
			}
			timed++
		} else {
			if ordinary == inboxLimit {
				continue
			}
			ordinary++
		}
		start--
		posts[start] = post
	}
	return posts[start:]
}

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
	// Assign the next ID before pruning expired posts, even if all have expired.
	if n := len(feed); n > 0 {
		latest = max(latest, feed[n-1].ID)
	}
	entry.ID = latest + 1
	entry.AnnouncementKey = strconv.FormatInt(entry.ID, 10)
	entry.CreatedAt = time.Now().UnixMilli()
	if entry.DeliveryUntil != 0 && (!entry.Live || entry.expired(entry.CreatedAt) || entry.DeliveryUntil > maxAnnouncementDeadline) {
		return ErrAnnouncementDeadline
	}
	if entry.Live {
		// Expired posts can still be in readers' mail. Keep an admin-only
		// window independent of delivery eligibility and the publisher's tab.
		var archive []InboxEntry
		if _, err := tx.Get(liveArchive, &archive); err != nil {
			return err
		}
		archive = append(archive, entry)
		if err := tx.Put(liveArchive, archive[max(0, len(archive)-inboxLimit):], time.Time{}); err != nil {
			return err
		}
	}
	if entry.Live || entry.IncludeGuests {
		feed = feedWindow(append(feed, entry), entry.CreatedAt)
		if err := tx.Put(announcementFeed, feed, time.Time{}); err != nil || entry.Live {
			return err
		}
	}
	history = append(history, entry)
	if err := tx.Put(announcementLog, history[max(0, len(history)-inboxLimit):], time.Time{}); err != nil {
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
func (b *mailbox) collectAnnouncements(tx storage.Tx, window removalWindow) error {
	if err := b.applyRemovals(tx, window); err != nil {
		return err
	}
	if b.countAfter(b.ShownThrough) >= inboxLimit {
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
				return nil
			}
			return err
		}
		b.LastAnnouncement = entry.ID
	}
	// The head stays spent even when the latest publication was removed.
	b.LastAnnouncement = latest
	return nil
}

// A timed post can outlive a newer one. Keep enough information to restore
// eligible posts even after unrelated mail has filled the reader's inbox.
// The publication ID is never returned in place of the member's local ID.
type timedLobbyPost struct {
	Publication int64
	Entry       InboxEntry
}

func (b *mailbox) addAnnouncement(entry InboxEntry) error {
	entry.ensureKey()
	entry.IncludeGuests = false
	if err := b.add(entry, entry.CreatedAt); err != nil {
		return err
	}
	// Older mailboxes predate timed delivery. A signup's offline cursor
	// alone does not designate a delivered post.
	if b.LobbyPost != nil && b.LobbyPublication == 0 {
		b.LobbyPublication = max(b.LastAnnouncement, b.LastLive)
	}
	if entry.ID <= b.LobbyPublication {
		return nil
	}
	// Separate watches can arrive out of publication order. Discard only
	// older posts that cannot become visible again after this one.
	b.TimedLobby = slices.DeleteFunc(b.TimedLobby, func(p timedLobbyPost) bool {
		return p.Publication < entry.ID && (entry.DeliveryUntil == 0 || p.Entry.DeliveryUntil <= entry.DeliveryUntil)
	})
	if entry.DeliveryUntil == 0 {
		post := b.Entries[0]
		b.LobbyPost = &post
		b.LobbyPublication = entry.ID
	} else {
		// Timed posts all arrive through the monotonically increasing live cursor.
		b.TimedLobby = append(b.TimedLobby, timedLobbyPost{Publication: entry.ID, Entry: b.Entries[0]})
		if len(b.TimedLobby) > inboxLimit {
			b.TimedLobby = b.TimedLobby[1:]
		}
	}
	return nil
}

func (b *mailbox) latestPost(now int64) *InboxEntry {
	post := b.LobbyPost
	consider := func(p *InboxEntry) {
		if p.Announcement && !p.expired(now) && (post == nil || comparePosts(*p, *post) > 0) {
			post = p
		}
	}
	for i := range b.TimedLobby {
		consider(&b.TimedLobby[i].Entry)
	}
	// Deletion can make an earlier, previously superseded announcement
	// eligible again. Only look at posts actually delivered to this user.
	for i := range b.Entries {
		consider(&b.Entries[i])
	}
	return post
}

func (b *mailbox) retainLobbyPost(post *InboxEntry) bool {
	if b.LobbyPost != nil || post == nil || post.DeliveryUntil != 0 {
		return false
	}
	// The entries slice may be compacted by a later deletion in this
	// transaction. Keep the lobby copy independent of the slice.
	entry := *post
	b.LobbyPost = &entry
	b.LobbyPublication = max(b.LastAnnouncement, b.LastLive)
	return true
}

func (s *Service) LatestAnnouncement(ctx context.Context, session Session) (*InboxEntry, error) {
	var post *InboxEntry
	err := s.updateInbox(ctx, session, func(_ storage.Tx, b *mailbox) (bool, error) {
		post = b.latestPost(time.Now().UnixMilli())
		return b.retainLobbyPost(post), nil
	})
	return post, err
}

// Each connected tab has its own baseline. The account cursor prevents
// two browsers or two servers from delivering the same live event twice.
func (s *Service) deliverLive(ctx context.Context, session Session, posts []InboxEntry) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var awaitSnapshot bool
	err := s.updateInbox(ctx, session, func(tx storage.Tx, b *mailbox) (bool, error) {
		before := b.LastLive
		var err error
		awaitSnapshot, err = b.importLive(tx, posts)
		return before != b.LastLive, err
	})
	return awaitSnapshot, err
}

func (b *mailbox) importLive(tx storage.Tx, posts []InboxEntry) (bool, error) {
	// Recheck on transaction retries. If every queued post has expired,
	// there may be no further inbox event to wake this stream.
	now := time.Now().UnixMilli()
	awaitSnapshot := false
	for _, post := range posts {
		if post.expired(now) {
			continue
		}
		if post.ID <= b.LastLive {
			awaitSnapshot = true
			continue
		}
		// A queued live event can outlast a deletion, including on a
		// different instance while this mailbox was full.
		if post.ID < b.Revision {
			post.ensureKey()
			if gone, err := removedAnnouncement(tx, post.AnnouncementKey); err != nil {
				return false, err
			} else if gone {
				continue
			}
		}
		awaitSnapshot = true
		if err := b.addAnnouncement(post); err != nil {
			if err == ErrInboxFull {
				break
			}
			return false, err
		}
		b.LastLive = post.ID
	}
	return awaitSnapshot, nil
}

// On connection only unexpired timed posts qualify. After that a single
// storage update can include several new publications of either kind.
type feedCursor struct {
	ready    bool
	last     int64
	revision int64
}

func (c *feedCursor) advance(raw []byte) ([]InboxEntry, error) {
	var posts []InboxEntry
	if raw != nil {
		if err := json.Unmarshal(raw, &posts); err != nil {
			return nil, err
		}
	}
	return c.consume(posts, time.Now().UnixMilli()), nil
}

func (c *feedCursor) consume(posts []InboxEntry, now int64) []InboxEntry {
	var fresh []InboxEntry
	for _, entry := range posts {
		if entry.ID <= c.last {
			continue
		}
		c.last = entry.ID
		if entry.Removed != "" {
			c.revision = entry.ID
			fresh = append(fresh, InboxEntry{Removed: entry.Removed})
			continue
		}
		if entry.Announcement && !entry.expired(now) && (c.ready || entry.Live && entry.DeliveryUntil != 0) {
			fresh = append(fresh, entry)
		}
	}
	c.ready = true
	return fresh
}

func (s *Service) WatchGuestAnnouncements(ctx context.Context, emit func([]InboxEntry)) error {
	initial := true
	return s.WatchGuestFeed(ctx, func(fresh, _ []InboxEntry) {
		if initial || len(fresh) != 0 {
			emit(fresh)
		}
		initial = false
	})
}

// Fresh posts go to existing guests. The active subset is also available to
// guests who connect later to a shared subscription on the same instance.
func (s *Service) WatchGuestFeed(ctx context.Context, emit func(fresh, active []InboxEntry)) error {
	var cursor feedCursor
	return s.db.Watch(ctx, announcementFeed, func(raw []byte) error {
		var posts []InboxEntry
		if raw != nil {
			if err := json.Unmarshal(raw, &posts); err != nil {
				return err
			}
		}
		now := time.Now().UnixMilli()
		public, active := guestPosts(posts, now)
		emit(cursor.consume(public, now), active)
		return nil
	})
}

// Use the same allowlist for public snapshots and older streaming clients.
func guestPosts(posts []InboxEntry, now int64) (public, active []InboxEntry) {
	for _, entry := range posts {
		if entry.Removed != "" && entry.IncludeGuests {
			// Reconnects must also clear posts retained on a hidden page.
			removal := InboxEntry{Removed: entry.Removed}
			active = append(active, removal)
			public = append(public, entry)
			continue
		}
		if !entry.Announcement || !entry.IncludeGuests || entry.expired(now) {
			continue
		}
		entry.ensureKey()
		post := InboxEntry{
			ID: entry.ID, CreatedAt: entry.CreatedAt, Text: entry.Text, Announcement: true,
			Live: entry.Live, DeliveryUntil: entry.DeliveryUntil, AnnouncementKey: entry.AnnouncementKey,
		}
		public = append(public, post)
		if post.Live && post.DeliveryUntil != 0 {
			active = append(active, post)
		}
	}
	return public, active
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
	var cursor, lastLive int64
	var pending int
	latest := int64(-1)
	for {
		var fresh []InboxEntry
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case raw := <-feed:
			var err error
			fresh, err = events.advance(raw)
			if err != nil {
				return err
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
			pending = box.countAfter(box.ShownThrough)
			status = box.status()
		}
		// A full inbox may free space after a popup is acknowledged.
		// Only this connection retains the pending live deliveries.
		now := time.Now().UnixMilli()
		live = slices.DeleteFunc(live, func(p InboxEntry) bool {
			return p.ID <= lastLive || p.expired(now)
		})
		for _, post := range fresh {
			if post.Removed != "" {
				live = slices.DeleteFunc(live, func(queued InboxEntry) bool {
					queued.ensureKey()
					return queued.AnnouncementKey == post.Removed
				})
				continue
			}
			if post.Live && post.ID > lastLive && len(live) < 2*inboxLimit {
				live = append(live, post)
			}
		}
		if status == nil || latest < 0 || !events.ready {
			continue
		}
		if status.Revision < events.revision {
			if err := s.syncInbox(ctx, session); err != nil {
				return err
			}
			continue
		}
		if len(live) > 0 && pending < inboxLimit {
			if awaitSnapshot, err := s.deliverLive(ctx, session, live); err != nil {
				return err
			} else if awaitSnapshot {
				continue
			}
			// Nothing in this batch still qualifies for delivery.
			live = nil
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
