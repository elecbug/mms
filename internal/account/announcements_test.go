package account

import (
	"fmt"
	"sync"
	"testing"

	"github.com/elecbug/mms/internal/storage"
)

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
