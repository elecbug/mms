package game

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	queueWrites      int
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

func (tx actionReadTx) Put(key string, value any, expiresAt time.Time) error {
	if strings.HasPrefix(key, "mms_queue/") {
		tx.db.queueWrites++
	}
	return tx.Tx.Put(key, value, expiresAt)
}

func (tx actionReadTx) Delete(key string) error {
	if strings.HasPrefix(key, "mms_queue/") {
		tx.db.queueWrites++
	}
	return tx.Tx.Delete(key)
}

func TestPublicQueueWrites(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var db actionReadDB
			if backend == "firestore" {
				db.DB, _ = emulatorClients(t)
			} else {
				db.DB = testDB(t)
			}
			ctx := t.Context()
			service := account.New(&db, identity.Options())
			m := NewManager(&db, DefaultConfig())
			req := JoinRequest{Mode: "quick", Capacity: 4}
			links := make([]*Link, req.Capacity)
			for i := range links {
				g, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
				must(t, err)
				links[i], err = m.Connect(ctx, g.Session, req)
				must(t, err)
				if links[i].RoomID != links[0].RoomID {
					t.Fatal("lost a room with free seats")
				}
			}
			// A full room has no listing. Reconnecting must not issue a
			// redundant delete or let the old socket remove the new seat.
			first := links[0]
			var err error
			links[0], err = m.Connect(ctx, first.session, JoinRequest{Mode: "resume", Room: first.RoomID})
			must(t, err)
			if err := first.Disconnect(ctx, true); err != ErrReplaced {
				t.Fatal("old connection took the new seat", err)
			}
			db.documents = 0
			for i, link := range links {
				must(t, link.Disconnect(ctx, true))
				var q queue
				found, err := db.Get(ctx, req.settings().queueKey(), &q)
				must(t, err)
				if found != (i < len(links)-1) || found && (len(q.Codes) != 1 || q.Codes[0] != first.RoomID) {
					t.Fatalf("wrong queue after departure %d", i+1)
				}
			}
			t.Logf("four joins, one resume and four exits: %d queue writes, %d exit reads", db.queueWrites, db.documents)
			if db.queueWrites != 4 || db.documents != 6 {
				t.Error("only listing changes should write the queue or read it on exit")
			}
		})
	}
}

func TestPublicQueueRenewal(t *testing.T) {
	ctx := t.Context()
	db := &actionReadDB{DB: testDB(t)}
	service := account.New(db, identity.Options())
	manager := NewManager(db, DefaultConfig())
	guest, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
	must(t, err)
	req := JoinRequest{Mode: "quick", Capacity: 3}
	link, err := manager.Connect(ctx, guest.Session, req)
	must(t, err)
	key := req.settings().queueKey()
	now := time.Now()
	for _, deadline := range []time.Time{{}, now.Add(-time.Minute)} {
		// First an older room without a renewal date, then a room whose
		// listing disappeared before the next regular heartbeat.
		must(t, db.Run(ctx, func(tx storage.Tx) error {
			var r Room
			if _, err := tx.Get(rooms+link.RoomID, &r); err != nil {
				return err
			}
			r.QueueRenewAt = deadline
			if err := tx.Put(rooms+r.ID, &r, now.Add(retention)); err != nil {
				return err
			}
			if deadline.IsZero() {
				return tx.Put(key, queue{Codes: []string{r.ID}}, now.Add(time.Minute))
			}
			return tx.Delete(key)
		}))
		db.queueWrites = 0
		must(t, link.Heartbeat(ctx))
		must(t, link.Heartbeat(ctx))
		if db.queueWrites != 1 {
			t.Fatalf("expected one renewal across two heartbeats, got %d", db.queueWrites)
		}
		must(t, db.Run(ctx, func(tx storage.Tx) error {
			var q queue
			_, expiry, err := tx.GetWithExpiry(key, &q)
			if err != nil {
				return err
			}
			if len(q.Codes) != 1 || q.Codes[0] != link.RoomID || expiry.Before(now.Add(retention)) {
				return errors.New("heartbeat did not renew the listing")
			}
			return nil
		}))
	}
	// A second player still leaves a vacancy. Removing invalid entries
	// in front of this room is the only reason to rewrite the list.
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(key, queue{Codes: []string{"bad", "000000", link.RoomID}}, now.Add(retention))
	}))
	next, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
	must(t, err)
	_, err = manager.Connect(ctx, next.Session, req)
	must(t, err)
	var q queue
	if _, err := db.Get(ctx, key, &q); err != nil || len(q.Codes) != 1 || q.Codes[0] != link.RoomID {
		t.Fatal("normal search kept obsolete entries", err)
	}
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
				// All fallback timers should already be due in this test.
				r.CountdownUntil = time.Now().Add(-time.Second)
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
					_ = link.Watch(ctx, BoardUpdates{}, func(u RoomUpdate) error {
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

func TestMatchSearchReads(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var db actionReadDB
			if backend == "firestore" {
				db.DB, _ = emulatorClients(t)
			} else {
				db.DB = testDB(t)
			}
			ctx := t.Context()
			accounts := account.New(&db, identity.Options())
			manager := NewManager(&db, DefaultConfig())
			guest := func() account.Session {
				g, err := accounts.Authenticate(ctx, "guest", account.Input{}, "", "")
				must(t, err)
				return g.Session
			}
			readCount := func(label string, calls, documents int) {
				t.Helper()
				t.Logf("%s: %d Get/GetAll calls covering %d documents", label, db.calls, db.documents)
				if db.calls != calls || db.documents != documents {
					t.Errorf("want %d Get/GetAll calls covering %d documents", calls, documents)
				}
			}
			// Different settings create twelve public rooms with a single seat taken.
			var links []*Link
			for _, mode := range []string{Normal, Hardcore} {
				for _, level := range Levels {
					session := guest()
					db.calls, db.documents = 0, 0
					link, err := manager.Connect(ctx, session, JoinRequest{Mode: "quick", GameMode: mode, Level: level})
					must(t, err)
					links = append(links, link)
				}
			}
			readCount("new public room", 3, 4)
			origin := links[0]
			db.calls, db.documents = 0, 0
			restored, err := manager.Connect(ctx, origin.session, JoinRequest{Mode: "resume", Room: origin.RoomID})
			must(t, err)
			readCount("resume", 3, 4)
			user := guest()
			db.calls, db.documents = 0, 0
			chosen, err := manager.Connect(ctx, user, JoinRequest{Mode: "any"})
			must(t, err)
			readCount("search twelve rooms", 3, 14)
			if chosen.RoomID != origin.RoomID {
				t.Fatal("did not fill oldest room")
			}
			must(t, chosen.Disconnect(ctx, true))
			db.calls, db.documents = 0, 0
			switched, err := manager.SwitchOpen(ctx, restored)
			must(t, err)
			readCount("switch among eleven candidates", 3, 14)
			if switched.RoomID != links[1].RoomID {
				t.Fatal("did not select oldest other room")
			}
			// One real room after more than one batch of missing or invalid
			// references. Its duplicate must neither cost a read nor win twice.
			available := links[2]
			var candidate Room
			_, err = db.Get(ctx, rooms+available.RoomID, &candidate)
			must(t, err)
			must(t, db.Run(ctx, func(tx storage.Tx) error {
				for _, mode := range []string{Normal, Hardcore} {
					for _, level := range Levels {
						settings := JoinRequest{Mode: "quick", GameMode: mode, Level: level}.settings()
						if settings != candidate.Settings {
							if err := tx.Delete(settings.queueKey()); err != nil {
								return err
							}
						}
					}
				}
				q := queue{Codes: []string{"", "invalid", "X/Y"}}
				for i := range 33 {
					q.Codes = append(q.Codes, fmt.Sprintf("0%05d", i))
				}
				q.Codes = append(q.Codes, available.RoomID, available.RoomID)
				return tx.Put(candidate.queueKey(), q, time.Now().Add(retention))
			}))
			user = guest()
			db.calls, db.documents = 0, 0
			chosen, err = manager.Connect(ctx, user, JoinRequest{Mode: "any"})
			must(t, err)
			readCount("two batches with stale references", 4, 36)
			if chosen.RoomID != available.RoomID {
				t.Fatal("lost room at the end of the second batch")
			}
			empty := func(label string, reads int) {
				t.Helper()
				db.calls, db.documents = 0, 0
				if _, err := manager.Connect(ctx, user, JoinRequest{Mode: "any"}); err != ErrNoOpenRoom {
					t.Fatalf("%s: %v", label, err)
				}
				readCount(label, reads, reads)
			}
			empty("after filling the last vacancy", 1)

			// Closing the last tab preserves a seat during the grace period.
			// No connected client will advance this room once grace ends.
			must(t, chosen.Disconnect(ctx, true))
			must(t, available.Disconnect(ctx, false))
			empty("last seat in grace", 2)
			empty("still in grace", 2)
			must(t, db.Run(ctx, func(tx storage.Tx) error {
				key := rooms + available.RoomID
				var room Room
				if _, err := tx.Get(key, &room); err != nil {
					return err
				}
				room.Players[available.PlayerID].DisconnectedAt = time.Now().Add(-room.Config.DisconnectGrace - time.Second)
				return tx.Put(key, &room, time.Now().Add(retention))
			}))
			empty("first search after grace", 2)
			empty("repeat after grace", 1)
		})
	}
}
