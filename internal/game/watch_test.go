package game

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
)

type countedWatchDB struct {
	storage.DB
	starts, updates, ends atomic.Int32
}

func (db *countedWatchDB) Watch(ctx context.Context, key string, emit func([]byte) error) error {
	if !strings.HasPrefix(key, rooms) {
		return db.DB.Watch(ctx, key, emit)
	}
	db.starts.Add(1)
	defer db.ends.Add(1)
	return db.DB.Watch(ctx, key, func(data []byte) error {
		db.updates.Add(1)
		return emit(data)
	})
}

type roomObserver struct {
	states chan Snapshot
	stop   context.CancelFunc
	done   chan error
}

func observeRoom(ctx context.Context, link *Link) roomObserver {
	ctx, stop := context.WithCancel(ctx)
	o := roomObserver{make(chan Snapshot, 1), stop, make(chan error, 1)}
	go func() {
		o.done <- link.Watch(ctx, BoardUpdates{}, func(u RoomUpdate) error {
			if u.State == nil {
				return nil
			}
			select {
			case o.states <- *u.State:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	return o
}

func (o roomObserver) next(t *testing.T, ctx context.Context) Snapshot {
	t.Helper()
	select {
	case s := <-o.states:
		return s
	case err := <-o.done:
		t.Fatal("unexpected end of watch", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return Snapshot{}
}

func TestSharedRoomWatch(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var db countedWatchDB
			if backend == "firestore" {
				db.DB, _ = emulatorClients(t)
			} else {
				db.DB = testDB(t)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			service := account.New(&db, identity.Options())
			manager := NewManager(&db, DefaultConfig())
			var links [4]*Link
			var observers [4]roomObserver
			for i := range links {
				g, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
				must(t, err)
				links[i], err = manager.Connect(ctx, g.Session, JoinRequest{Mode: "quick", Capacity: len(links)})
				must(t, err)
				if links[i].RoomID != links[0].RoomID {
					t.Fatal("players split across rooms")
				}
			}
			for i, link := range links {
				observers[i] = observeRoom(ctx, link)
				if len(observers[i].next(t, ctx).Players) != len(links) {
					t.Fatal("incomplete initial state")
				}
			}
			const changes = 12
			for step := range changes {
				ready := step%2 == 0
				must(t, links[0].Act(ctx, Action{Type: "ready", Ready: &ready}))
				for _, o := range observers {
					if got := o.next(t, ctx); got.Players[0].Ready != ready {
						t.Fatalf("wrong readiness at step %d", step)
					}
				}
			}
			for _, o := range observers {
				o.stop()
				if err := <-o.done; !errors.Is(err, context.Canceled) {
					t.Fatalf("stop: %v", err)
				}
			}
			if db.starts.Load() != 1 || db.ends.Load() != 1 || db.updates.Load() != changes+1 {
				t.Errorf("expected one database watch and one delivery per committed value")
			}
			t.Logf("players=%d changes=%d subscriptions=%d deliveries=%d stopped=%d", len(links), changes, db.starts.Load(), db.updates.Load(), db.ends.Load())
		})
	}
}

// Control the point at which the shared listener catches up to a join.
// No database or real clock is needed for these ordering tests.
type delayedWatchDB struct {
	storage.DB
	updates chan []byte
}

func (db delayedWatchDB) Watch(ctx context.Context, _ string, emit func([]byte) error) error {
	for {
		select {
		case data := <-db.updates:
			if err := emit(data); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (db delayedWatchDB) send(t *testing.T, r *Room) {
	t.Helper()
	b, err := json.Marshal(r)
	must(t, err)
	db.updates <- b
	synctest.Wait()
}

func testWatchLink(m *Manager, r *Room, id string) *Link {
	p := r.Players[id]
	return &Link{RoomID: r.ID, PlayerID: id, connection: p.Connection, joinedSeq: r.Seq, manager: m,
		session: account.Session{Identity: account.Identity{ID: p.Owner}}}
}

func TestRoomWatchResumeAndPrivacy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		db := delayedWatchDB{updates: make(chan []byte)}
		m := NewManager(db, DefaultConfig())
		r := table(t, Normal, 2)
		knownBoard(r, 0, 2)
		alice, bob := r.Players["p1"], r.Players["p2"]
		alice.Marks[0], bob.Marks[0] = markHit, MarkQuestion
		alice.StunnedUntil = time.Now().Add(time.Second)
		alice.LastOpen = &SafeOpen{Seq: r.Seq, Index: 1}
		r.Chat = []ChatMessage{{ID: r.Seq, PlayerID: "p1", Text: "hi", SentAt: time.Now().UnixMilli()}}
		bob.Blocked = []string{alice.Owner}
		first := observeRoom(ctx, testWatchLink(m, r, "p1"))
		db.send(t, r)
		a := first.next(t, ctx)
		if len(a.Revealed) != 1 || a.Revealed[0].Value != -1 || a.StunMsLeft == 0 || len(a.Chat) != 1 {
			t.Fatal("mine owner lost private state")
		}
		a.Players[0].LastOpen.Index = 55
		a.Chat[0].Text = "edited"
		second := observeRoom(ctx, testWatchLink(m, r, "p2"))
		b := second.next(t, ctx)
		if len(b.Revealed) != 0 || b.StunMsLeft != 0 || len(b.Chat) != 0 ||
			len(b.Marks) != 1 || b.Marks[0].State != MarkQuestion || b.Players[0].LastOpen.Index != 1 {
			t.Fatal("shared feed leaked a private or mutated field to the other player")
		}

		// Resume has committed but the original socket is still in the feed.
		_, err := r.join(time.Now(), account.Identity{ID: alice.Owner}, "resumed", true)
		must(t, err)
		resumed := observeRoom(ctx, testWatchLink(m, r, "p1"))
		synctest.Wait()
		if len(resumed.states) != 0 || len(resumed.done) != 0 {
			t.Fatal("resume evaluated against the previous connection")
		}
		db.send(t, r)
		if err := <-first.done; !errors.Is(err, ErrReplaced) {
			t.Fatal("replaced socket stayed active", err)
		}
		if got := resumed.next(t, ctx); got.Seq != r.Seq || len(got.Chat) != 1 || got.Chat[0].Text != "hi" {
			t.Fatal("resumed socket received stale data")
		}
		db.updates <- nil
		for _, o := range []roomObserver{second, resumed} {
			if err := <-o.done; !errors.Is(err, ErrMissing) {
				t.Fatal("deletion did not end every watch", err)
			}
		}
		retry := observeRoom(ctx, testWatchLink(m, r, "p1"))
		db.send(t, r)
		retry.next(t, ctx)
		retry.stop()
		if err := <-retry.done; !errors.Is(err, context.Canceled) || len(m.feeds) != 0 {
			t.Fatal("room feed survived its last viewer", err)
		}
	})
}

func TestSlowRoomViewer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		db := delayedWatchDB{updates: make(chan []byte)}
		m := NewManager(db, DefaultConfig())
		r := pair(t)
		slow := observeRoom(ctx, testWatchLink(m, r, "p1"))
		fast := observeRoom(ctx, testWatchLink(m, r, "p2"))
		// Leave the first viewer blocked on its own second snapshot.
		for range 8 {
			r.Seq++
			db.send(t, r)
			if got := fast.next(t, ctx); got.Seq != r.Seq {
				t.Fatal("slow connection delayed its peer")
			}
		}
		slow.next(t, ctx)
		slow.next(t, ctx)
		if got := slow.next(t, ctx); got.Seq != r.Seq {
			t.Fatal("slow connection did not catch up to the latest commit")
		}
		slow.stop()
		<-slow.done
		r.Seq++
		db.send(t, r)
		fast.next(t, ctx)
		fast.stop()
		<-fast.done
	})
}

func TestLeaseUpdatesSkipUnchangedBoard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		db := delayedWatchDB{updates: make(chan []byte)}
		m := NewManager(db, DefaultConfig())
		r := pair(t)
		a, b := r.Players["p1"], r.Players["p2"]
		a.Seen, b.Seen = time.Now(), time.Now()
		changes := make(chan RoomUpdate, 1)
		l := testWatchLink(m, r, "p1")
		go func() {
			_ = l.Watch(ctx, BoardUpdates{}, func(u RoomUpdate) error {
				select {
				case changes <- u:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
		}()
		db.send(t, r)
		first := <-changes
		if first.State == nil || first.Lease != lease || !first.Deadline.Equal(a.Seen.Add(lease)) {
			t.Fatal("missing first board or lease")
		}
		b.Seen = b.Seen.Add(time.Second)
		db.send(t, r)
		peer := <-changes
		if peer.State != nil || peer.Lease != lease || !peer.Seen.Equal(a.Seen) {
			t.Fatal("peer heartbeat renewed our lease or rebuilt the board")
		}
		a.Seen = a.Seen.Add(2 * time.Second)
		db.send(t, r)
		own := <-changes
		if own.State != nil || !own.Seen.Equal(a.Seen) || !own.Deadline.Equal(b.Seen.Add(lease)) {
			t.Fatal("heartbeat must reschedule the next deadline without a board")
		}
		r.Seq++
		db.send(t, r)
		if u := <-changes; u.State == nil || u.State.Seq != r.Seq {
			t.Fatal("subsequent state change was dropped")
		}
	})
}
