package game

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
)

var start = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
var readyAt = start.Add(-3 * time.Second)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func pair(t *testing.T) *Room {
	t.Helper()
	r := newRoom("ABC123", "create", Settings{Hardcore, 2, "normal"}, DefaultConfig())
	for _, name := range []string{"Alice", "Bob"} {
		_, err := r.join(readyAt, account.Identity{ID: "private-" + name, Name: name}, "socket-"+name, false)
		must(t, err)
	}
	return r
}

func match(t *testing.T) *Room {
	t.Helper()
	r := pair(t)
	readyAndStart(t, r, readyAt)
	return r
}

func readyAndStart(t *testing.T, r *Room, now time.Time) {
	t.Helper()
	for _, p := range r.Players {
		must(t, r.act(now, p, Action{Type: "ready", RoomID: r.ID, Phase: PhaseWaiting, Round: r.Round, SettingsVersion: r.SettingsVersion}))
	}
	r.advance(now.Add(3 * time.Second))
	if r.Phase != PhasePlaying {
		t.Fatal("all players ready but match did not start after three seconds")
	}
}

func backToWaiting(t *testing.T, r *Room, now time.Time) {
	t.Helper()
	must(t, r.act(now, r.Players["p1"], Action{Type: "returnWaiting", RoomID: r.ID, Phase: PhaseEnded, Round: r.Round}))
	if r.Phase != PhaseWaiting || r.Result != nil || len(r.Board) != 0 || !r.CountdownUntil.IsZero() {
		t.Fatal("could not return to the waiting room")
	}
	for _, p := range r.Players {
		if p.Ready || p.BotReady || p.Bot {
			t.Fatal("old readiness or AI carried over to the waiting room")
		}
	}
}

func cellAction(r *Room, kind string, i int) Action {
	x, y := i%r.Config.Width, i/r.Config.Width
	return Action{Type: kind, Round: r.Round, X: &x, Y: &y}
}

func TestReadyStartsMatch(t *testing.T) {
	r := pair(t)
	p1, p2 := r.Players["p1"], r.Players["p2"]
	for _, kind := range []string{"resign", "mark", "chord", "reveal"} {
		if err := r.act(readyAt, p1, cellAction(r, kind, 0)); err == nil {
			t.Errorf("%s in lobby accepted", kind)
		}
	}
	must(t, r.act(readyAt, p1, Action{Type: "ready"}))
	if r.Phase != PhaseWaiting || !r.CountdownUntil.IsZero() {
		t.Fatal("started without opponent")
	}
	must(t, r.act(readyAt, p2, Action{Type: "ready"}))
	if r.Phase != PhaseWaiting || !r.deadline().Equal(start) || len(r.Board) != 0 {
		t.Fatal("missing countdown or premature board generation")
	}
	r.advance(start)
	s := r.snapshot(start, p1.ID)
	if s.Phase != PhasePlaying || s.RevealedSafe < 9 || len(s.Revealed) != s.RevealedSafe || s.Round != 1 {
		t.Fatalf("unexpected start: %+v", s)
	}
	for _, cell := range s.Revealed {
		if cell.OpenedBy != "start" || cell.Value < 0 {
			t.Errorf("unsafe starting area: %+v", cell)
		}
	}
	if err := r.act(start, p1, Action{Type: "ready", Round: 1}); err == nil {
		t.Fatal("ready during round")
	}
}

func TestStaleRoomActions(t *testing.T) {
	r := pair(t)
	p := r.Players["p1"]
	if err := r.act(start, p, Action{Type: "ready", RoomID: "OLD123"}); err != ErrRequest || p.Ready {
		t.Fatal("a delayed ready action crossed rooms")
	}
	must(t, r.act(start, p, Action{Type: "ready", RoomID: r.ID}))
	must(t, r.act(start, r.Players["p2"], Action{Type: "ready"})) // Legacy client.
	r.advance(start.Add(3 * time.Second))
	if err := r.act(r.Started, p, Action{Type: "resign", Round: r.Round, RoomID: "OLD123"}); err != ErrRequest || r.Phase != PhasePlaying {
		t.Fatal("accepted another room's resignation")
	}
}

func TestBoardInvariants(t *testing.T) {
	for _, size := range [][3]int{{4, 4, 1}, {4, 4, 6}, {8, 8, 10}, {12, 12, 25}, {16, 16, 45}, {29, 9, 98}, {30, 30, 890}, {100, 100, 2000}, {100, 100, 1}} {
		cfg := DefaultConfig()
		cfg.Width, cfg.Height, cfg.MineCount = size[0], size[1], size[2]
		must(t, cfg.Validate())
		r := newRoom("ABC123", "practice", Settings{Normal, 1, "normal"}, cfg)
		r.generateBoard()
		n := 0
		for i, c := range r.Board {
			if c.Mine {
				n++
				if c.OpenedBy != "" {
					t.Fatal("open mine")
				}
				continue
			}
			k := 0
			r.neighbors(i, func(j int) {
				if r.Board[j].Mine {
					k++
				}
				if c.Value == 0 && c.OpenedBy == "start" && r.Board[j].OpenedBy != "start" {
					t.Fatal("opening did not flood from a zero")
				}
			})
			if k != c.Value {
				t.Errorf("cell %d reports %d want %d", i, c.Value, k)
			}
		}
		if n != cfg.MineCount || r.RevealedSafe < 9 || r.RevealedSafe >= r.safeTotal() {
			t.Fatalf("got %d mines, %d start", n, r.RevealedSafe)
		}
	}
}

func TestPrivateMarksAreViewerScoped(t *testing.T) {
	r := match(t)
	p1 := r.Players["p1"]
	i := 0
	for r.Board[i].OpenedBy != "" {
		i++
	}
	a := cellAction(r, "mark", i)
	a.State = MarkFlag
	must(t, r.act(start, p1, a))
	if len(r.snapshot(start, "p1").Marks) != 1 || len(r.snapshot(start, "p2").Marks) != 0 {
		t.Fatal("private mark scope")
	}
	if err := r.act(start, p1, cellAction(r, "reveal", i)); err == nil {
		t.Fatal("revealed own flag")
	}
	data, err := json.Marshal(r.snapshot(start, "p2"))
	must(t, err)
	for _, private := range []string{"private-", "socket-", "\"flag\"", "\"value\":-1", "Owner", "Board"} {
		if strings.Contains(string(data), private) {
			t.Fatalf("leaked %s", private)
		}
	}
}

func TestFloodAndChord(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		r := match(t)
		p := r.Players["p1"]
		// One mine at index 2. Row zero is [closed, 1, mine, ...].
		r.Config.MineCount = 1
		r.Board = make([]Cell, len(r.Board))
		r.Board[2].Mine = true
		r.neighbors(2, func(i int) { r.Board[i].Value++ })
		r.Board[1].OpenedBy = "start"
		r.RevealedSafe = 1
		if err := r.act(start, p, cellAction(r, "chord", 1)); err == nil {
			t.Fatal("missing flag was accepted")
		}
		if wrong {
			p.Marks[0] = MarkFlag
		} else {
			p.Marks[2] = MarkFlag
		}
		p.Marks[100] = MarkFlag
		must(t, r.act(start.Add(time.Second), p, cellAction(r, "chord", 1)))
		if wrong {
			if r.Result == nil || r.Result.Reason != "mine" || r.RevealedSafe != 1 {
				t.Fatal("unsafe chord was not atomic")
			}
		} else {
			if r.Board[100].OpenedBy != "" || p.OpenedSafe != r.safeTotal()-2 || p.Score != 10+float64(p.OpenedSafe) {
				t.Fatalf("unexpected flood %+v", p)
			}
			delete(p.Marks, 100)
			must(t, r.act(start.Add(2*time.Second), p, cellAction(r, "reveal", 100)))
			if r.Result == nil || r.Result.WinnerID != "p1" || p.Score != float64(p.OpenedSafe)+21 {
				t.Fatal("score/combo win")
			}
		}
	}
}

func TestMineAndRematch(t *testing.T) {
	r := match(t)
	for i, c := range r.Board {
		if c.Mine {
			must(t, r.act(start, r.Players["p1"], cellAction(r, "reveal", i)))
			break
		}
	}
	if r.Result.WinnerID != "p2" || r.Result.Reason != "mine" {
		t.Fatal("mine loss")
	}
	s := r.snapshot(start, "p1")
	if len(s.Revealed) != r.RevealedSafe+r.Config.MineCount {
		t.Fatal("mines not shown at end")
	}
	if err := r.act(start, r.Players["p1"], cellAction(r, "mark", 0)); err == nil {
		t.Fatal("marked after end")
	}
	if err := r.act(start, r.Players["p1"], Action{Type: "ready", Round: 1}); err == nil {
		t.Fatal("end screen allowed direct rematch")
	}
	backToWaiting(t, r, start)
	readyAndStart(t, r, start)
	if r.Result != nil || r.Round != 2 || r.RevealedSafe < 9 {
		t.Fatal("rematch did not reset")
	}
	if err := r.act(r.Started, r.Players["p1"], Action{Type: "resign", Round: 1}); err == nil {
		t.Fatal("stale move applied")
	}
}

func TestIdleAndDisconnectDeadlines(t *testing.T) {
	r := match(t)
	initial := r.RevealedSafe
	r.Players["p1"].Combo = 3
	r.advance(start.Add(8 * time.Second))
	r.advance(start.Add(8 * time.Second))
	if r.RevealedSafe != initial+1 || r.Players["p1"].Combo != 0 || r.pool(start.Add(8*time.Second)) != 0 {
		t.Fatal("idle must reveal once, reset pool and combo")
	}
	r.disconnect(start.Add(9*time.Second), r.Players["p1"], false)
	r.advance(start.Add(38 * time.Second))
	if r.Result != nil {
		t.Fatal("grace cut short")
	}
	r.advance(start.Add(39 * time.Second))
	if r.Result == nil || r.Result.WinnerID != "p2" || r.Result.Reason != "disconnect" {
		t.Fatal("expected disconnect loss")
	}
	r = match(t)
	r.advance(start.Add(lease + r.Config.DisconnectGrace))
	if r.Result == nil || r.Result.Reason != "abandoned" || len(r.results()) != 0 {
		t.Fatal("both absent must not award arbitrary win")
	}
}

func TestReclaimWaitingSlot(t *testing.T) {
	r := pair(t)
	r.disconnect(start, r.Players["p1"], false)
	r.advance(start.Add(r.Config.DisconnectGrace))
	id, err := r.join(start.Add(time.Minute), account.Identity{ID: "three", Name: "Three"}, "third", false)
	must(t, err)
	if id != "p1" || r.Players["p2"].Name != "Bob" {
		t.Fatal("replaced wrong seat")
	}
}

func TestOverlappingReconnectWindows(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		for _, returns := range []bool{false, true} {
			r := table(t, mode, 3)
			p1, p2, spectator := r.Players["p1"], r.Players["p2"], r.Players["p3"]
			must(t, r.act(start, spectator, Action{Type: "resign", Round: 1}))
			r.disconnect(start, p1, false)
			r.disconnect(start.Add(5*time.Second), p2, false)
			first := start.Add(r.Config.DisconnectGrace)
			last := first.Add(5 * time.Second)
			r.advance(first)
			if r.Phase != PhasePlaying || p1.Eliminated != "disconnect" || p2.Eliminated != "" {
				t.Fatal("the first timeout ended the other player's grace period")
			}
			if due := r.deadline(); !due.Equal(last) {
				t.Fatalf("expected the remaining player's deadline %v, got %v", last, due)
			}
			// A late player can spectate but cannot reclaim the board.
			_, err := r.join(first, account.Identity{ID: p1.Owner}, "late", true)
			must(t, err)
			if err := r.act(first, p1, cellAction(r, "mark", 0)); err == nil || r.Result != nil {
				t.Fatal("late reconnect changed the result")
			}
			if !returns {
				r.advance(last)
				if r.Result == nil || r.Result.Reason != "abandoned" || len(r.results()) != 0 {
					t.Fatal("awarded a win despite both players missing their deadline")
				}
				continue
			}
			now := last.Add(-time.Millisecond)
			r.advance(now)
			_, err = r.join(now, account.Identity{ID: p2.Owner}, "on-time", true)
			must(t, err)
			if r.Result == nil || r.Result.WinnerID != p2.ID || r.Result.Reason != "disconnect" {
				t.Fatal("the only player to reconnect on time should win")
			}
		}
	}
}
