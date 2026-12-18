package game

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
)

func table(t *testing.T, mode string, capacity int) *Room {
	t.Helper()
	r := newRoom("N3WABC", "create", Settings{mode, capacity, "normal"}, DefaultConfig())
	for i, id := range r.ids() {
		identity := account.Identity{ID: "owner-" + id, Name: "Guest" + id}
		seatID, err := r.join(start, identity, "socket-"+id, false)
		must(t, err)
		if seatID != id || r.Phase != PhaseWaiting {
			t.Fatalf("seat %s joined as %s in phase %s", id, seatID, r.Phase)
		}
		must(t, r.act(start, r.Players[id], Action{Type: "ready"}))
		if i+1 < capacity && r.Phase != PhaseWaiting {
			t.Fatal("started before reaching capacity")
		}
	}
	if r.Phase != PhasePlaying || r.Round != 1 {
		t.Fatal("all ready did not start the game")
	}
	for _, p := range r.Players {
		if p.Score != 0 || p.OpenedSafe != 0 || p.Combo != 0 {
			t.Fatal("the initial flood gave someone points")
		}
	}
	if _, err := r.join(start, account.Identity{ID: "extra", Name: "Extra"}, "s", false); err != ErrRoomFull {
		t.Fatalf("joined a full game: %v", err)
	}
	return r
}

// Supply predictable positions for actions without exposing test layouts
// through production endpoints.
func knownBoard(r *Room, mines ...int) {
	r.Board = make([]Cell, r.Config.Width*r.Config.Height)
	r.Config.MineCount = len(mines)
	r.RevealedSafe = 0
	for _, i := range mines {
		r.Board[i].Mine = true
		r.neighbors(i, func(j int) { r.Board[j].Value++ })
	}
}

func TestNormalMinesAndBonus(t *testing.T) {
	r := table(t, Normal, 3)
	knownBoard(r, 0, 143)
	r.open(1, "start")
	alice, bob := r.Players["p1"], r.Players["p2"]
	bob.Marks[0] = MarkQuestion
	alice.Combo = 4
	t0 := start.Add(4 * time.Second)
	must(t, r.act(t0, alice, cellAction(r, "reveal", 0)))
	if alice.Score != -MinePenalty || alice.Combo != 0 || r.Phase != PhasePlaying ||
		r.Board[0].OpenedBy != "" || r.RevealedSafe != 1 || alice.Eliminated != "" {
		t.Fatal("mine must cost points once without opening the shared cell")
	}
	if bob.Marks[0] != MarkQuestion {
		t.Fatal("another player's mark changed")
	}
	for _, id := range r.ids() {
		view := r.snapshot(t0, id)
		mine := slices.ContainsFunc(view.Revealed, func(c PublicCell) bool { return c.Value == -1 })
		event := slices.ContainsFunc(view.Events, func(e Event) bool { return e.Type == "hit" })
		if mine != (id == "p1") || event != (id == "p1") {
			t.Fatalf("private mine exposed to %s", id)
		}
	}
	for _, kind := range []string{"mark", "reveal", "chord"} {
		if err := r.act(t0, alice, cellAction(r, kind, 0)); err == nil {
			t.Fatalf("accepted %s on a blocked mine", kind)
		}
	}
	fake := cellAction(r, "mark", 2)
	fake.State = markHit
	if err := r.act(t0, alice, fake); err == nil {
		t.Fatal("client manufactured a mine")
	}
	must(t, r.act(t0, bob, cellAction(r, "reveal", 0)))
	if bob.Score != -MinePenalty || alice.Score != -MinePenalty {
		t.Fatal("second player's independent hit failed")
	}
	t1 := start.Add(12 * time.Second)
	r.advance(t1)
	if r.pool(t1) != 120 || r.RevealedSafe != 1 {
		t.Fatalf("normal bonus lost during idle: %.1f", r.pool(t1))
	}
	// The known mine counts as a flag in a chord. Leave a flagged safe
	// square to make another action possible.
	alice.Marks[80] = MarkFlag
	must(t, r.act(t1, alice, cellAction(r, "chord", 1)))
	if alice.Score != -MinePenalty+120+float64(alice.OpenedSafe) || r.pool(t1) != 0 || r.Phase != PhasePlaying {
		t.Fatalf("incorrect shared bonus: %+v", alice)
	}
	must(t, r.act(t1.Add(time.Second), bob, cellAction(r, "reveal", 80)))
	if bob.Score != -MinePenalty+11 || bob.Combo != 1 || r.Result.WinnerID != "p1" {
		t.Fatalf("second bonus or winner: %+v %+v", bob, r.Result)
	}
	results := r.results()
	for id, p := range r.Players {
		match := results[p.Owner]
		if match.Level != "normal" || match.RoomType != "create" || match.Play == nil ||
			match.Play.DurationMs != 13000 || match.Play.OpenedSafe != p.OpenedSafe ||
			(match.Play.MineHits == 1) != (id == "p1" || id == "p2") {
			t.Fatalf("private hit count or play totals for %s: %+v", id, match)
		}
	}
	for _, p := range r.Players {
		must(t, r.act(t1, p, Action{Type: "ready", Round: 1}))
	}
	if r.Round != 2 || r.Phase != PhasePlaying || len(alice.Marks) != 0 || alice.Score != 0 {
		t.Fatal("normal rematch retained mine knowledge or score")
	}
}

func TestBlankDoubleClick(t *testing.T) {
	r := table(t, Normal, 2)
	knownBoard(r, 0)
	p := r.Players["p1"]
	center := 6 + 6*r.Config.Width
	r.open(center, "auto")
	r.neighbors(center, func(j int) { r.open(j, "start") })
	p.Marks[35] = MarkFlag
	r.Players["p2"].Marks[37] = MarkFlag
	move := cellAction(r, "chord", center)
	must(t, r.act(start.Add(time.Second), p, move))
	if r.Board[center].OpenedBy != "auto" || r.Board[35].OpenedBy != "" || r.Board[37].OpenedBy != p.ID ||
		p.OpenedSafe != r.safeTotal()-10 || p.Score != float64(p.OpenedSafe)+10 {
		t.Fatalf("blank expansion altered prior cells, flag scope or points: %+v", p)
	}
	seq, score := r.Seq, p.Score
	if err := r.act(start.Add(2*time.Second), p, move); err == nil || r.Seq != seq || p.Score != score || p.Combo != 1 {
		t.Fatal("no-op double-click collected points")
	}
	delete(p.Marks, 35)
	must(t, r.act(start.Add(3*time.Second), p, move))
	if r.Result == nil || r.Result.WinnerID != "p1" || p.Score != score+23 {
		t.Fatal("failed to expand through existing empty region")
	}
}

func TestFourPlayerEliminationAndTimeout(t *testing.T) {
	r := table(t, Hardcore, 4)
	knownBoard(r, 0, 10, 20)
	p1, p2, p3 := r.Players["p1"], r.Players["p2"], r.Players["p3"]
	must(t, r.act(start, p1, cellAction(r, "reveal", 0)))
	if r.Phase != PhasePlaying || p1.Eliminated != "mine" || r.Board[0].OpenedBy != "p1" {
		t.Fatal("one mine should eliminate only its owner")
	}
	if err := r.act(start, p1, cellAction(r, "reveal", 1)); err == nil {
		t.Fatal("spectator played after elimination")
	}
	r.disconnect(start, p1, true)
	must(t, r.act(start, p2, Action{Type: "resign", Round: 1}))
	if r.Result != nil {
		t.Fatal("resignation ended the match with two players left")
	}
	r.disconnect(start, p3, false)
	r.advance(start.Add(r.Config.DisconnectGrace))
	if r.Result == nil || r.Result.WinnerID != "p4" || p3.Eliminated != "disconnect" {
		t.Fatal("last survivor did not win")
	}
	results := r.results()
	for _, id := range r.ids() {
		result := results["owner-"+id]
		if result.Capacity != 4 || result.GameMode != Hardcore || (result.Outcome == "win") != (id == "p4") ||
			result.Play == nil || (result.Play.MineHits == 1) != (id == "p1") {
			t.Fatalf("bad result for %s: %+v", id, result)
		}
	}
}

func TestMultiplayerTieAndRematch(t *testing.T) {
	r := table(t, Hardcore, 4)
	p := r.Players
	p["p1"].Score = 120
	p["p2"].Score, p["p3"].Score, p["p4"].Score = 50, 50, 34
	must(t, r.act(start, p["p1"], Action{Type: "resign", Round: 1}))
	r.RevealedSafe = r.safeTotal()
	r.checkScore(start)
	for id, expected := range map[string]string{"p1": "loss", "p2": "draw", "p3": "draw", "p4": "loss"} {
		if r.outcome(id) != expected || r.results()["owner-"+id].Outcome != expected {
			t.Errorf("wrong outcome: %s", id)
		}
	}
	for _, id := range r.ids() {
		must(t, r.act(start, p[id], Action{Type: "ready", Round: 1}))
	}
	if r.Round != 2 || p["p1"].Eliminated != "" || p["p1"].Score != 0 {
		t.Fatal("spectator was not reset")
	}
}

func TestMaximumRoomSize(t *testing.T) {
	r := table(t, Normal, 4)
	r.Config.Width, r.Config.Height, r.Config.MineCount = 100, 100, 9990
	r.generateBoard()
	for i, c := range r.Board {
		if c.OpenedBy == "" {
			for _, p := range r.Players {
				p.Marks[i] = []string{MarkQuestion, MarkFlag, markHit}[i%3]
			}
		}
	}
	data, err := json.Marshal(r)
	must(t, err)
	t.Logf("100×100 with four full sets of marks: %d bytes", len(data))
	if len(data) > 40*1024 {
		t.Fatal("large room was not compacted")
	}
	var saved Room
	must(t, json.Unmarshal(data, &saved))
	if !slices.Equal(r.Board, saved.Board) || !maps.Equal(r.Players["p4"].Marks, saved.Players["p4"].Marks) {
		t.Fatal("incomplete large room")
	}
}

func TestCompleteMegaRound(t *testing.T) {
	r := table(t, Normal, 4)
	cfg, err := r.Config.Level("mega")
	must(t, err)
	r.Level, r.Config = "mega", cfg
	r.start(start)
	initial, moves := r.RevealedSafe, 0
	// Rotate after every safe click, so each move collects exactly one
	// second of bonus with no multiplier. Reload the room during the match.
	for i := range r.Board {
		if c := r.Board[i]; c.Mine || c.OpenedBy != "" {
			continue
		}
		p := r.Players[r.ids()[moves%r.Capacity]]
		moves++
		now := start.Add(time.Duration(moves) * time.Second)
		must(t, r.act(now, p, cellAction(r, "reveal", i)))
		if moves%500 == 0 {
			data, err := json.Marshal(r)
			must(t, err)
			must(t, json.Unmarshal(data, r))
		}
	}
	total, points := initial, 0.0
	for id, p := range r.Players {
		total += p.OpenedSafe
		points += p.Score
		view := r.snapshot(r.Finished, id)
		if view.Phase != PhaseEnded || view.RevealedSafe != 8000 || len(view.Revealed) != 10000 {
			t.Fatalf("incomplete final board for %s", id)
		}
	}
	t.Logf("%d starting cells, %d moves, %d safe cells, %.1f points", initial, moves, total, points)
	expected := float64(moves)*cfg.ScoreRate + float64(total-initial)*cfg.CellBonus
	if total != 8000 || points != expected {
		t.Fatalf("incorrect credited cells or expected score %.1f", expected)
	}
}

func TestExistingRoomCompatibility(t *testing.T) {
	var r Room
	must(t, json.Unmarshal([]byte(`{"Mode":"create","Phase":"waiting"}`), &r))
	if r.GameMode != Hardcore || r.Capacity != 2 || r.Level != "normal" {
		t.Fatalf("old room lost its rules: %+v", r.Settings)
	}
	for _, size := range []int{-1, 1, 5} {
		if (JoinRequest{Mode: "quick", Capacity: size}).settings().valid("quick") {
			t.Errorf("accepted %d players", size)
		}
	}
}

func TestPackedStorageCompatibility(t *testing.T) {
	board := make(boardCells, 1024)
	notes := make(cellMarks)
	for i := range board {
		board[i] = Cell{Value: i % 9, Mine: i%2 != 0, OpenedBy: packedOwners[i%len(packedOwners)]}
		if i%5 != 0 {
			notes[i] = packedMarks[1+i%3]
		}
	}
	// Existing uncompressed data must still load after a deploy.
	for _, value := range []any{board, []Cell(board)} {
		data, err := json.Marshal(value)
		must(t, err)
		var loaded boardCells
		must(t, json.Unmarshal(data, &loaded))
		if !slices.Equal(loaded, board) {
			t.Fatal("changed owners, mines or counts")
		}
	}
	for _, value := range []any{notes, map[int]string(notes)} {
		data, err := json.Marshal(value)
		must(t, err)
		var loaded cellMarks
		must(t, json.Unmarshal(data, &loaded))
		if !maps.Equal(loaded, notes) {
			t.Fatal("changed marks")
		}
	}
	for _, raw := range [][]byte{{packedV1}, {2, 0}, {packedV1, 0xe0}, {packedV1, 9}} {
		data, err := json.Marshal(raw)
		must(t, err)
		if json.Unmarshal(data, new(boardCells)) == nil {
			t.Errorf("accepted malformed board %x", raw)
		}
	}
}
