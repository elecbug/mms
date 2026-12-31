package account

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

type markerReads struct {
	storage.Tx
	batches []int
}

func (r *markerReads) GetAll(dst map[string]any) error {
	r.batches = append(r.batches, len(dst))
	return r.Tx.GetAll(dst)
}

func TestWithdrawalMarkerBatches(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	now := time.Now().UnixMilli()
	var posts []InboxEntry
	for id := int64(1); id <= 5; id++ {
		posts = append(posts, InboxEntry{
			ID: id, Announcement: true, AnnouncementKey: strconv.FormatInt(id, 10),
			Live: true, CreatedAt: now, DeliveryUntil: now + 60000 - id,
		})
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(removalKey("2"), struct{}{}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	recent := removalWindow{Revision: 8, Keys: []string{"2", "4"}}
	rotated := removalWindow{Since: 7, Revision: 8, Keys: []string{"4"}}
	survivors := []string{"5", "3", "1"}
	for _, test := range []struct {
		name      string
		window    removalWindow
		delivered bool
		fill      int
		queue     []InboxEntry
		batches   []int
		keys      []string
	}{
		{name: "recent inbox", window: recent, delivered: true, keys: survivors},
		{name: "recent queue", window: recent, queue: posts, keys: survivors},
		{name: "rotated inbox", window: rotated, delivered: true, batches: []int{4}, keys: survivors},
		{name: "rotated queue", window: rotated, queue: posts, batches: []int{4}, keys: survivors},
		// The first candidate is withdrawn. Read the next one to fill
		// the final slot, without checking the rest of the queue.
		{name: "one slot", window: rotated, fill: inboxLimit - 1, queue: posts[1:], batches: []int{1, 1}, keys: []string{"3"}},
		// A late candidate is worth checking only if the newer one was withdrawn.
		{name: "overtaken", window: rotated, queue: []InboxEntry{posts[2], posts[0]}, batches: []int{1}, keys: []string{"3"}},
		{name: "still eligible", window: rotated, queue: []InboxEntry{posts[1], posts[0]}, batches: []int{1, 1}, keys: []string{"1"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := db.Run(ctx, func(tx storage.Tx) error {
				r := &markerReads{Tx: tx}
				b := inboxUpdate{tx: r, window: test.window}
				for range test.fill {
					if err := b.add(InboxEntry{Text: "Mail"}, now); err != nil {
						return err
					}
				}
				if test.delivered {
					for _, post := range posts {
						if err := b.addAnnouncement(post); err != nil {
							return err
						}
						b.LastLive = post.ID
					}
				}
				if err := b.applyRemovals(r, test.window); err != nil {
					return err
				}
				if _, err := b.importLive(test.queue); err != nil {
					return err
				}
				var keys []string
				for _, entry := range b.Entries {
					if entry.Announcement {
						keys = append(keys, entry.AnnouncementKey)
					}
				}
				if !slices.Equal(r.batches, test.batches) || !slices.Equal(keys, test.keys) ||
					len(b.TimedLobby) != len(test.keys) || len(b.Entries) != test.fill+len(test.keys) ||
					strconv.FormatInt(b.LastLive, 10) != test.keys[0] {
					t.Errorf("marker reads=%v entries=%v live=%d", r.batches, keys, b.LastLive)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func announcementAccounts(t *testing.T) (*Service, Grant, Grant) {
	t.Helper()
	s := googleService(openTest(t))
	register := func(name string) Grant {
		user, err := registerTest(t.Context(), s, Input{Name: name, Password: "member-password"}, "")
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	admin, reader := register("Publisher"), register("Reader")
	s.options.AdminID = admin.Session.ID
	return s, admin, reader
}

func TestRemoveClaimedAnnouncement(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	for range 2 {
		if err := s.SendAnnouncement(ctx, admin.Token, "Same text", false); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SendGift(ctx, admin.Token, "Reader", "left:fish"); err != nil {
		t.Fatal(err)
	}
	first, err := s.ClaimNotice(ctx, reader.Session)
	if err != nil || first.Entry == nil || first.Entry.ID != 1 {
		t.Fatal(first, err)
	}
	if err := s.DeleteAnnouncement(ctx, admin.Token, first.Entry.AnnouncementKey); err != nil {
		t.Fatal(err)
	}
	second, err := s.ClaimNotice(ctx, reader.Session)
	if err != nil || second.Entry == nil || second.Entry.ID != 2 || second.Entry.AnnouncementKey == first.Entry.AnnouncementKey {
		t.Fatal("a deleted lease blocked the next announcement", second, err)
	}
	if err := s.AcknowledgeNotice(ctx, reader.Session, second.Entry.ID, first.Token); err != ErrNotice {
		t.Fatal("old token should not acknowledge the next notification", err)
	}
	if err := s.ReadInbox(ctx, reader.Session, second.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAnnouncement(ctx, admin.Token, second.Entry.AnnouncementKey); err != nil {
		t.Fatal(err)
	}
	gift, err := s.ClaimNotice(ctx, reader.Session)
	if err != nil || gift.Entry == nil || gift.Entry.ID != 3 || gift.Entry.Item != "left:fish" {
		t.Fatal("lost gift after withdrawals", gift, err)
	}
	if err := s.AcknowledgeNotice(ctx, reader.Session, 3, gift.Token); err != nil {
		t.Fatal(err)
	}
	err = s.WatchInbox(ctx, reader.Session, func(status InboxStatus) error {
		if status.Pending || status.Unread != 1 || status.LastGift != 3 || status.Latest != 3 {
			t.Errorf("wrong surviving counters: %+v", status)
		}
		return ErrNotice
	})
	if err != ErrNotice {
		t.Fatal(err)
	}
}

func TestWithdrawalUpdatesOnlyDeliveredAdminCopy(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	load := func(u Grant) mailbox {
		t.Helper()
		var b mailbox
		if ok, err := s.db.Get(ctx, inboxKey(u.Session.ID), &b); err != nil || !ok {
			t.Fatal("missing mailbox", err)
		}
		return b
	}
	publish := func() Notice {
		t.Helper()
		if err := s.SendAnnouncement(ctx, admin.Token, "Same text", false); err != nil {
			t.Fatal(err)
		}
		n, err := s.ClaimNotice(ctx, admin.Session)
		if err != nil || n.Entry == nil || n.Token == "" {
			t.Fatal(n, err)
		}
		return n
	}
	original := publish()
	if err := s.AcknowledgeNotice(ctx, admin.Session, original.Entry.ID, original.Token); err != nil {
		t.Fatal(err)
	}
	withdrawn := publish()
	if err := s.SendMessage(ctx, admin.Token, reader.Session.Name, "Private"); err != nil {
		t.Fatal(err)
	}
	key := withdrawn.Entry.AnnouncementKey
	if err := s.DeleteAnnouncement(ctx, admin.Token, key); err != nil {
		t.Fatal(err)
	}
	// Inspect storage before a GET can repair either mailbox.
	b := load(admin)
	if b.Revision == 0 || b.LastID != withdrawn.Entry.ID || b.Claim != "" || b.ClaimUntil != 0 ||
		len(b.Entries) != 1 || b.LobbyPost == nil || *b.LobbyPost != *original.Entry || b.Entries[0] != *original.Entry {
		t.Fatalf("incomplete withdrawal for admin: %+v", b)
	}
	if old := load(reader); old.Revision != 0 || len(old.Entries) != 3 || old.Entries[1].AnnouncementKey != key {
		t.Fatalf("unexpected fan-out: %+v", old)
	}
	if err := s.AcknowledgeNotice(ctx, admin.Session, withdrawn.Entry.ID, withdrawn.Token); err != ErrNotice {
		t.Fatal("stale popup lease accepted", err)
	}
	if err := s.DeleteAnnouncement(ctx, admin.Token, key); err != ErrAnnouncementMissing {
		t.Fatal("repeated withdrawal", err)
	}
	box, err := s.Inbox(ctx, reader.Session)
	if err != nil || len(box.Entries) != 2 || box.Entries[0].Text != "Private" ||
		box.Entries[1].AnnouncementKey != original.Entry.AnnouncementKey {
		t.Fatal("incorrect catch-up", box, err)
	}
	if next := publish(); next.Entry.ID <= withdrawn.Entry.ID {
		t.Fatal("reused local ID", next.Entry)
	}
}

func TestWithdrawalWithoutAdminDelivery(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	if err := s.SendLiveAnnouncementUntil(ctx, admin.Token, "Undelivered", false, time.Now().Add(time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	posts, err := s.Announcements(ctx, admin.Token)
	if err != nil || len(posts) != 1 {
		t.Fatal(posts, err)
	}
	if err := s.DeleteAnnouncement(ctx, admin.Token, posts[0].AnnouncementKey); err != nil {
		t.Fatal(err)
	}
	for _, u := range []Grant{admin, reader} {
		if ok, err := s.db.Get(ctx, inboxKey(u.Session.ID), &mailbox{}); err != nil || ok {
			t.Fatal("withdrawal created an empty mailbox", err)
		}
	}
}

func TestRemovedLiveCannotReturn(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	until := time.Now().Add(time.Hour).UnixMilli()
	if err := s.SendLiveAnnouncementUntil(ctx, admin.Token, "Temporary", true, until); err != nil {
		t.Fatal(err)
	}
	posts, err := s.Announcements(ctx, admin.Token)
	if err != nil || len(posts) != 1 {
		t.Fatal(posts, err)
	}
	if wait, err := s.deliverLive(ctx, reader.Session, posts); err != nil || !wait {
		t.Fatal(wait, err)
	}
	// The newer standard publication supersedes an unexpired live post.
	if err := s.SendAnnouncement(ctx, admin.Token, "Replacement", false); err != nil {
		t.Fatal(err)
	}
	top, err := s.LatestAnnouncement(ctx, reader.Session)
	if err != nil || top == nil || top.Text != "Replacement" {
		t.Fatal(top, err)
	}
	if err := s.DeleteAnnouncement(ctx, admin.Token, top.AnnouncementKey); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LatestAnnouncement(ctx, reader.Session); err != nil || got == nil || got.Text != "Temporary" {
		t.Fatal("missing unexpired fallback", got, err)
	}
	if err := s.DeleteAnnouncement(ctx, admin.Token, posts[0].AnnouncementKey); err != nil {
		t.Fatal(err)
	}
	// A second stream took its snapshot before the admin deleted the post.
	if wait, err := s.deliverLive(ctx, admin.Session, posts); err != nil || wait {
		t.Fatal("stale delivery accepted after withdrawal", wait, err)
	}
	if got, err := s.LatestAnnouncement(ctx, reader.Session); err != nil || got != nil {
		t.Fatal("unexpected fallback", got, err)
	}
	if err := s.SendAnnouncement(ctx, admin.Token, "Next", true); err != nil {
		t.Fatal(err)
	}
	box, err := s.Inbox(ctx, reader.Session)
	if err != nil || len(box.Entries) != 1 || box.Entries[0].ID != 3 || box.Entries[0].AnnouncementKey == top.AnnouncementKey {
		t.Fatal("reused a local or global ID", box, err)
	}
}

func TestRemoveLegacyAnnouncementAfterOfflineWindow(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	// Older mailbox copies have local IDs and omit the public audience flag.
	post := InboxEntry{ID: 7, CreatedAt: 123, Announcement: true, IncludeGuests: true, Text: "Before upgrade"}
	old := mailbox{LastAnnouncement: post.ID}
	if err := old.add(InboxEntry{Text: post.Text}, post.CreatedAt); err != nil {
		t.Fatal(err)
	}
	legacy := post
	legacy.IncludeGuests = false
	if err := old.add(legacy, post.CreatedAt); err != nil {
		t.Fatal(err)
	}
	old.LobbyPost = &old.Entries[0]
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		for k, v := range map[string]any{
			announcementHead: post.ID, announcementLog: []InboxEntry{post}, announcementFeed: []InboxEntry{post},
			inboxKey(reader.Session.ID): old,
		} {
			if err := tx.Put(k, v, time.Time{}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	posts, err := s.Announcements(ctx, admin.Token)
	if err != nil || len(posts) != 1 || posts[0].AnnouncementKey == "" {
		t.Fatal(posts, err)
	}
	if err := s.DeleteAnnouncement(ctx, admin.Token, posts[0].AnnouncementKey); err != nil {
		t.Fatal(err)
	}
	// Force a catch-up from the durable marker after the recent batch rotates.
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(announcementRemovals, removalWindow{Since: 8, Revision: 10, Keys: []string{"9"}}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	box, err := s.Inbox(ctx, reader.Session)
	if err != nil || len(box.Entries) != 1 || box.Entries[0] != old.Entries[1] {
		t.Fatal("private message was not preserved", box, err)
	}
	if got, err := s.LatestAnnouncement(ctx, reader.Session); err != nil || got != nil {
		t.Fatal("withdrawn legacy lobby post returned", got, err)
	}
}
