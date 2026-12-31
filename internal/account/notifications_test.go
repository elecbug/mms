package account

import (
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestNotificationFullInbox(t *testing.T) {
	s, admin, reader := announcementAccounts(t)
	ctx := t.Context()
	var box mailbox
	for range inboxLimit {
		if err := box.add(InboxEntry{Text: "Pending"}, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(inboxKey(reader.Session.ID), box, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	takeSnapshot := func() *NotificationView {
		t.Helper()
		view, err := s.Notifications(ctx, reader.Token)
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	var cursor *int64
	check := func(view *NotificationView, latest int64) {
		t.Helper()
		status, next, err := s.MemberNotifications(ctx, view, cursor)
		if err != nil || status.Latest != latest || !status.Pending {
			t.Fatalf("unexpected status %+v, want latest %d, err %v", status, latest, err)
		}
		cursor = &next
	}
	publish := func(text string) {
		t.Helper()
		if err := s.SendLiveAnnouncement(ctx, admin.Token, text, false); err != nil {
			t.Fatal(err)
		}
	}
	freeSlot := func() {
		t.Helper()
		notice, err := s.ClaimNotice(ctx, reader.Session)
		if err != nil || notice.Entry == nil {
			t.Fatal(notice, err)
		}
		if err := s.AcknowledgeNotice(ctx, reader.Session, notice.Entry.ID, notice.Token); err != nil {
			t.Fatal(err)
		}
	}

	publish("Before subscription")
	check(takeSnapshot(), inboxLimit)
	publish("Withdraw")
	publish("Retain")
	check(takeSnapshot(), inboxLimit)
	freeSlot()
	// A publisher on another instance can delete a post after the batch
	// read but before the delivery transaction. Never resurrect that copy.
	old := takeSnapshot()
	if err := s.DeleteAnnouncement(ctx, admin.Token, "2"); err != nil {
		t.Fatal(err)
	}
	check(old, inboxLimit+1)
	freeSlot()
	check(takeSnapshot(), inboxLimit+1)
	got, err := s.Inbox(ctx, reader.Session)
	if err != nil || len(got.Entries) != inboxLimit || got.Entries[0].Text != "Retain" || got.Entries[1].Text != "Pending" {
		t.Fatal("wrong live delivery after the mailbox freed space", err)
	}
}
