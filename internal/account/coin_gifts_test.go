package account

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestCoinGiftDelivery(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	admin, err := registerTest(ctx, s, Input{Name: "Admin", Password: "admin-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	player, err := registerTest(ctx, s, Input{Name: "Player", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	// Gifting must initialize legacy balances exactly once and preserve stats.
	key := "mms_stats/" + player.Session.ID
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(key, Stats{Wins: 8}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	const requestID = "retry-the-same-gift"
	results := make(chan error, 2)
	for _, name := range []string{" player ", player.Session.ID} {
		go func() {
			results <- s.SendCoins(ctx, admin.Token, name, 100000, requestID)
		}()
	}
	if a, b := <-results, <-results; a != nil || b != nil {
		t.Fatal("retry with the same account", a, b)
	}
	if err := s.SendCoins(ctx, admin.Token, "Player", 1, requestID); err != ErrCoinGiftConflict {
		t.Fatal("changed retry amount", err)
	}
	stats, err := s.Stats(ctx, player.Session)
	if err != nil || stats.Coins == nil || *stats.Coins != startingCoins+100000 || stats.Wins != 8 {
		t.Fatal("missing or duplicate grant", stats, err)
	}
	var saved Stats
	if _, err := db.Get(ctx, key, &saved); err != nil || saved.Achievements["dollar"].EarnedAt == 0 || saved.Inventory["dollar"].GrantedAt != 0 {
		t.Fatal("gifted coins did not earn the glasses in the same transaction", err, saved.Achievements)
	}
	if len(saved.PendingPerks) != 1 || saved.PendingPerks["dollar"] != saved.Achievements["dollar"].EarnedAt {
		t.Fatal("missing coin milestone notice", saved.PendingPerks)
	}
	notice, err := s.ClaimNotice(ctx, player.Session)
	if err != nil || notice.Entry == nil || notice.Entry.Coins != 100000 || notice.Entry.Item != "" {
		t.Fatal("missing coin notification", notice, err)
	}
	if err := s.AcknowledgeNotice(ctx, player.Session, notice.Entry.ID, notice.Token); err != nil {
		t.Fatal(err)
	}
	if next, err := s.ClaimNotice(ctx, player.Session); err != nil || next.Entry != nil {
		t.Fatal("duplicate notification", next, err)
	}
	if err := s.SendMessage(ctx, admin.Token, "Player", "Hi!"); err != nil {
		t.Fatal(err)
	}
	// Reconnecting tabs can still update the wallet after a later message.
	watch, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	done := errors.New("status received")
	var got InboxStatus
	err = s.WatchInbox(watch, player.Session, func(status InboxStatus) error {
		got = status
		return done
	})
	if err != done || got.LastGift != notice.Entry.ID || got.Latest != notice.Entry.ID+1 {
		t.Fatal("wrong gift counter", got, err)
	}
}

func TestCoinGiftRollback(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	admin, err := registerTest(ctx, s, Input{Name: "Admin", Password: "admin-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	player, err := registerTest(ctx, s, Input{Name: "Player", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	id := player.Session.ID
	seed := func(balance int, box mailbox) {
		t.Helper()
		if err := db.Run(ctx, func(tx storage.Tx) error {
			if err := tx.Put("mms_stats/"+id, Stats{Coins: &balance}, time.Time{}); err != nil {
				return err
			}
			return tx.Put(inboxKey(id), box, time.Time{})
		}); err != nil {
			t.Fatal(err)
		}
	}
	send := func() error {
		return s.SendCoins(ctx, admin.Token, id, 1, "retry-after-errors")
	}
	seed(int(maxCoinBalance), mailbox{})
	if err := send(); err != ErrCoinGiftBalance {
		t.Fatal("allowed overflow", err)
	}
	if box, err := s.Inbox(ctx, player.Session); err != nil || len(box.Entries) != 0 {
		t.Fatal("delivered notification despite overflow", box, err)
	}
	var full mailbox
	for range inboxLimit {
		if err := full.add(InboxEntry{Text: "Hi!"}, 1); err != nil {
			t.Fatal(err)
		}
	}
	seed(0, full)
	if err := send(); err != ErrInboxFull {
		t.Fatal("full inbox accepted a gift", err)
	}
	if stats, err := s.Stats(ctx, player.Session); err != nil || *stats.Coins != 0 {
		t.Fatal("balance changed on failure", stats, err)
	}
	seed(0, mailbox{})
	if err := send(); err != nil {
		t.Fatal(err)
	}
	if stats, err := s.Stats(ctx, player.Session); err != nil || *stats.Coins != 1 {
		t.Fatal("zero balance was reset or retry was dropped", stats, err)
	}
}
