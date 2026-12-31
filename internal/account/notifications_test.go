package account

import (
	"strconv"
	"testing"
	"testing/synctest"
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

func TestNotificationPathsRevalidate(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	if err := s.SendMessage(ctx, admin.Token, reader.Session.Name, "private"); err != nil {
		t.Fatal(err)
	}
	read := func(locked bool) {
		t.Helper()
		view, err := s.Notifications(ctx, reader.Token)
		if err != nil || (view.Session.SuspendUntil == PermanentSuspension) != locked {
			t.Fatal("stale access on notification check", err)
		}
		if locked {
			if len(view.box.Entries) != 0 {
				t.Fatal("retained an inbox while locked")
			}
			if _, _, err := s.MemberNotifications(ctx, view, nil); err != ErrSession {
				t.Fatal("locked notification access", err)
			}
		} else if len(view.box.Entries) != 1 || view.box.Entries[0].Text != "private" {
			t.Fatal("wrong inbox after rediscovery")
		}
	}
	read(false)
	for _, wrong := range []sessionPaths{
		{},
		admin.Session.sessionPaths(),
		{owner: nameKey(reader.Session.Name), inbox: inboxKey(admin.Session.ID)},
	} {
		s.hints.remember(reader.Session.key, wrong)
		read(false)
		s.hints.remember(reader.Session.key, wrong)
		if current, err := s.SessionStatus(ctx, reader.Token); err != nil || current.ID != reader.Session.ID {
			t.Fatal("wrong session after rediscovering account paths", err)
		}
		if paths, ok := s.hints.lookup(reader.Session.key); !ok || paths != reader.Session.sessionPaths() {
			t.Fatal("session lookup did not refresh the notification paths")
		}
	}
	report := fileComplaint(t, s, admin, reader, 1)
	if _, err := s.ReviewReport(ctx, admin.Token, report.ID, ReportAction{Permanent: true, Reason: "spam"}); err != nil {
		t.Fatal(err)
	}
	read(true)
	if _, err := s.LobbyAccess(ctx, reader.Token); err != ErrSuspended {
		t.Fatal("a warm lookup bypassed permanent suspension", err)
	}
	if _, stats, err := s.MemberProfile(ctx, reader.Token); err != ErrSuspended || stats.Coins != nil {
		t.Fatal("permanently suspended member received a profile", err)
	}
	if _, err := s.Session(ctx, reader.Token); err != ErrSession {
		t.Fatal("a locked member could still join", err)
	}
	read(true)
	row := currentRestriction(t, s, admin, reader.Session.ID)
	if err := s.LiftRestrictions(ctx, admin.Token, LiftRequest{TargetID: row.TargetID, Version: row.Version, Suspend: true}); err != nil {
		t.Fatal(err)
	}
	read(false)
	// Even a well-formed device record cannot outlive the owner's index.
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		var owner credential
		key := nameKey(reader.Session.Name)
		if _, err := tx.Get(key, &owner); err != nil {
			return err
		}
		owner.SessionKeys = nil
		return tx.Put(key, owner, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionStatus(ctx, reader.Token); err != ErrSession {
		t.Fatal("revoked owner index bypassed by session status", err)
	}
	s.hints.remember(reader.Session.key, reader.Session.sessionPaths())
	if _, stats, err := s.MemberProfile(ctx, reader.Token); err != ErrSession || stats.Coins != nil {
		t.Fatal("revoked owner index bypassed by a profile read", err)
	}
	s.hints.remember(reader.Session.key, reader.Session.sessionPaths())
	if _, err := s.Notifications(ctx, reader.Token); err != ErrSession {
		t.Fatal("revoked owner index bypassed", err)
	}
	if _, ok := s.hints.lookup(reader.Session.key); ok {
		t.Fatal("revoked session kept warm")
	}
}

func TestNotificationHintBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var hints sessionHints
		for i := range sessionHintLimit + 1 {
			key := strconv.Itoa(i)
			hints.lookup(key)
			hints.remember(key, sessionPaths{})
		}
		if len(hints.paths) != sessionHintLimit {
			t.Fatal("unexpected number of paths", len(hints.paths))
		}
		time.Sleep(time.Minute)
		if _, ok := hints.lookup("0"); ok || len(hints.paths) != 0 {
			t.Fatal("paths survived rotation")
		}
	})
}

func TestNotificationGuestRediscovery(t *testing.T) {
	ctx := t.Context()
	s := googleService(openTest(t))
	guest, err := s.Authenticate(ctx, "guest", Input{Name: "Guest"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	getGuest := func() {
		t.Helper()
		view, err := s.Notifications(ctx, guest.Token)
		if err != nil || !view.Session.Guest || !view.Session.GuestIndexed || view.Session.ID != guest.Session.ID {
			t.Fatal("guest session not restored", err)
		}
	}
	getGuest()
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		if err := tx.Delete(guestIndexKey(guest.Session.ID)); err != nil {
			return err
		}
		guest.Session.GuestIndexed = false
		return tx.Put(guest.Session.key, guest.Session, guest.Session.ExpiresAt)
	}); err != nil {
		t.Fatal(err)
	}
	getGuest()
	// Exercise the application expiration check even before TTL deletes the record.
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		guest.Session.ExpiresAt = time.Now().Add(-time.Minute)
		return tx.Put(guest.Session.key, guest.Session, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Notifications(ctx, guest.Token); err != ErrSession {
		t.Fatal("expired guest received a notification view", err)
	}
}
