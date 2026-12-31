package account

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

const (
	announcementRemovals = "mms_announcements/removals"
	liveArchive          = "mms_announcements/live_history"
)

// Local inbox IDs differ per recipient. Before publication keys existed,
// only these four fields survived unchanged in every delivered copy.
func (e *InboxEntry) ensureKey() {
	if e.Announcement && e.AnnouncementKey == "" {
		e.AnnouncementKey = "legacy-" + digest(fmt.Sprintf("%d/%t/%d/%s", e.CreatedAt, e.Live, e.DeliveryUntil, e.Text))
	}
}

// Keep common catch-ups to a single small read. An inbox dormant for more
// than a window can check just its own retained keys against durable markers.
type removalWindow struct {
	Revision int64
	Since    int64
	Keys     []string
}

func removalKey(key string) string { return "mms_announcement_removals/" + digest(key) }

// A recent window answers every withdrawal since its last rotation.
// Only older copies need durable markers. Read each distinct outstanding
// key once, even if it appears in the inbox and the lobby.
func (w removalWindow) removed(tx storage.Tx, older []string) (map[string]bool, error) {
	gone := make(map[string]bool, len(w.Keys))
	for _, key := range w.Keys {
		gone[key] = true
	}
	if len(older) == 0 {
		return gone, nil
	}
	markers := make(map[string]*json.RawMessage)
	read := make(map[string]any)
	for _, key := range older {
		if !gone[key] && markers[key] == nil {
			markers[key] = new(json.RawMessage)
			read[removalKey(key)] = markers[key]
		}
	}
	if len(read) > 0 {
		if err := tx.GetAll(read); err != nil {
			return nil, err
		}
	}
	for key, marker := range markers {
		if len(*marker) != 0 {
			gone[key] = true
		}
	}
	return gone, nil
}

// Limit historical marker reads to the available popup slots. A withdrawn
// post may leave room for another batch. A delayed event may be overtaken
// by a newer one, so check the delivery cursor again at an order change.
func (b *inboxUpdate) liveRemovals(posts []InboxEntry, now int64) (map[string]bool, int, error) {
	w := b.window
	if w.Revision < b.Revision {
		// A missing or older window cannot prove a queued event survived.
		w.Since = b.Revision
	}
	n := len(posts)
	var older []string
	if b.LastLive < w.Since {
		free := inboxLimit - b.countAfter(b.ShownThrough)
		n = min(n, max(1, free))
		last := b.LastLive
		for i, post := range posts[:n] {
			if post.ID <= b.LastLive || post.expired(now) {
				continue
			}
			if post.ID <= last {
				n = i
				break
			}
			last = post.ID
			if post.ID < w.Since {
				post.ensureKey()
				older = append(older, post.AnnouncementKey)
			}
		}
	}
	gone, err := w.removed(b.tx, older)
	return gone, n, err
}

func (b *mailbox) applyRemovals(tx storage.Tx, window removalWindow) error {
	var older []string
	check := func(entry *InboxEntry) {
		if !entry.Announcement {
			return
		}
		entry.ensureKey()
		if b.Revision < window.Since {
			older = append(older, entry.AnnouncementKey)
		}
	}
	for i := range b.Entries {
		check(&b.Entries[i])
	}
	if b.LobbyPost != nil {
		check(b.LobbyPost)
	}
	for i := range b.TimedLobby {
		check(&b.TimedLobby[i].Entry)
	}
	if window.Revision <= b.Revision {
		return nil
	}
	keys, err := window.removed(tx, older)
	if err != nil {
		return err
	}
	b.removeAnnouncements(keys, window.Revision)
	return nil
}

func (b *mailbox) removeAnnouncements(keys map[string]bool, revision int64) {
	b.Revision = revision
	if next := b.nextNotice(); next != nil && keys[next.AnnouncementKey] {
		b.Claim, b.ClaimUntil = "", 0
	}
	b.LastID = b.latest()
	b.Entries = slices.DeleteFunc(b.Entries, func(e InboxEntry) bool { return keys[e.AnnouncementKey] })
	if b.LobbyPost != nil && keys[b.LobbyPost.AnnouncementKey] {
		b.LobbyPost, b.LobbyPublication = nil, 0
	}
	b.TimedLobby = slices.DeleteFunc(b.TimedLobby, func(p timedLobbyPost) bool { return keys[p.Entry.AnnouncementKey] })
	// Preserve a newly visible fallback in the same write. A concurrent
	// lobby read no longer has to update the same mailbox a second time.
	if b.LobbyPost == nil {
		b.retainLobbyPost(b.latestPost(time.Now().UnixMilli()))
	}
}

// The admin view includes the broadcast windows even if the publisher's
// stream was disconnected. Also include older copies retained in their mail.
type announcementSources struct {
	history, feed, archive, delivered []InboxEntry
	box                               mailbox
	removals                          removalWindow
}

func (a *announcementSources) load(tx storage.Tx, admin string) error {
	b := &a.box
	read := map[string]any{inboxKey(admin): b, announcementRemovals: &a.removals}
	for _, src := range a.documents() {
		read[src.key] = src.entries
	}
	if err := tx.GetAll(read); err != nil {
		return err
	}
	if err := b.applyRemovals(tx, a.removals); err != nil {
		return err
	}
	a.delivered = b.Entries
	if b.LobbyPost != nil {
		a.delivered = append(a.delivered, *b.LobbyPost)
	}
	for _, timed := range b.TimedLobby {
		a.delivered = append(a.delivered, timed.Entry)
	}
	return nil
}

type announcementDocument struct {
	key     string
	entries *[]InboxEntry
}

func (a *announcementSources) documents() []announcementDocument {
	return []announcementDocument{{announcementLog, &a.history}, {announcementFeed, &a.feed}, {liveArchive, &a.archive}}
}

func (a *announcementSources) posts() []InboxEntry {
	seen := make(map[string]bool)
	posts := make([]InboxEntry, 0)
	for _, source := range [][]InboxEntry{a.history, a.feed, a.archive, a.delivered} {
		for _, post := range source {
			if !post.Announcement {
				continue
			}
			post.ensureKey()
			if !seen[post.AnnouncementKey] {
				seen[post.AnnouncementKey] = true
				posts = append(posts, post)
			}
		}
	}
	slices.SortStableFunc(posts, func(a, b InboxEntry) int { return comparePosts(b, a) })
	return posts
}

func comparePosts(a, b InboxEntry) int {
	// New keys are the global publication sequence. A delayed import can
	// have a higher local ID than a post published after it.
	x, errA := strconv.ParseInt(a.AnnouncementKey, 10, 64)
	y, errB := strconv.ParseInt(b.AnnouncementKey, 10, 64)
	if errA == nil && errB == nil {
		return cmp.Compare(x, y)
	}
	return cmp.Or(cmp.Compare(a.CreatedAt, b.CreatedAt), cmp.Compare(a.ID, b.ID))
}

func (s *Service) Announcements(ctx context.Context, token string) ([]InboxEntry, error) {
	var posts []InboxEntry
	err := s.withAdmin(ctx, token, func(tx storage.Tx, admin string) error {
		var src announcementSources
		if err := src.load(tx, admin); err != nil {
			return err
		}
		posts = src.posts()
		return nil
	})
	return posts, err
}

func (s *Service) DeleteAnnouncement(ctx context.Context, token, key string) error {
	return s.withAdmin(ctx, token, func(tx storage.Tx, admin string) error {
		var src announcementSources
		if err := src.load(tx, admin); err != nil {
			return err
		}
		posts := src.posts()
		i := slices.IndexFunc(posts, func(post InboxEntry) bool { return post.AnnouncementKey == key })
		if i < 0 {
			return ErrAnnouncementMissing
		}
		window := src.removals
		var latest int64
		if _, err := tx.Get(announcementHead, &latest); err != nil {
			return err
		}
		if n := len(src.feed); n != 0 {
			latest = max(latest, src.feed[n-1].ID)
		}
		if len(window.Keys) >= inboxLimit {
			window.Since, window.Keys = window.Revision, nil
		}
		window.Revision = latest + 1
		window.Keys = append(window.Keys, key)
		// The publisher usually refreshes both inbox and lobby immediately.
		// We already read this mailbox. Only save it if it held this post.
		if slices.ContainsFunc(src.delivered, func(e InboxEntry) bool { return e.Announcement && e.AnnouncementKey == key }) {
			src.box.removeAnnouncements(map[string]bool{key: true}, window.Revision)
			if err := tx.Put(inboxKey(admin), src.box, time.Time{}); err != nil {
				return err
			}
		}
		// Allocate a new event ID before removing the original. Even an
		// otherwise empty feed must never reuse a spent publication ID.
		now := time.Now().UnixMilli()
		for _, doc := range src.documents() {
			before := len(*doc.entries)
			entries := slices.DeleteFunc(*doc.entries, func(entry InboxEntry) bool {
				entry.ensureKey()
				return entry.Announcement && entry.AnnouncementKey == key
			})
			if doc.key == announcementFeed {
				event := InboxEntry{ID: window.Revision, CreatedAt: now, Removed: key, IncludeGuests: posts[i].IncludeGuests}
				entries = feedWindow(append(entries, event), now)
			} else if len(entries) == before {
				continue
			}
			if err := tx.Put(doc.key, entries, time.Time{}); err != nil {
				return err
			}
		}
		if err := tx.Put(removalKey(key), struct{}{}, time.Time{}); err != nil {
			return err
		}
		return tx.Put(announcementRemovals, window, time.Time{})
	})
}
