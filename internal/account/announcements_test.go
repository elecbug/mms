package account

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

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
	if err != nil || got == nil || *got != old.Entries[1] || got.Live {
		t.Fatalf("wrong legacy post: %+v (%v)", got, err)
	}
	var saved mailbox
	if _, err := db.Get(ctx, key, &saved); err != nil || saved.LobbyPost == nil || *saved.LobbyPost != *got ||
		saved.latest() != 3 || saved.ShownThrough != 2 || saved.ReadThrough != 0 {
		t.Fatalf("unexpected mailbox after upgrade: %+v (%v)", saved, err)
	}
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
	if err := db.Run(ctx, box.collectAnnouncements); err != nil {
		t.Fatal(err)
	}
	if len(box.Entries) != inboxLimit || box.Entries[inboxLimit-1].Text != "Private" ||
		box.Entries[inboxLimit-2].Text != "1" || box.LastAnnouncement != inboxLimit {
		t.Fatal("overflow lost personal mail or consumed a queued announcement")
	}
	box.ShownThrough = 1
	if err := db.Run(ctx, box.collectAnnouncements); err != nil {
		t.Fatal(err)
	}
	if box.LastAnnouncement != inboxLimit+1 || box.Entries[0].Text != fmt.Sprint(inboxLimit) ||
		box.Entries[0].ID != inboxLimit+1 || box.Entries[inboxLimit-1].Text != "1" {
		t.Fatal("did not resume at the first queued announcement")
	}
}
