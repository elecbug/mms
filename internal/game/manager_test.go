package game

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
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

// Expire the persisted deadline without sleeping, then let the regular
// transaction handle it. Socket tests cover the wall clock timer.
func expireCountdown(t *testing.T, l *Link) {
	t.Helper()
	ctx := t.Context()
	must(t, l.manager.db.Run(ctx, func(tx storage.Tx) error {
		var r Room
		if _, err := tx.Get(rooms+l.RoomID, &r); err != nil {
			return err
		}
		if r.Phase != PhaseWaiting || r.CountdownUntil.IsZero() || len(r.Board) != 0 {
			return errors.New("expected countdown before play")
		}
		now := time.Now().UTC()
		r.CountdownUntil = now
		return tx.Put(rooms+r.ID, &r, now.Add(retention))
	}))
	must(t, l.Tick(ctx))
}

func TestPersistentGame(t *testing.T) {
	db := testDB(t)
	testSharedGame(t, db, db)
}

func TestGuestCannotResumeLegacyPrivateSeat(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	accounts := account.New(db, identity.Options())
	guest, err := accounts.Authenticate(ctx, "guest", account.Input{}, "", "")
	must(t, err)
	// A guest in a private room persisted by a previous server version.
	now := time.Now()
	r := newRoom("OLD123", "create", Settings{Normal, 2, "normal"}, DefaultConfig())
	_, err = r.join(now, guest.Session.Identity, "old", false)
	must(t, err)
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(rooms+r.ID, r, now.Add(retention))
	}))
	server := NewManager(db, DefaultConfig())
	if _, err := server.Connect(ctx, guest.Session, JoinRequest{Mode: "resume", Room: r.ID}); err != ErrMissing {
		t.Fatalf("private guest resume: %v", err)
	}
}

func TestSoloResultEligibility(t *testing.T) {
	r := table(t, Normal, 2)
	peer := r.Players["p2"]
	peer.Bot = true
	r.Mode = "quick"
	if r.soloResult() {
		t.Fatal("active game can sleep")
	}
	must(t, r.act(start, r.Players["p1"], Action{Type: "resign", Round: r.Round}))
	if !r.snapshot(start, "p1").SoloResult {
		t.Fatal("finished public match against a bot kept its socket")
	}
	me := r.Players["p1"]
	expires := me.Seen.Add(SoloLease)
	if !r.deadlineFor("p1").Equal(expires) {
		t.Fatal("solo result scheduled an ordinary lease timer")
	}
	r.advance(expires.Add(-time.Millisecond))
	if !me.Connected {
		t.Fatal("solo result expired early")
	}
	r.Mode = "create"
	if r.snapshot(start, "p1").SoloResult || !r.deadlineFor("p1").Equal(me.Seen.Add(lease)) {
		t.Fatal("an invitation code can admit another player")
	}
	r.Mode = "quick"
	peer.Bot = false
	for _, status := range []struct{ connected, left bool }{{true, false}, {false, false}, {false, true}} {
		peer.Connected, peer.Left = status.connected, status.left
		if r.snapshot(start, "p1").SoloResult {
			t.Fatal("a second human seat must keep the result live")
		}
	}
	peer.Bot = true
	r.advance(expires)
	if me.Connected || !me.DisconnectedAt.Equal(expires) {
		t.Fatal("a crashed result connection did not expire")
	}
}

func TestPracticeDisconnectPolicy(t *testing.T) {
	for _, optIn := range []bool{false, true} {
		r := newRoom("ABCD12", "practice", Settings{Hardcore, 1, "normal"}, DefaultConfig())
		id, err := r.join(start, account.Identity{ID: "owner"}, "socket", false)
		must(t, err)
		duration := lease
		if optIn {
			r.PracticeVersion = r.Seq
			duration = SoloLease
		}
		if !r.deadlineFor(id).Equal(start.Add(duration)) {
			t.Fatal("wrong practice renewal deadline")
		}
		r.advance(start.Add(duration))
		if r.Players[id].Connected || r.deadlineFor(id).IsZero() != optIn {
			t.Fatal("wrong practice disconnection deadline")
		}
		r.advance(start.Add(time.Hour))
		if (r.Phase == PhasePlaying) != optIn {
			t.Fatal("practice disconnection changed the wrong game")
		}
	}
	for _, mode := range []string{"create", "quick"} {
		r := table(t, Normal, 2)
		r.Mode, r.PracticeVersion = mode, r.Seq
		if r.snapshot(start, "p1").PracticeVersion != 0 || r.canPause() || r.seatLease() != lease {
			t.Fatal("practice option leaked into multiplayer")
		}
	}
}

func TestPracticeResume(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			var a, b storage.DB
			if backend == "firestore" {
				a, b = emulatorClients(t)
			} else {
				a = testDB(t)
				b = a
			}
			service := account.New(a, identity.Options())
			owner, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
			must(t, err)
			other, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
			must(t, err)
			first, second := NewManager(a, DefaultConfig()), NewManager(b, DefaultConfig())
			for _, invalid := range []JoinRequest{
				{Mode: "quick", KeepPractice: true},
				{Mode: "practice", KeepPractice: true, PracticeVersion: 1},
				{Mode: "resume", Room: "ABCD12", PracticeVersion: 1},
				{Mode: "resume", Room: "ABCD12", KeepPractice: true, PracticeVersion: 1, ResultSeq: 1},
			} {
				if _, err := first.Connect(ctx, owner.Session, invalid); err != ErrRequest {
					t.Fatalf("accepted incompatible practice options: %v", err)
				}
			}
			for _, closed := range []bool{false, true} {
				link, err := first.Connect(ctx, owner.Session, JoinRequest{Mode: "practice", KeepPractice: true})
				must(t, err)
				key := rooms + link.RoomID
				load := func() *Room {
					t.Helper()
					var r Room
					ok, err := a.Get(ctx, key, &r)
					must(t, err)
					if !ok {
						t.Fatal("practice room missing")
					}
					return &r
				}
				before := load()
				version := before.snapshot(time.Now(), link.PlayerID).PracticeVersion
				if version == 0 {
					t.Fatal("missing practice version")
				}
				mark := cellAction(before, "mark", slices.IndexFunc(before.Board, func(c Cell) bool { return c.Mine }))
				mark.State = MarkQuestion
				must(t, link.Act(ctx, mark))
				if closed {
					must(t, link.Disconnect(ctx, false))
				}
				// Simulate both a clean close and a worker that disappeared
				// without writing a disconnect. Keep the original room expiry.
				must(t, a.Run(ctx, func(tx storage.Tx) error {
					var r Room
					if _, err := tx.Get(key, &r); err != nil {
						return err
					}
					p := r.Players[link.PlayerID]
					p.Seen = p.Seen.Add(-time.Hour)
					if closed {
						p.DisconnectedAt = p.DisconnectedAt.Add(-time.Hour)
					}
					r.Started = r.Started.Add(-time.Hour)
					return tx.Put(key, &r, time.Now().Add(retention))
				}))
				req := JoinRequest{Mode: "resume", Room: link.RoomID, KeepPractice: true, PracticeVersion: version}
				if _, err := second.Connect(ctx, other.Session, req); err != ErrMissing {
					t.Fatalf("another player used the version: %v", err)
				}
				resumed, err := second.Connect(ctx, owner.Session, req)
				must(t, err)
				s := load().snapshot(time.Now(), link.PlayerID)
				if s.PracticeVersion <= version || s.Phase != PhasePlaying || s.Round != before.Round ||
					s.ElapsedMs < time.Hour.Milliseconds() || !slices.Equal(s.Events, before.Events) ||
					len(s.Marks) != 1 || s.Marks[0].State != MarkQuestion ||
					!slices.Equal(s.Revealed, before.snapshot(time.Now(), link.PlayerID).Revealed) {
					t.Fatal("resuming changed the practice board, time, marks or events")
				}
				if _, err := first.Connect(ctx, owner.Session, req); err != ErrReplaced {
					t.Fatalf("old tab reclaimed a newer practice session: %v", err)
				}
				must(t, resumed.Disconnect(ctx, true))
				if ok, err := a.Get(ctx, key, &Room{}); ok || err != nil {
					t.Fatal("explicit practice exit did not delete the room")
				}
			}
		})
	}
}

func TestSoloResultResume(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	service := account.New(db, identity.Options())
	player, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
	must(t, err)
	other, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
	must(t, err)
	first, second := NewManager(db, DefaultConfig()), NewManager(db, DefaultConfig())
	if _, err := first.Connect(ctx, player.Session, JoinRequest{Mode: "quick", ResultSeq: 2}); err != ErrRequest {
		t.Fatalf("result guard accepted when matchmaking: %v", err)
	}
	for _, closed := range []bool{true, false} {
		link, err := first.Connect(ctx, player.Session, JoinRequest{Mode: "practice"})
		must(t, err)
		load := func() Snapshot {
			t.Helper()
			var r Room
			found, err := db.Get(ctx, rooms+link.RoomID, &r)
			must(t, err)
			if !found {
				t.Fatal("missing game")
			}
			return r.snapshot(time.Now(), link.PlayerID)
		}
		must(t, link.Act(ctx, Action{Type: "resign", Round: load().Round}))
		final := load()
		if !final.SoloResult || final.Seq == 0 {
			t.Fatal("practice result cannot sleep")
		}
		req := JoinRequest{Mode: "resume", Room: link.RoomID, ResultSeq: final.Seq}
		if closed {
			must(t, link.Disconnect(ctx, false))
		}
		if _, err := second.Connect(ctx, other.Session, req); err != ErrMissing {
			t.Fatalf("resume disclosed a different owner's room: %v", err)
		}
		resumed, err := second.Connect(ctx, player.Session, req)
		must(t, err)
		if !closed && link.Disconnect(ctx, false) != ErrReplaced {
			t.Fatal("late disconnect took the new seat")
		}
		got := load()
		if !got.SoloResult || !slices.Equal(got.Events, final.Events) || !slices.Equal(got.Revealed, final.Revealed) ||
			got.ElapsedMs != final.ElapsedMs || got.Players[0].Outcome != final.Players[0].Outcome {
			t.Fatal("resuming changed the result")
		}
		if _, err := first.Connect(ctx, player.Session, req); err != ErrReplaced {
			t.Fatalf("stale result took the new connection: %v", err)
		}
		must(t, resumed.Act(ctx, Action{Type: "ready", Round: got.Round}))
		if _, err := first.Connect(ctx, player.Session, req); err != ErrReplaced {
			t.Fatalf("stale result interrupted a rematch: %v", err)
		}
		if next := load(); next.Round != got.Round+1 || next.Phase != PhasePlaying || next.SoloResult {
			t.Fatal("rematch did not start")
		}
		must(t, resumed.Disconnect(ctx, true))
	}
}

func TestSoloResultActions(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var a, b storage.DB
			if backend == "firestore" {
				a, b = emulatorClients(t)
			} else {
				a = testDB(t)
				b = a
			}
			ctx := t.Context()
			first, second := NewManager(a, DefaultConfig()), NewManager(b, DefaultConfig())
			service := account.New(a, identity.Options())
			owner, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
			must(t, err)
			other, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
			must(t, err)
			for _, tc := range []struct{ mode, action string }{
				{"practice", "ready"}, {"quick", "returnWaiting"}, {"practice", "leave"}, {"quick", "leave"},
			} {
				link, err := first.Connect(ctx, owner.Session, JoinRequest{Mode: tc.mode})
				must(t, err)
				load := func() *Room {
					t.Helper()
					var r Room
					found, err := a.Get(ctx, rooms+link.RoomID, &r)
					must(t, err)
					if !found {
						t.Fatal("room disappeared")
					}
					return &r
				}
				if tc.mode == "quick" {
					must(t, link.Act(ctx, botRequest(load())))
					expireCountdown(t, link)
				}
				must(t, link.Act(ctx, Action{Type: "resign", Round: load().Round}))
				final := load()
				must(t, link.Disconnect(ctx, false))
				req := JoinRequest{Mode: "resume", Room: link.RoomID, ResultSeq: final.Seq, ResultAction: tc.action}
				if _, err := second.Connect(ctx, other.Session, req); err != ErrMissing {
					t.Fatalf("another guest could act on %s: %v", tc.mode, err)
				}
				bad := req
				bad.ResultSeq = 0
				if _, err := second.Connect(ctx, owner.Session, bad); err != ErrRequest {
					t.Fatal("accepted unguarded result action", err)
				}
				bad = req
				bad.ResultAction = "resign"
				if _, err := second.Connect(ctx, owner.Session, bad); err != ErrRequest {
					t.Fatal("accepted unexpected result action", err)
				}
				resumed, err := second.Connect(ctx, owner.Session, req)
				must(t, err)
				if tc.action == "leave" {
					var room Room
					found, err := a.Get(ctx, rooms+link.RoomID, &room)
					must(t, err)
					if found || resumed != nil {
						t.Fatal("left result still has a room or link")
					}
					continue
				}
				req.ResultAction = "leave"
				if _, err := first.Connect(ctx, owner.Session, req); err != ErrReplaced {
					t.Fatal("an older tab removed the new game", err)
				}
				next := load()
				if tc.mode == "practice" {
					if next.Phase != PhasePlaying || next.Round != final.Round+1 {
						t.Fatal("practice failed to restart")
					}
				} else {
					if next.Phase != PhaseWaiting || len(next.Players) != 1 || next.Round != final.Round {
						t.Fatal("AI room failed to reopen")
					}
					peer, err := first.Connect(ctx, other.Session, JoinRequest{Mode: "quick"})
					must(t, err)
					if peer.RoomID != link.RoomID {
						t.Fatal("the resumed room was missing from matchmaking")
					}
					must(t, peer.Disconnect(ctx, true))
				}
				must(t, resumed.Disconnect(ctx, true))
			}
		})
	}
}

func TestReconnectAwardsSurvivorOnce(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	service := account.New(db, identity.Options())
	alice, err := identity.Signup(ctx, service, "alice", account.Input{Name: "Alice", Password: "a-long-password"}, "")
	must(t, err)
	bob, err := identity.Signup(ctx, service, "bob", account.Input{Name: "Bob", Password: "another-password"}, "")
	must(t, err)
	server := NewManager(db, DefaultConfig())
	a, err := server.Connect(ctx, alice.Session, JoinRequest{Mode: "quick"})
	must(t, err)
	b, err := server.Connect(ctx, bob.Session, JoinRequest{Mode: "quick"})
	must(t, err)
	must(t, a.Act(ctx, Action{Type: "ready"}))
	must(t, b.Act(ctx, Action{Type: "ready"}))
	expireCountdown(t, a)

	// Both sockets disappeared. Alice's grace has expired while Bob's
	// remains valid. Another process may be the first to notice either.
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		var r Room
		if _, err := tx.Get(rooms+a.RoomID, &r); err != nil {
			return err
		}
		now := time.Now()
		r.Started, r.LastAction = now.Add(-time.Minute), now.Add(-time.Minute)
		r.disconnect(now.Add(-r.Config.DisconnectGrace-time.Second), r.Players[a.PlayerID], false)
		r.disconnect(now, r.Players[b.PlayerID], false)
		r.advance(now)
		return tx.Put(rooms+r.ID, &r, now.Add(retention))
	}))
	for range 2 {
		_, err = server.Connect(ctx, bob.Session, JoinRequest{Mode: "resume", Room: a.RoomID})
		must(t, err)
	}
	lost, err := service.Stats(ctx, alice.Session)
	must(t, err)
	won, err := service.Stats(ctx, bob.Session)
	must(t, err)
	if won.Wins != 1 || won.QuickStreak != 1 || lost.Losses != 1 || len(won.Recent) != 1 || len(lost.Recent) != 1 {
		t.Fatal("the reconnect must record one win and one loss")
	}
	if *won.Coins != 16 || won.Recent[0].CoinsEarned != 6 || *lost.Coins != 10 || lost.Recent[0].CoinsEarned != 0 {
		t.Fatal("the reconnect must credit only the survivor, exactly once")
	}
}

func TestAICoinPlacements(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	service := account.New(db, identity.Options())
	server := NewManager(db, DefaultConfig())
	var links []*Link
	for _, name := range []string{"Alice", "Bob"} {
		member, err := identity.Signup(ctx, service, name, account.Input{Name: name, Password: "a-long-password"}, "")
		must(t, err)
		link, err := server.Connect(ctx, member.Session, JoinRequest{Mode: "quick", Capacity: 4})
		must(t, err)
		links = append(links, link)
	}
	host := links[0]
	key := rooms + host.RoomID
	load := func() *Room {
		t.Helper()
		var r Room
		found, err := db.Get(ctx, key, &r)
		must(t, err)
		if !found {
			t.Fatal("missing room")
		}
		return &r
	}
	startRound := func(r *Room) {
		t.Helper()
		vote := botRequest(r)
		vote.BotLevel = 10
		for _, l := range links {
			must(t, l.Act(ctx, vote))
		}
		expireCountdown(t, host)
	}
	startRound(load())

	// Put both members ahead of the bots with just one safe tile left.
	// The last reveal settles the four-player round through the manager.
	r := load()
	knownBoard(r, 0)
	for i := 2; i < len(r.Board); i++ {
		r.open(i, "start")
	}
	r.Players["p1"].Score, r.Players["p2"].Score = 10, 2
	r.Players["p3"].NextMove, r.Players["p4"].NextMove = time.Time{}, time.Time{}
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(key, r, time.Now().Add(retention))
	}))
	must(t, host.Act(ctx, cellAction(r, "reveal", 1)))
	r = load()
	awards := map[*Link]int{host: 10, links[1]: 5}
	for l, want := range awards {
		stats, err := service.Stats(ctx, l.session)
		must(t, err)
		if *stats.Coins != 10+want || stats.AI == nil || len(stats.AI.Recent) != 1 ||
			stats.AI.Recent[0].CoinsEarned != want || len(stats.Recent) != 0 || stats.QuickStreak != 0 {
			t.Fatalf("incorrect AI settlement for %s: %+v", l.PlayerID, stats)
		}
		if s := r.snapshot(time.Now(), l.PlayerID); s.Phase != PhaseEnded || s.CoinsEarned != want {
			t.Fatalf("%s saw %d coins, want %d", l.PlayerID, s.CoinsEarned, want)
		}
	}
	must(t, host.Act(ctx, Action{Type: "returnWaiting", RoomID: r.ID, Phase: PhaseEnded, Round: r.Round}))
	r = load()
	for l, want := range awards {
		s := r.snapshot(time.Now(), l.PlayerID)
		if s.CoinsEarned != 0 || s.LastResult == nil || s.LastResult.CoinsEarned != want {
			t.Fatalf("incorrect previous-round reward for %s", l.PlayerID)
		}
	}
	startRound(r)
	if s := load().snapshot(time.Now(), host.PlayerID); s.Round != 2 || s.LastResult != nil || s.CoinsEarned != 0 {
		t.Fatal("prior award carried into the new round")
	}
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

type pausedDB struct {
	storage.DB
	calls int
}

func (db *pausedDB) Run(ctx context.Context, _ func(storage.Tx) error) error {
	db.calls++
	<-ctx.Done()
	return ctx.Err()
}

func TestRoomWriterCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := &pausedDB{}
		m := NewManager(db, DefaultConfig())
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		for _, step := range []struct {
			room string
			want int
		}{{"ROOM01", 1}, {"ROOM01", 1}, {"ROOM02", 2}} {
			l := &Link{RoomID: step.room, manager: m}
			go func() {
				if err := l.Disconnect(ctx, true); !errors.Is(err, context.Canceled) {
					t.Errorf("disconnect returned %v", err)
				}
			}()
			synctest.Wait()
			if db.calls != step.want {
				t.Errorf("after %s got %d concurrent writes, want %d", step.room, db.calls, step.want)
			}
		}
		cancel()
		synctest.Wait()
		m.writers.Range(func(id, _ any) bool {
			t.Errorf("leaked writer for %v", id)
			return true
		})
	})
}

func TestConcurrentRoomDeparture(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var a, b storage.DB
			if backend == "firestore" {
				a, b = emulatorClients(t)
			} else {
				a = testDB(t)
				b = a
			}
			service := account.New(a, identity.Options())
			// Three independent room writers, with two seats on one instance.
			servers := []*Manager{NewManager(a, DefaultConfig()), NewManager(b, DefaultConfig()), NewManager(a, DefaultConfig())}
			req := JoinRequest{Mode: "quick", Capacity: 4}
			links := make([]*Link, req.Capacity)
			for i := range links {
				guest, err := service.Authenticate(t.Context(), "guest", account.Input{}, "", "")
				must(t, err)
				links[i], err = servers[i%len(servers)].Connect(t.Context(), guest.Session, req)
				must(t, err)
				if links[i].RoomID != links[0].RoomID {
					t.Fatal("guests did not join the same room")
				}
			}
			// Match the WebSocket operation budget, including local writer waits.
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			done := make(chan error, len(links))
			for _, link := range links {
				go func() { done <- link.Disconnect(ctx, true) }()
			}
			for range links {
				if err := <-done; err != nil {
					t.Errorf("release player: %v", err)
				}
			}
			for _, key := range []string{rooms + links[0].RoomID, req.settings().queueKey()} {
				var record any
				found, err := a.Get(t.Context(), key, &record)
				must(t, err)
				if found {
					t.Errorf("still stored after all players left: %s", key)
				}
			}
		})
	}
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
				expireCountdown(t, host)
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
		stop <- l1.Watch(ctx, BoardUpdates{}, func(u RoomUpdate) error {
			if u.State == nil {
				return nil
			}
			select {
			case states <- *u.State:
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
	must(t, l1.Act(ctx, Action{Type: "chat", RoomID: l1.RoomID, Text: "sample line"}))
	chat := next().Chat
	if len(chat) != 1 {
		t.Fatal("expected one visible message to report")
	}
	message := chat[0]
	must(t, m2.ModerateChat(ctx, bob.Session, "report", ChatRequest{RoomID: l2.RoomID, MessageID: message.ID, Reason: "spam"}))
	must(t, l1.Act(ctx, Action{Type: "ready"}))
	must(t, l2.Act(ctx, Action{Type: "ready"}))
	expireCountdown(t, l2)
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
	for _, stats := range []account.Stats{stats1, stats2} {
		if want := 6 * stats.Wins; *stats.Coins != 10+want || stats.Recent[0].CoinsEarned != want {
			t.Fatalf("concurrent resignations awarded %d coins for %s", *stats.Coins-10, stats.Recent[0].Outcome)
		}
	}
	must(t, service.Logout(ctx, alice.Token))
	if err := reconnected.Heartbeat(ctx); err != account.ErrSession {
		t.Fatalf("logout ignored: %v", err)
	}
	// An ended public room still belongs to a disconnected returning player.
	must(t, reconnected.Disconnect(ctx, true))
	must(t, l2.Disconnect(ctx, false))
	back, err := m1.Connect(ctx, bob.Session, JoinRequest{Mode: "resume", Room: l2.RoomID})
	must(t, err)
	must(t, back.Disconnect(ctx, true))
	if found, err := b.Get(ctx, rooms+l2.RoomID, &Room{}); err != nil || found {
		t.Fatal("finished public room retained after all humans left", err)
	}
	after, err := service.Stats(ctx, bob.Session)
	must(t, err)
	if len(after.Recent) != 1 || after.Wins != stats2.Wins || after.Losses != stats2.Losses || *after.Coins != *stats2.Coins {
		t.Fatal("room removal changed settlement")
	}
	// Reports have independent retention and can still be reviewed or deleted.
	opts := identity.Options()
	opts.AdminID, opts.PrepareChatRemoval = bob.Session.ID, PrepareChatRemoval
	admin := account.New(b, opts)
	reports, err := admin.Reports(ctx, bob.Token)
	must(t, err)
	if len(reports) != 1 || len(reports[0].Messages) != 1 || reports[0].Messages[0].Text != message.Text {
		t.Fatal("lost evidence after room removal")
	}
	must(t, admin.DeleteReport(ctx, bob.Token, reports[0].ID))
}

func TestPrivateRoomKeepsCodeAfterLastLeave(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	accounts := account.New(db, identity.Options())
	a, err := identity.Signup(ctx, accounts, "alice", account.Input{}, "")
	must(t, err)
	b, err := identity.Signup(ctx, accounts, "bob", account.Input{}, "")
	must(t, err)
	m := NewManager(db, DefaultConfig())
	first, err := m.Connect(ctx, a.Session, JoinRequest{Mode: "create"})
	must(t, err)
	invite := JoinRequest{Mode: "join", Room: first.RoomID}
	second, err := m.Connect(ctx, b.Session, invite)
	must(t, err)
	for _, link := range []*Link{first, second} {
		must(t, link.Act(ctx, Action{Type: "ready"}))
	}
	expireCountdown(t, first)
	must(t, first.Disconnect(ctx, true))
	must(t, second.Disconnect(ctx, true))
	newSeat, err := m.Connect(ctx, b.Session, invite)
	must(t, err)
	if newSeat.RoomID != first.RoomID {
		t.Fatal("lost private invitation")
	}
}
