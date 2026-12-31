package account

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

type settingsDB struct {
	storage.DB
	written []string
}

type settingsTx struct {
	storage.Tx
	db *settingsDB
}

func (d *settingsDB) Run(ctx context.Context, change func(storage.Tx) error) error {
	return d.DB.Run(ctx, func(tx storage.Tx) error {
		return change(settingsTx{tx, d})
	})
}

func (t settingsTx) Put(key string, value any, expiry time.Time) error {
	t.db.written = append(t.db.written, key)
	return t.Tx.Put(key, value, expiry)
}

func TestSettingsWriteOnlyChanges(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	guest, err := s.Authenticate(ctx, "guest", Input{}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	db := &settingsDB{DB: s.db}
	s.db = db
	check := func(err error, keys ...string) {
		t.Helper()
		if err != nil || !slices.Equal(db.written, keys) {
			t.Fatalf("got %d writes and %v, want %d writes", len(db.written), err, len(keys))
		}
		db.written = nil
	}
	name := nameKey(reader.Session.Name)
	check(s.SetLanguage(ctx, reader.Token, "en"), name)
	check(s.SetLanguage(ctx, reader.Token, "en"))
	look := Avatar{Fur: "tabby"}
	check(s.SetAvatar(ctx, guest.Token, look), guest.Session.key)
	check(s.SetAvatar(ctx, guest.Token, look))
	check(s.SetAvatar(ctx, reader.Token, look), name)
	check(s.SetAvatar(ctx, reader.Token, look))
	check(s.SetOutfit(ctx, reader.Token, look, Wardrobe{nil, &look}), "mms_stats/"+reader.Session.ID)
	stats, err := s.Stats(ctx, reader.Session)
	if err != nil || len(stats.Wardrobe) != 2 || stats.Wardrobe[0] != nil ||
		stats.Wardrobe[1] == nil || *stats.Wardrobe[1] != look {
		t.Fatal("slot-only update was lost", err)
	}
	// Even a no-op must revalidate an item after a role change.
	trophy := Avatar{Head: "trophy"}
	check(s.SetAvatar(ctx, admin.Token, trophy), nameKey(admin.Session.Name))
	s.options.AdminID = ""
	if err := s.SetAvatar(ctx, admin.Token, trophy); err != ErrLocked {
		t.Fatal("reused an old entitlement", err)
	}
}

// Roll back the first successful attempt, change the account through
// another service, then let the transaction retry with the same input.
type interruptedUpdate struct {
	storage.DB
	between func() error
}

func (db interruptedUpdate) Run(ctx context.Context, change func(storage.Tx) error) error {
	retry := errors.New("retry")
	if err := db.DB.Run(ctx, func(tx storage.Tx) error {
		if err := change(tx); err != nil {
			return err
		}
		return retry
	}); err != retry {
		return err
	}
	if err := db.between(); err != nil {
		return err
	}
	return db.DB.Run(ctx, change)
}

func TestSessionUpdateRechecksOwner(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	s.hints.remember(reader.Session.key, admin.Session.sessionPaths())
	if err := s.CheckRecipient(ctx, reader.Token, admin.Session.Name); err != ErrAdmin {
		t.Fatal("a path hint conferred privileges", err)
	}
	s.hints.remember(admin.Session.key, reader.Session.sessionPaths())
	if err := s.CheckRecipient(ctx, admin.Token, reader.Session.Name); err != nil {
		t.Fatal("stale hint prevented a valid lookup", err)
	}
	other := googleService(s.db)
	other.options.AdminID = admin.Session.ID
	// Leave the device document intact. Losing the owner's index entry
	// alone must prevent the retried transaction from delivering mail.
	s.db = interruptedUpdate{s.db, func() error {
		return other.db.Run(ctx, func(tx storage.Tx) error {
			owner, err := admin.Session.account(tx)
			if err != nil {
				return err
			}
			owner.SessionKeys = nil
			return tx.Put(nameKey(owner.Name), owner, time.Time{})
		})
	}}
	if err := s.SendMessage(ctx, admin.Token, reader.Session.Name, "test"); err != ErrSession {
		t.Fatal("revoked administrator completed an update", err)
	}
	if box, err := other.Inbox(ctx, reader.Session); err != nil || len(box.Entries) != 0 {
		t.Fatal("rolled-back mail was delivered", err)
	}
	if err := other.db.Run(ctx, func(tx storage.Tx) error {
		_, err := admin.Session.account(tx)
		return err
	}); err != ErrSession {
		t.Fatal("revoked membership accepted during a write", err)
	}
	s.db = interruptedUpdate{other.db, func() error { return other.Logout(ctx, reader.Token) }}
	if err := s.SetLanguage(ctx, reader.Token, "ko"); err != ErrSession {
		t.Fatal("signed-out device saved settings", err)
	}
}
