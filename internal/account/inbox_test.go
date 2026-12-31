package account

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

type blockedAccountDB struct {
	storage.DB
	calls int
}

func (db *blockedAccountDB) Run(ctx context.Context, _ func(storage.Tx) error) error {
	db.calls++
	<-ctx.Done()
	return ctx.Err()
}

func TestInboxWriterCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &blockedAccountDB{}
		s := &Service{db: db}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		for i, step := range []struct {
			id, session string
			want        int
		}{{"member", "a", 1}, {"member", "b", 1}, {"other", "c", 2}} {
			u := Session{Identity: Identity{ID: step.id}, key: step.session}
			go func() {
				var err error
				if i == 0 {
					_, err = s.Inbox(ctx, u)
				} else {
					_, err = s.LatestAnnouncement(ctx, u)
				}
				if err != context.Canceled {
					t.Errorf("canceled mailbox request returned %v", err)
				}
			}()
			synctest.Wait()
			if db.calls != step.want {
				t.Errorf("got %d concurrent transactions, want %d", db.calls, step.want)
			}
		}
		cancel()
		synctest.Wait()
		s.inboxWriters.Range(func(id, _ any) bool {
			t.Errorf("leaked writer for %v", id)
			return true
		})
	})
}

func TestInboxDeliveryAndRecovery(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	admin, err := registerTest(ctx, s, Input{Name: "Admin", Password: "admin-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	user := Input{Name: "Mailbox", Password: "member-password"}
	member, err := registerTest(ctx, s, user, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", " \n ", "\u200b", "hi\x00cat", "hi\u202etest", strings.Repeat("나", 501)} {
		if err := s.SendMessage(ctx, admin.Token, user.Name, invalid); err != ErrMessage {
			t.Errorf("invalid message accepted: %v", err)
		}
	}
	text := strings.Repeat("😸", 500)
	if err := s.SendMessage(ctx, admin.Token, user.Name, text); err != nil {
		t.Fatal(err)
	}
	if err := s.SendGift(ctx, admin.Token, user.Name, "left:fish"); err != nil {
		t.Fatal(err)
	}
	if err := s.SendGift(ctx, admin.Token, user.Name, "left:fish"); err != ErrGiftOwned {
		t.Fatal(err)
	}
	other, err := s.Authenticate(ctx, "login", user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	// Competing sessions on different instances see one lease.
	var claims [2]Notice
	var clients sync.WaitGroup
	for i, grant := range []Grant{member, other} {
		clients.Go(func() {
			notice, err := New(db, Options{}).ClaimNotice(ctx, grant.Session)
			if err != nil {
				t.Error(err)
			}
			claims[i] = notice
		})
	}
	clients.Wait()
	first, blocked := claims[0], claims[1]
	if first.Entry == nil {
		first, blocked = blocked, first
	}
	if first.Entry == nil || first.Entry.Text != text || first.Entry.ID != 1 || first.Token == "" ||
		blocked.Entry != nil || blocked.Token != "" || blocked.RetryMS <= 0 {
		t.Fatalf("expected one claim, got %+v", claims)
	}
	// Simulate a closed tab with no acknowledgement, without waiting 30s.
	key := inboxKey(member.Session.ID)
	if err := db.Run(ctx, func(tx storage.Tx) error {
		var b mailbox
		if _, err := tx.Get(key, &b); err != nil {
			return err
		}
		b.ClaimUntil = time.Now().UnixMilli() - 1
		return tx.Put(key, b, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	retry, err := s.ClaimNotice(ctx, other.Session)
	if err != nil || retry.Entry == nil || *retry.Entry != *first.Entry || retry.Token == first.Token {
		t.Fatalf("missing retry: %+v %v", retry, err)
	}
	if err := s.AcknowledgeNotice(ctx, member.Session, 1, first.Token); err != ErrNotice {
		t.Fatal("stale claim accepted", err)
	}
	for range 2 {
		if err := s.AcknowledgeNotice(ctx, other.Session, 1, retry.Token); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ReadInbox(ctx, member.Session, 2); err != nil {
		t.Fatal(err)
	}
	gift, err := s.ClaimNotice(ctx, member.Session)
	if err != nil || gift.Entry == nil || gift.Entry.Item != "left:fish" || gift.Entry.ID != 2 {
		t.Fatal("reading suppressed a pending gift or duplicated an alert", gift, err)
	}
	if err := s.Logout(ctx, member.Token); err != nil {
		t.Fatal(err)
	}
	if err := s.AcknowledgeNotice(ctx, member.Session, 2, gift.Token); err != ErrSession {
		t.Fatal("revoked session acknowledged delivery", err)
	}
	if err := s.Manage(ctx, "delete", user, other.Token, ""); err != nil {
		t.Fatal(err)
	}
	if ok, err := db.Get(ctx, key, &mailbox{}); ok || err != nil {
		t.Fatal("account deletion retained inbox", err)
	}
}

func TestSharedGiftAliases(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	admin, err := registerTest(ctx, s, Input{Name: "Admin", Password: "admin-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	member, err := registerTest(ctx, s, Input{Name: "Paws", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	send := func(item string) error { return s.SendGift(ctx, admin.Token, "Paws", item) }
	for _, invalid := range []string{"hand:", "hand:trophy", "hand:fish:flag"} {
		if err := send(invalid); err != ErrAvatar {
			t.Fatalf("invalid prop %s: %v", invalid, err)
		}
	}
	for _, group := range []struct{ items, slots []string }{
		{[]string{"left:fish", "right:flag", "hand:milk"}, []string{"hand", "left", "right"}},
		{[]string{"hat:blue", "frame:mint", "accent:gold", "palette:rose"}, []string{"palette", "hat", "frame", "accent"}},
	} {
		for _, item := range group.items {
			if err := send(item); err != nil {
				t.Fatal(item, err)
			}
			_, value, _ := strings.Cut(item, ":")
			for _, slot := range group.slots {
				if err := send(slot + ":" + value); err != ErrGiftOwned {
					t.Fatalf("%s after %s: %v", slot, item, err)
				}
			}
		}
	}
	box, err := s.Inbox(ctx, member.Session)
	if err != nil || len(box.Entries) != 7 || box.Entries[0].Item != "palette:rose" || box.Entries[1].Item != "accent:gold" {
		t.Fatalf("expected one notification per distinct gift: %+v %v", box, err)
	}
}

func TestInboxRetention(t *testing.T) {
	var box mailbox
	for range inboxLimit {
		if err := box.add(InboxEntry{Text: "hi"}, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := box.add(InboxEntry{Text: "new"}, 2); err != ErrInboxFull || box.latest() != inboxLimit {
		t.Fatal("lost a pending message", err)
	}
	box.ShownThrough = 1
	if err := box.add(InboxEntry{Text: "new"}, 2); err != nil || len(box.Entries) != inboxLimit ||
		box.latest() != inboxLimit+1 || box.Entries[inboxLimit-1].ID != 2 {
		t.Fatal("retention lost sequence", err)
	}
}
