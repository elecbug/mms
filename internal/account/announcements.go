package account

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

// Publish once, independent of the number of members. The small sequence
// document lets signups and connected tabs skip reading the message history.
const (
	announcementHead = "mms_announcements/latest"
	announcementLog  = "mms_announcements/history"
)

func publishAnnouncement(tx storage.Tx, entry InboxEntry) error {
	var history []InboxEntry // oldest first
	if _, err := tx.Get(announcementLog, &history); err != nil {
		return err
	}
	entry.ID = 1
	if n := len(history); n != 0 {
		entry.ID += history[n-1].ID
	}
	entry.CreatedAt = time.Now().UnixMilli()
	history = append(history, entry)
	if len(history) > inboxLimit {
		history = history[len(history)-inboxLimit:]
	}
	if err := tx.Put(announcementLog, history, time.Time{}); err != nil {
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
		entry.IncludeGuests = false // Only the shared log needs the audience flag.
		if err := b.add(entry, entry.CreatedAt); err != nil {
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

// WatchGuestAnnouncements establishes a baseline without replaying history.
// A single storage update can include several posts. Filter every entry on
// the server and send only explicitly public announcements, in order.
func (s *Service) WatchGuestAnnouncements(ctx context.Context, emit func([]InboxEntry)) error {
	var cursor int64
	ready := false
	return s.db.Watch(ctx, announcementLog, func(raw []byte) error {
		var history []InboxEntry
		if raw != nil {
			if err := json.Unmarshal(raw, &history); err != nil {
				return err
			}
		}
		var public []InboxEntry
		for _, entry := range history {
			if entry.ID <= cursor {
				continue
			}
			cursor = entry.ID
			if ready && entry.Announcement && entry.IncludeGuests {
				public = append(public, InboxEntry{
					ID: entry.ID, CreatedAt: entry.CreatedAt, Text: entry.Text, Announcement: true,
				})
			}
		}
		if !ready || len(public) > 0 {
			emit(public)
		}
		ready = true
		return nil
	})
}

// WatchInbox combines the two initial snapshots and all later updates. The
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
	var status, last *InboxStatus
	var cursor, pending int64
	latest := int64(-1)
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case raw := <-announcements:
			latest = 0
			if raw != nil {
				if err := json.Unmarshal(raw, &latest); err != nil {
					return err
				}
			}
		case raw := <-inbox:
			// Keep only counters between events, never the member's message history.
			var box mailbox
			if raw != nil {
				if err := json.Unmarshal(raw, &box); err != nil {
					return err
				}
			}
			cursor = box.LastAnnouncement
			pending = box.latest() - box.ShownThrough
			status = &InboxStatus{
				LastGift: box.LastGift,
				Latest:   box.latest(), Pending: pending > 0,
				Unread: min(len(box.Entries), int(box.latest()-box.ReadThrough)),
			}
		}
		if status == nil || latest < 0 {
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
