package game

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
)

func testDB(t *testing.T) storage.DB {
	t.Helper()
	db, err := storage.OpenFile(filepath.Join(t.TempDir(), "test.db"))
	must(t, err)
	t.Cleanup(func() { must(t, db.Close()) })
	return db
}

func TestPersistentGame(t *testing.T) {
	db := testDB(t)
	testSharedGame(t, db, db)
}

func emulatorClients(t *testing.T) (storage.DB, storage.DB) {
	t.Helper()
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires a Firestore emulator")
	}
	project := "demo-mms-" + strings.ToLower(rand.Text()[:10])
	a, err := storage.OpenFirestore(t.Context(), project, "mms-game")
	must(t, err)
	t.Cleanup(func() { must(t, a.Close()) })
	b, err := storage.OpenFirestore(t.Context(), project, "mms-game")
	must(t, err)
	t.Cleanup(func() { must(t, b.Close()) })
	return a, b
}

func TestFirestoreSharedGame(t *testing.T) {
	a, b := emulatorClients(t)
	testSharedGame(t, a, b)
}

func TestConcurrentMatchmaking(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var a, b storage.DB
			if backend == "firestore" {
				a, b = emulatorClients(t)
			} else {
				a = testDB(t)
				b = a
			}
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			service := account.New(a, account.Options{SignupMode: "open"})
			servers := []*Manager{NewManager(a, DefaultConfig()), NewManager(b, DefaultConfig())}
			type joined struct {
				link *Link
				err  error
			}
			const count = 4
			ready := make(chan struct{})
			done := make(chan joined, count)
			for i := range count {
				user, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
				must(t, err)
				go func() {
					<-ready
					l, err := servers[i%2].Connect(ctx, user.Session, JoinRequest{Mode: "quick"})
					done <- joined{l, err}
				}()
			}
			close(ready)
			roomsByID := make(map[string][]*Link)
			for range count {
				j := <-done
				must(t, j.err)
				roomsByID[j.link.RoomID] = append(roomsByID[j.link.RoomID], j.link)
			}
			if len(roomsByID) != count/2 {
				t.Fatalf("got %d rooms", len(roomsByID))
			}
			for id, pair := range roomsByID {
				if len(pair) != 2 || pair[0].PlayerID == pair[1].PlayerID {
					t.Fatal("players were not paired correctly")
				}
				// A player who stays in the waiting room must be matched again.
				must(t, pair[0].Disconnect(ctx, true))
				next, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
				must(t, err)
				replacement, err := servers[1].Connect(ctx, next.Session, JoinRequest{Mode: "quick"})
				must(t, err)
				if replacement.RoomID != id || replacement.PlayerID != pair[0].PlayerID {
					t.Fatal("vacated slot was not returned to the queue")
				}
			}
		})
	}
}

func TestIndependentQueues(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var a, b storage.DB
			if backend == "firestore" {
				a, b = emulatorClients(t)
			} else {
				a = testDB(t)
				b = a
			}
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			accounts := account.New(a, account.Options{SignupMode: "open"})
			serverA, serverB := NewManager(a, DefaultConfig()), NewManager(b, DefaultConfig())
			join := func(m *Manager, s Settings) *Link {
				t.Helper()
				user, err := accounts.Authenticate(ctx, "guest", account.Input{}, "", "")
				must(t, err)
				link, err := m.Connect(ctx, user.Session, JoinRequest{Mode: "quick", GameMode: s.GameMode, Capacity: s.Capacity, Level: s.Level})
				must(t, err)
				return link
			}
			queues := []Settings{
				{Normal, 2, "normal"}, {Hardcore, 2, "normal"},
				{Normal, 3, "normal"}, {Hardcore, 3, "normal"},
				{Normal, 4, "normal"}, {Hardcore, 4, "normal"},
				{Normal, 4, "mega"},
			}
			hosts := make(map[Settings]*Link)
			codes := make(map[string]bool)
			for _, settings := range queues {
				host := join(serverA, settings)
				if codes[host.RoomID] {
					t.Fatalf("mixed queue %+v", settings)
				}
				hosts[settings] = host
				codes[host.RoomID] = true
				must(t, host.Act(ctx, Action{Type: "ready"}))
			}
			for _, settings := range queues {
				host := hosts[settings]
				for i := 1; i < settings.Capacity; i++ {
					l := join(serverB, settings)
					if l.RoomID != host.RoomID || l.PlayerID != seatIDs[i] {
						t.Fatalf("wrong pairing for %+v", settings)
					}
					if i == 2 && settings.Capacity == 4 {
						// Free a seat in a partially populated queue and replace
						// it on the other instance without dropping earlier seats.
						must(t, l.Disconnect(ctx, true))
						l = join(serverA, settings)
						if l.RoomID != host.RoomID || l.PlayerID != seatIDs[i] {
							t.Fatalf("lost partial room for %+v", settings)
						}
					}
					must(t, l.Act(ctx, Action{Type: "ready"}))
				}
				var room Room
				ok, err := a.Get(ctx, rooms+host.RoomID, &room)
				must(t, err)
				if !ok || room.Phase != PhasePlaying || room.Settings != settings || len(room.Players) != settings.Capacity {
					t.Fatalf("incorrect game for %+v", settings)
				}
				if settings.Level == "mega" && len(room.Board) != 10000 {
					t.Fatal("quick game ignored board choice")
				}
				var q queue
				ok, err = b.Get(ctx, settings.queueKey(), &q)
				must(t, err)
				if ok {
					t.Fatal("full table stayed in queue")
				}
				if settings.Level == "mega" {
					for i, c := range room.Board {
						if c.Mine {
							must(t, host.Act(ctx, cellAction(&room, "reveal", i)))
							break
						}
					}
				}
				resumed, err := serverB.Connect(ctx, host.session, JoinRequest{Mode: "resume", Room: host.RoomID})
				must(t, err)
				if resumed.PlayerID != host.PlayerID {
					t.Fatal("resume lost seat")
				}
				ok, err = b.Get(ctx, rooms+host.RoomID, &room)
				must(t, err)
				if !ok || room.Settings != settings {
					t.Fatal("resume changed the rules")
				}
				if settings.Level == "mega" {
					for _, id := range room.ids() {
						view := room.snapshot(time.Now(), id)
						private := len(view.Revealed) - view.RevealedSafe
						if (id == resumed.PlayerID && private != 1) || (id != resumed.PlayerID && private != 0) ||
							view.Players[0].Score != -MinePenalty || view.Phase != PhasePlaying {
							t.Fatalf("wrong mine view after resume for %s", id)
						}
					}
				}
			}
		})
	}
}

func testSharedGame(t *testing.T, a, b storage.DB) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	service := account.New(a, identity.Options())
	alice, err := identity.Signup(ctx, service, "alice", account.Input{Name: "Alice", Password: "a-long-password"}, "")
	must(t, err)
	bob, err := identity.Signup(ctx, service, "bob", account.Input{Name: "Bob", Password: "another-password"}, "")
	must(t, err)
	m1, m2 := NewManager(a, DefaultConfig()), NewManager(b, DefaultConfig())
	l1, err := m1.Connect(ctx, alice.Session, JoinRequest{Mode: "quick"})
	must(t, err)
	states := make(chan Snapshot, 8)
	stop := make(chan error, 1)
	go func() {
		stop <- l1.Watch(ctx, func(s Snapshot, _ time.Time) error {
			select {
			case states <- s:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	next := func() Snapshot {
		t.Helper()
		select {
		case s := <-states:
			return s
		case err := <-stop:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return Snapshot{}
	}
	if len(next().Players) != 1 {
		t.Fatal("missing initial state")
	}
	if _, err := m2.Connect(ctx, bob.Session, JoinRequest{Mode: "resume", Room: l1.RoomID}); !errors.Is(err, ErrMissing) {
		t.Fatal("another account reclaimed the slot", err)
	}
	l2, err := m2.Connect(ctx, bob.Session, JoinRequest{Mode: "quick"})
	must(t, err)
	if l1.RoomID != l2.RoomID || len(next().Players) != 2 {
		t.Fatal("matchmaking across instances failed")
	}
	must(t, l1.Act(ctx, Action{Type: "ready"}))
	must(t, l2.Act(ctx, Action{Type: "ready"}))
	for s := next(); s.Phase != PhasePlaying; s = next() {
	}
	reconnected, err := m2.Connect(ctx, alice.Session, JoinRequest{Mode: "resume", Room: l1.RoomID})
	must(t, err)
	select {
	case err := <-stop:
		if !errors.Is(err, ErrReplaced) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := l1.Disconnect(ctx, true); err != ErrReplaced {
		t.Fatal("old socket evicted new socket", err)
	}
	if err := l1.Act(ctx, Action{Type: "resign", Round: 1}); err != ErrReplaced {
		t.Fatal("old socket could play", err)
	}
	// Racing resignations must produce exactly one win, one loss and one
	// entry in each history, even if a database transaction gets retried.
	done := make(chan error, 2)
	for _, l := range []*Link{reconnected, l2} {
		go func() { done <- l.Act(ctx, Action{Type: "resign", Round: 1}) }()
	}
	first, second := <-done, <-done
	if (first == nil) == (second == nil) {
		t.Fatalf("resignations: %v, %v", first, second)
	}
	stats1, err := service.Stats(ctx, alice.Session)
	must(t, err)
	stats2, err := service.Stats(ctx, bob.Session)
	must(t, err)
	if stats1.Wins+stats2.Wins != 1 || stats1.Losses+stats2.Losses != 1 || len(stats1.Recent) != 1 || len(stats2.Recent) != 1 {
		t.Fatalf("inconsistent stats: %+v %+v", stats1, stats2)
	}
	must(t, service.Logout(ctx, alice.Token))
	if err := reconnected.Heartbeat(ctx); err != account.ErrSession {
		t.Fatalf("logout ignored: %v", err)
	}
}
