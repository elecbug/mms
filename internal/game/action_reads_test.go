package game

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
)

type actionReadDB struct {
	storage.DB
	calls, documents int
}

type actionReadTx struct {
	storage.Tx
	db *actionReadDB
}

func (db *actionReadDB) Run(ctx context.Context, f func(storage.Tx) error) error {
	return db.DB.Run(ctx, func(tx storage.Tx) error {
		return f(actionReadTx{tx, db})
	})
}

func (tx actionReadTx) Get(key string, dst any) (bool, error) {
	tx.db.calls++
	tx.db.documents++
	return tx.Tx.Get(key, dst)
}

func (tx actionReadTx) GetAll(dst map[string]any) error {
	tx.db.calls++
	tx.db.documents += len(dst)
	return tx.Tx.GetAll(dst)
}

func TestActionReads(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			var db actionReadDB
			if backend == "firestore" {
				db.DB, _ = emulatorClients(t)
			} else {
				db.DB = testDB(t)
			}
			s := account.New(&db, identity.Options())
			m := NewManager(&db, DefaultConfig())
			member, err := identity.Signup(ctx, s, "reader", account.Input{Name: "Reader", Password: "long-password"}, "")
			must(t, err)
			guest, err := s.Authenticate(ctx, "guest", account.Input{}, "", "")
			must(t, err)
			a, err := m.Connect(ctx, member.Session, JoinRequest{Mode: "quick"})
			must(t, err)
			b, err := m.Connect(ctx, guest.Session, JoinRequest{Mode: "quick"})
			must(t, err)
			must(t, a.Act(ctx, Action{Type: "ready"}))
			must(t, b.Act(ctx, Action{Type: "ready"}))
			expireCountdown(t, a)
			var room Room
			must(t, db.Run(ctx, func(tx storage.Tx) error {
				if _, err := tx.Get(rooms+a.RoomID, &room); err != nil {
					return err
				}
				// Every opening on the first row has a clue and opens one cell.
				w := room.Config.Width
				knownBoard(&room, w+1, w+4, w+7, w+10)
				return tx.Put(rooms+room.ID, &room, time.Now().Add(retention))
			}))
			db.calls, db.documents = 0, 0
			for i := range 12 {
				must(t, a.Act(ctx, cellAction(&room, "reveal", i)))
			}
			for _, link := range []*Link{a, b} {
				must(t, link.Act(ctx, Action{Type: "chat", RoomID: room.ID, Text: "hello"}))
			}
			t.Logf("12 opens, member chat and guest chat: %d transaction read calls, %d documents", db.calls, db.documents)
			if db.calls != 14 || db.documents != 29 {
				t.Fatal("expected one read batch per action with live access checks")
			}
			var after Room
			if _, err := db.Get(ctx, rooms+room.ID, &after); err != nil || after.RevealedSafe != 12 || len(after.Chat) != 2 {
				t.Fatal("unexpected room", err)
			}
			must(t, s.Logout(ctx, member.Token))
			if err := a.Act(ctx, cellAction(&room, "reveal", 12)); err != account.ErrSession {
				t.Fatal("revoked move", err)
			}
			if err := a.Act(ctx, Action{Type: "chat", RoomID: room.ID, Text: "again"}); err != account.ErrSession {
				t.Fatal("revoked chat", err)
			}
			must(t, a.Disconnect(ctx, false))
		})
	}
}

func TestScheduledRoomTick(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			var db actionReadDB
			if backend == "firestore" {
				db.DB, _ = emulatorClients(t)
			} else {
				db.DB = testDB(t)
			}
			s := account.New(&db, identity.Options())
			m := NewManager(&db, DefaultConfig())
			var links [4]*Link
			var first string
			for i := range links {
				guest, err := s.Authenticate(ctx, "guest", account.Input{}, "", "")
				must(t, err)
				if i == 0 {
					first = guest.Token
				}
				links[i], err = m.Connect(ctx, guest.Session, JoinRequest{Mode: "quick", Capacity: len(links)})
				must(t, err)
				must(t, links[i].Act(ctx, Action{Type: "ready"}))
			}
			key := rooms + links[0].RoomID
			must(t, db.Run(ctx, func(tx storage.Tx) error {
				var r Room
				if _, err := tx.Get(key, &r); err != nil {
					return err
				}
				if r.CountdownUntil.IsZero() {
					return errors.New("missing countdown")
				}
				r.CountdownUntil = time.Now()
				return tx.Put(key, &r, time.Now().Add(retention))
			}))

			var watchers sync.WaitGroup
			defer func() { cancel(); watchers.Wait() }()
			var updates [4]chan RoomUpdate
			next := func(i int) RoomUpdate {
				t.Helper()
				select {
				case u := <-updates[i]:
					return u
				case <-ctx.Done():
					t.Fatal(ctx.Err())
					return RoomUpdate{}
				}
			}
			var ticks [4]func(context.Context) error
			for i, link := range links {
				updates[i] = make(chan RoomUpdate, 1)
				watchers.Go(func() {
					_ = link.Watch(ctx, false, func(u RoomUpdate) error {
						select {
						case updates[i] <- u:
							return nil
						case <-ctx.Done():
							return ctx.Err()
						}
					})
				})
				u := next(i)
				if u.State == nil || u.State.Phase != PhaseWaiting || u.Deadline.After(time.Now()) || u.Tick == nil {
					t.Fatal("no due countdown")
				}
				ticks[i] = u.Tick
			}
			// A revoked first caller cannot advance the match or block a peer.
			must(t, s.Logout(ctx, first))
			if err := ticks[0](ctx); err != account.ErrSession {
				t.Fatal("unexpected first attempt", err)
			}
			db.calls, db.documents = 0, 0
			result := make(chan error, len(ticks)-1)
			for _, tick := range ticks[1:] {
				go func() { result <- tick(ctx) }()
			}
			for range ticks[1:] {
				must(t, <-result)
			}
			if db.calls != 1 || db.documents != 2 {
				t.Fatalf("duplicate deadline reads: %d calls, %d documents", db.calls, db.documents)
			}
			var following RoomUpdate
			for i := range links {
				u := next(i)
				following = u
				if u.State == nil || u.State.Phase != PhasePlaying || u.State.Round != 1 {
					t.Fatal("expected one committed start")
				}
			}
			// This stale timer was queued before the new snapshot arrived.
			must(t, ticks[1](ctx))
			if db.calls != 1 {
				t.Fatal("obsolete timer opened another transaction")
			}
			// The next version has a fresh timer. An early call with no
			// transition must also leave it available for a later attempt.
			must(t, following.Tick(ctx))
			must(t, following.Tick(ctx))
			if db.calls != 3 {
				t.Fatal("a new deadline or an early no-op lost its next attempt")
			}
		})
	}
}
