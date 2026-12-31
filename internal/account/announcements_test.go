package account

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestTimedAnnouncements(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, db := t.Context(), openTest(t)
		s := googleService(db)
		register := func(name string) Grant {
			t.Helper()
			user, err := registerTest(ctx, s, Input{Name: name, Password: "test-password"}, "")
			if err != nil {
				t.Fatal(err)
			}
			return user
		}
		admin, reader := register("Admin"), register("Reader")
		s.options.AdminID = admin.Session.ID
		now := time.Now()
		for _, cutoff := range []int64{-1, now.UnixMilli(), maxAnnouncementDeadline + 1} {
			if err := s.SendLiveAnnouncementUntil(ctx, admin.Token, "Invalid", true, cutoff); err != ErrAnnouncementDeadline {
				t.Fatalf("accepted invalid cutoff %d: %v", cutoff, err)
			}
		}
		if err := s.SendAnnouncement(ctx, admin.Token, "Standard", true); err != nil {
			t.Fatal(err)
		}
		long := now.Add(2 * time.Minute).UnixMilli()
		short := now.Add(time.Minute).UnixMilli()
		if err := s.SendLiveAnnouncementUntil(ctx, admin.Token, "Public", true, long); err != nil {
			t.Fatal(err)
		}
		if err := s.SendLiveAnnouncement(ctx, admin.Token, "Online only", true); err != nil {
			t.Fatal(err)
		}
		if err := s.SendLiveAnnouncementUntil(ctx, admin.Token, "Members", false, short); err != nil {
			t.Fatal(err)
		}
		signup := register("Newcomer")
		connect := func(member Grant, want int64) {
			t.Helper()
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			err := s.WatchInbox(ctx, member.Session, func(status InboxStatus) error {
				if status.Latest != want || status.Unread != int(want) {
					t.Errorf("got %+v on connection, want %d posts", status, want)
				}
				return context.Canceled
			})
			if err != context.Canceled {
				t.Fatal(err)
			}
		}
		latest := func(member Grant, want string) {
			t.Helper()
			got, err := s.LatestAnnouncement(ctx, member.Session)
			if err != nil || (got == nil) != (want == "") || got != nil && (got.Text != want || got.IncludeGuests) {
				t.Fatalf("latest: got %+v, want %q (%v)", got, want, err)
			}
		}
		latest(reader, "Standard") // An API read is not a stream connection.
		connect(reader, 3)
		connect(reader, 3) // Reconnection cannot grant the same timed mail twice.
		connect(signup, 2)
		latest(reader, "Members")
		latest(signup, "Members")
		guestCtx, cancel := context.WithCancel(ctx)
		if err := s.WatchGuestAnnouncements(guestCtx, func(posts []InboxEntry) {
			cancel()
			if len(posts) != 1 || posts[0].Text != "Public" || posts[0].DeliveryUntil != long || posts[0].IncludeGuests {
				t.Errorf("unexpected public replay: %+v", posts)
			}
		}); err != context.Canceled {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		latest(reader, "Public")
		latest(signup, "Public")
		connect(register("Later"), 1)
		time.Sleep(time.Minute)
		latest(reader, "Standard")
		latest(signup, "")
		connect(register("Late"), 0)
		if n, err := s.ClaimNotice(ctx, signup.Session); err != nil || n.Entry != nil || n.RetryMS != 0 {
			t.Fatalf("expired alerts replayed after a disconnect: %+v (%v)", n, err)
		}
		if err := s.SendMessage(ctx, admin.Token, "Newcomer", "Current"); err != nil {
			t.Fatal(err)
		}
		if n, err := s.ClaimNotice(ctx, signup.Session); err != nil || n.Entry == nil || n.Entry.Text != "Current" {
			t.Fatalf("expired alerts blocked new mail: %+v (%v)", n, err)
		}
		if inbox, err := s.Inbox(ctx, reader.Session); err != nil || len(inbox.Entries) != 3 ||
			inbox.Entries[0].DeliveryUntil != short || inbox.Entries[1].DeliveryUntil != long {
			t.Fatalf("lost delivered history: %+v (%v)", inbox, err)
		}
		// The last feed entry has expired. Its publication ID must stay spent.
		if err := s.SendLiveAnnouncement(ctx, admin.Token, "New", true); err != nil {
			t.Fatal(err)
		}
		var feed []InboxEntry
		if _, err := db.Get(ctx, announcementFeed, &feed); err != nil || len(feed) != 3 || feed[2].ID != 5 {
			t.Fatalf("unexpected feed after expiry: %+v (%v)", feed, err)
		}
		// The publisher never connected. Expired posts must remain manageable
		// even after the live feed drops them.
		posts, err := s.Announcements(ctx, admin.Token)
		if err != nil || len(posts) != 5 || posts[1].Text != "Members" {
			t.Fatalf("missing archived announcement: %+v (%v)", posts, err)
		}
		if err := s.DeleteAnnouncement(ctx, admin.Token, posts[1].AnnouncementKey); err != nil {
			t.Fatal(err)
		}
		if inbox, err := s.Inbox(ctx, reader.Session); err != nil || len(inbox.Entries) != 2 ||
			inbox.Entries[0].Text != "Public" || inbox.Entries[1].Text != "Standard" {
			t.Fatalf("unexpected inbox after removal: %+v (%v)", inbox, err)
		}
		latest(reader, "Standard")
	})
}

func TestTimedFeedRetention(t *testing.T) {
	var feed []InboxEntry
	for i := range inboxLimit + 1 {
		feed = append(feed, InboxEntry{ID: int64(i + 1), Live: true, DeliveryUntil: 10})
	}
	for i := range inboxLimit + 1 {
		feed = append(feed, InboxEntry{ID: int64(inboxLimit + i + 2)})
	}
	feed = feedWindow(feed, 9)
	if len(feed) != 2*inboxLimit || feed[0].ID != 2 || feed[inboxLimit].ID != inboxLimit+3 {
		t.Fatal("one-time broadcasts displaced timed posts")
	}
	if remaining := feedWindow(feed, 10); len(remaining) != inboxLimit || remaining[0].ID != inboxLimit+3 {
		t.Fatal("expired posts displaced one-time broadcasts")
	}
}

func TestTimedAnnouncementExpiresWhileInboxFull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		db := openTest(t)
		s := googleService(db)
		reader, err := registerTest(ctx, s, Input{Name: "Reader", Password: "test-password"}, "")
		if err != nil {
			t.Fatal(err)
		}
		var box mailbox
		for range inboxLimit {
			if err := box.add(InboxEntry{Text: "Pending"}, 1); err != nil {
				t.Fatal(err)
			}
		}
		save := func(tx storage.Tx) error {
			return tx.Put(inboxKey(reader.Session.ID), box, time.Time{})
		}
		post := InboxEntry{ID: 1, Text: "Brief", Announcement: true, Live: true, DeliveryUntil: time.Now().Add(time.Second).UnixMilli()}
		if err := db.Run(ctx, func(tx storage.Tx) error {
			if err := publishAnnouncement(tx, post); err != nil {
				return err
			}
			return save(tx)
		}); err != nil {
			t.Fatal(err)
		}
		err = s.WatchInbox(ctx, reader.Session, func(status InboxStatus) error {
			if status.Latest != inboxLimit {
				t.Fatalf("expired post was delivered: %+v", status)
			}
			if !status.Pending {
				return context.Canceled
			}
			time.Sleep(time.Second)
			box.ShownThrough = inboxLimit
			return db.Run(ctx, save)
		})
		if err != context.Canceled {
			t.Fatal(err)
		}
		if wait, err := s.deliverLive(ctx, reader.Session, []InboxEntry{post}); err != nil || wait {
			t.Fatal("transaction should not wait for an expired notice", err)
		}
		if got, err := s.LatestAnnouncement(ctx, reader.Session); err != nil || got != nil {
			t.Fatal("expired post surfaced in lobby", got, err)
		}
	})
}

func TestFeedCursorIgnoresEarlierSessions(t *testing.T) {
	var events feedCursor
	advance := func(ids ...int64) []InboxEntry {
		t.Helper()
		var window []InboxEntry
		for _, id := range ids {
			window = append(window, InboxEntry{ID: id, Announcement: true, Live: true})
		}
		raw, err := json.Marshal(window)
		if err != nil {
			t.Fatal(err)
		}
		fresh, err := events.advance(raw)
		if err != nil {
			t.Fatal(err)
		}
		return fresh
	}
	if before := advance(1, 2); len(before) != 0 {
		t.Fatal("replayed earlier stream", before)
	}
	if batch := advance(2, 4, 7); len(batch) != 2 || batch[0].ID != 4 || batch[1].ID != 7 {
		t.Fatal("coalesced events", batch)
	}
	if replay := advance(4, 7); len(replay) != 0 {
		t.Fatal("replayed duplicate snapshot", replay)
	}
}

func TestLobbyPostKeepsPublicationOrder(t *testing.T) {
	var box mailbox
	newer := InboxEntry{ID: 12, Announcement: true, Text: "Standard", IncludeGuests: true}
	older := InboxEntry{ID: 11, Announcement: true, Text: "Live", Live: true}
	if err := box.addAnnouncement(newer); err != nil {
		t.Fatal(err)
	}
	box.LastAnnouncement = newer.ID
	if err := box.addAnnouncement(older); err != nil {
		t.Fatal(err)
	}
	box.LastLive = older.ID
	for range inboxLimit {
		box.ShownThrough = box.latest()
		if err := box.add(InboxEntry{Text: "Private"}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := box.LobbyPost; got == nil || got.Text != "Standard" || got.Live || got.IncludeGuests {
		t.Fatalf("delayed stream or private mail replaced the lobby post: %+v", got)
	}
}

func TestLiveAnnouncementWaitsForInboxSpace(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	db := openTest(t)
	s := googleService(db)
	player, err := registerTest(ctx, s, Input{Name: "Reader", Password: "reader-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var box mailbox
	for range inboxLimit {
		if err := box.add(InboxEntry{Text: "Pending"}, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(inboxKey(player.Session.ID), box, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	err = s.WatchInbox(ctx, player.Session, func(status InboxStatus) error {
		switch status.Latest {
		case inboxLimit:
			err := db.Run(ctx, func(tx storage.Tx) error {
				return publishAnnouncement(tx, InboxEntry{Announcement: true, Live: true, Text: "Still here"})
			})
			if err != nil {
				return err
			}
			n, err := s.ClaimNotice(ctx, player.Session)
			if err != nil {
				return err
			}
			if n.Entry == nil || n.Entry.Text != "Pending" {
				t.Fatal("existing notification lost", n)
			}
			return s.AcknowledgeNotice(ctx, player.Session, n.Entry.ID, n.Token)
		case inboxLimit + 1:
			cancel()
		}
		return nil
	})
	if err != context.Canceled {
		t.Fatalf("watch stopped: %v", err)
	}
	got, err := s.LatestAnnouncement(t.Context(), player.Session)
	if err != nil || got == nil || !got.Live || got.Text != "Still here" {
		t.Fatal("missing live post", got, err)
	}
}

func TestLatestAnnouncementFromExistingInbox(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	player, err := registerTest(ctx, s, Input{Name: "Reader", Password: "reader-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	key := inboxKey(player.Session.ID)
	old := mailbox{LastAnnouncement: 5, ShownThrough: 2}
	for _, entry := range []InboxEntry{
		{Announcement: true, Text: "Older"}, {Announcement: true, Text: "Current"}, {Text: "Private"},
	} {
		if err := old.add(entry, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(key, old, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LatestAnnouncement(ctx, player.Session)
	// Only the cross-inbox deletion key is new on the legacy copy.
	old.Entries[1].ensureKey()
	if err != nil || got == nil || *got != old.Entries[1] || got.Live {
		t.Fatalf("wrong legacy post: %+v (%v)", got, err)
	}
	var saved mailbox
	if _, err := db.Get(ctx, key, &saved); err != nil || saved.LobbyPost == nil || *saved.LobbyPost != *got ||
		saved.latest() != 3 || saved.ShownThrough != 2 || saved.ReadThrough != 0 {
		t.Fatalf("unexpected mailbox after upgrade: %+v (%v)", saved, err)
	}
}

func TestInboxLobbyPostID(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	check := func(want int64) Inbox {
		t.Helper()
		box, err := s.Inbox(ctx, reader.Session)
		if err != nil || box.LobbyPostID != want || box.ReadThrough != 0 {
			t.Fatalf("lobby hint %d, want %d, read through %d, error %v", box.LobbyPostID, want, box.ReadThrough, err)
		}
		return box
	}
	check(0)
	if err := s.SendMessage(ctx, admin.Token, reader.Session.Name, "Private"); err != nil {
		t.Fatal(err)
	}
	check(0)
	if err := s.SendAnnouncement(ctx, admin.Token, "Lobby", false); err != nil {
		t.Fatal(err)
	}
	top := check(2).Entries[0]
	if top.AnnouncementKey != "1" || top.ID != 2 {
		t.Fatal("expected different publication and local IDs", top)
	}
	// The lobby can retain the post after 100 newer personal deliveries.
	key := inboxKey(reader.Session.ID)
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		var b mailbox
		if _, err := tx.Get(key, &b); err != nil {
			return err
		}
		for range inboxLimit {
			b.ShownThrough = b.latest()
			if err := b.add(InboxEntry{Text: "Private"}, 1); err != nil {
				return err
			}
		}
		return tx.Put(key, b, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	for _, entry := range check(2).Entries {
		if entry.Announcement {
			t.Fatal("lobby copy reinserted into inbox")
		}
	}
	if err := s.DeleteAnnouncement(ctx, admin.Token, top.AnnouncementKey); err != nil {
		t.Fatal(err)
	}
	check(0)
}

func TestAnnouncementOrderAcrossDevices(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	admin, err := registerTest(ctx, s, Input{Name: "Publisher", Password: "admin-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	member, err := registerTest(ctx, s, Input{Name: "Reader", Password: "reader-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SendAnnouncement(ctx, admin.Token, "First", false); err != nil {
		t.Fatal(err)
	}
	var stored mailbox
	if found, err := db.Get(ctx, inboxKey(member.Session.ID), &stored); err != nil || found {
		t.Fatal("publishing should not enumerate and write offline inboxes", err)
	}
	if err := s.SendGift(ctx, admin.Token, "Reader", "left:fish"); err != nil {
		t.Fatal(err)
	}
	first, err := s.ClaimNotice(ctx, member.Session)
	if err != nil || first.Entry == nil || !first.Entry.Announcement || first.Entry.Text != "First" {
		t.Fatal("later gift jumped ahead of the announcement", first, err)
	}
	if err := s.SendAnnouncement(ctx, admin.Token, "Second", true); err != nil {
		t.Fatal(err)
	}
	// Other instances importing an announcement must preserve a live claim.
	var clients sync.WaitGroup
	for range 4 {
		clients.Go(func() {
			box, err := New(db, Options{}).Inbox(ctx, member.Session)
			if err != nil || len(box.Entries) != 3 || box.Entries[0].Text != "Second" ||
				box.Entries[1].Item != "left:fish" || box.Entries[2] != *first.Entry {
				t.Errorf("unexpected mail after concurrent import: %+v (%v)", box, err)
			}
		})
	}
	clients.Wait()
	if err := s.AcknowledgeNotice(ctx, member.Session, first.Entry.ID, first.Token); err != nil {
		t.Fatal(err)
	}
	next, err := s.ClaimNotice(ctx, member.Session)
	if err != nil || next.Entry == nil || next.Entry.Item != "left:fish" || next.Entry.Announcement {
		t.Fatal("wrong second notice", next, err)
	}
}

func TestAnnouncementRetentionAndFullInbox(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	for i := 0; i <= inboxLimit; i++ {
		if err := db.Run(ctx, func(tx storage.Tx) error {
			return publishAnnouncement(tx, InboxEntry{Text: fmt.Sprint(i), Announcement: true})
		}); err != nil {
			t.Fatal(err)
		}
	}
	var history []InboxEntry
	if _, err := db.Get(ctx, announcementLog, &history); err != nil || len(history) != inboxLimit || history[0].ID != 2 {
		t.Fatal("unexpected history window", len(history), err)
	}

	// The earliest unacknowledged private message must not be displaced.
	var box mailbox
	if err := box.add(InboxEntry{Text: "Private"}, 1); err != nil {
		t.Fatal(err)
	}
	collect := func(tx storage.Tx) error { return box.collectAnnouncements(tx, removalWindow{}) }
	if err := db.Run(ctx, collect); err != nil {
		t.Fatal(err)
	}
	if len(box.Entries) != inboxLimit || box.Entries[inboxLimit-1].Text != "Private" ||
		box.Entries[inboxLimit-2].Text != "1" || box.LastAnnouncement != inboxLimit {
		t.Fatal("overflow lost personal mail or consumed a queued announcement")
	}
	box.ShownThrough = 1
	if err := db.Run(ctx, collect); err != nil {
		t.Fatal(err)
	}
	if box.LastAnnouncement != inboxLimit+1 || box.Entries[0].Text != fmt.Sprint(inboxLimit) ||
		box.Entries[0].ID != inboxLimit+1 || box.Entries[inboxLimit-1].Text != "1" {
		t.Fatal("did not resume at the first queued announcement")
	}
}
