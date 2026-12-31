package game

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

func table(t *testing.T, mode string, capacity int) *Room {
	t.Helper()
	r := newRoom("N3WABC", "create", Settings{mode, capacity, "normal"}, DefaultConfig())
	for i, id := range r.ids() {
		identity := account.Identity{ID: "owner-" + id, Name: "Guest" + id}
		seatID, err := r.join(readyAt, identity, "socket-"+id, false)
		must(t, err)
		if seatID != id || r.Phase != PhaseWaiting {
			t.Fatalf("seat %s joined as %s in phase %s", id, seatID, r.Phase)
		}
		must(t, r.act(readyAt, r.Players[id], Action{Type: "ready"}))
		if i+1 < capacity && (r.Phase != PhaseWaiting || !r.CountdownUntil.IsZero()) {
			t.Fatal("started before reaching capacity")
		}
	}
	r.advance(start)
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
		r.Board[0].IsOpen() || r.RevealedSafe != 1 || alice.Eliminated != "" {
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
	must(t, r.act(t0, bob, cellAction(r, "reveal", 0)))
	if bob.Score != -MinePenalty || alice.Score != -MinePenalty {
		t.Fatal("second player's independent hit failed")
	}
	recovered := t0.Add(2 * time.Second)
	if r.pool(recovered) != 3 {
		t.Fatal("a mine reset the shared bonus before it reached the cap")
	}
	for _, kind := range []string{"mark", "reveal", "chord"} {
		if err := r.act(recovered, alice, cellAction(r, kind, 0)); err == nil || err == ErrStunned {
			t.Fatalf("accepted %s on a blocked mine", kind)
		}
	}
	fake := cellAction(r, "mark", 2)
	fake.State = markHit
	if err := r.act(recovered, alice, fake); err != ErrRequest {
		t.Fatal("client manufactured a mine")
	}
	t1 := start.Add(12 * time.Second)
	r.advance(t1)
	if r.pool(t1) != 4 || r.RevealedSafe != 1 {
		t.Fatalf("normal bonus should stay capped during idle: %.1f", r.pool(t1))
	}
	// The known mine counts as a flag in a chord. Leave a flagged safe
	// square to make another action possible.
	alice.Marks[80] = MarkFlag
	must(t, r.act(t1, alice, cellAction(r, "chord", 1)))
	if alice.Score != -MinePenalty+10+4+float64(alice.OpenedSafe) || r.pool(t1) != 0 || r.Phase != PhasePlaying {
		t.Fatalf("incorrect shared bonus: %+v", alice)
	}
	must(t, r.act(t1.Add(time.Second), bob, cellAction(r, "reveal", 80)))
	if bob.Score != -MinePenalty+11.5 || bob.Combo != 1 || r.Result.WinnerID != "p1" {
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
	backToWaiting(t, r, r.Finished)
	readyAndStart(t, r, t1.Add(2*time.Second))
	if r.Round != 2 || r.Phase != PhasePlaying || len(alice.Marks) != 0 || alice.Score != 0 {
		t.Fatal("normal rematch retained mine knowledge or score")
	}
}

func TestMostMineHits(t *testing.T) {
	for _, tc := range []struct {
		name     string
		hits     []int
		lastSeat string
		want     string
	}{
		{"no hits", []int{0, 0}, "", ""},
		{"sole leader", []int{1, 0}, "", "p1"},
		{"tie", []int{2, 1, 2}, "", ""},
		{"guest leads", []int{2, 0, 1, 3}, "guest", ""},
		{"guest ties", []int{1, 0, 1}, "guest", ""},
		{"eliminated player leads", []int{1, 1, 2}, "resign", "p3"},
		{"eliminated AI", []int{2, 1, 0}, "bot", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := table(t, Normal, len(tc.hits))
			ids := r.ids()
			for i, id := range ids {
				for j := range tc.hits[i] {
					r.Players[id].Marks[j] = markHit
				}
			}
			last := r.Players[ids[len(ids)-1]]
			switch tc.lastSeat {
			case "guest":
				last.Guest = true
			case "resign":
				last.Eliminated = "resign"
			case "bot":
				last.Bot, last.BotLevel, last.Eliminated = true, 2, "disconnect"
			}
			r.Players["p1"].Marks[5] = MarkFlag
			r.Players["p1"].Marks[6] = MarkQuestion
			r.Players["p1"].Score = 50
			r.finishByScore(start, "score", "")
			results := r.results()
			for id, p := range r.Players {
				if got := results[p.Owner].MostMineHits; got != (id == tc.want) {
					t.Errorf("most mine hits for %s = %v, want leader %q", id, got, tc.want)
				}
			}
		})
	}
}

func TestMineDetectorSettlement(t *testing.T) {
	r := table(t, Normal, 3)
	r.Mode = "quick"
	r.Players["p3"].Guest = true
	knownBoard(r, 0, 143)
	must(t, r.act(start, r.Players["p1"], cellAction(r, "reveal", 0)))
	must(t, r.act(start, r.Players["p3"], cellAction(r, "reveal", 0)))
	must(t, r.act(start.Add(MineStun), r.Players["p1"], cellAction(r, "reveal", 143)))
	must(t, r.act(start.Add(10*time.Second), r.Players["p1"], cellAction(r, "reveal", 80)))
	if r.Result == nil || r.Result.WinnerID != "p1" {
		t.Fatalf("expected winner to recover from two hits, got %+v", r.Result)
	}
	ctx, db := t.Context(), testDB(t)
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		for _, id := range []string{"p1", "p2"} {
			if err := tx.Put("mms_stats/"+r.Players[id].Owner, account.Stats{}, time.Time{}); err != nil {
				return err
			}
		}
		return nil
	}))
	must(t, db.Run(ctx, func(tx storage.Tx) error { return r.recordResults(tx, r.results()) }))
	for _, id := range []string{"p1", "p2"} {
		var stats account.Stats
		_, err := db.Get(ctx, "mms_stats/"+r.Players[id].Owner, &stats)
		must(t, err)
		if a := stats.Achievements["detector"]; (a.EarnedAt > 0) != (id == "p1") || a.ClaimedAt != 0 || stats.Inventory["detector"].GrantedAt != 0 {
			t.Fatalf("unexpected detector achievement for %s: %+v", id, a)
		}
	}
}

func TestNormalMineStun(t *testing.T) {
	r := table(t, Normal, 2)
	knownBoard(r, 0, 143)
	r.open(1, "start")
	p := r.Players["p1"]
	due := r.deadlineFor("p1")
	must(t, r.act(start, p, cellAction(r, "reveal", 0)))
	if r.snapshot(start, "p1").StunMsLeft != 2000 || r.deadlineFor("p1") != due {
		t.Fatal("expected a two-second stun without a room timer")
	}
	other, err := json.Marshal(r.snapshot(start, "p2"))
	must(t, err)
	if bytes.Contains(other, []byte("stunMsLeft")) || bytes.Contains(other, []byte("StunnedUntil")) {
		t.Fatal("opponent saw a private stun")
	}
	flag := cellAction(r, "mark", 80)
	flag.State = MarkFlag
	must(t, r.act(start, r.Players["p2"], flag))

	// A replacement connection on a different server sees the original deadline.
	r.disconnect(start, p, false)
	data, err := json.Marshal(r)
	must(t, err)
	must(t, json.Unmarshal(data, r))
	resume := start.Add(750 * time.Millisecond)
	id, err := r.join(resume, account.Identity{ID: p.Owner}, "replacement", true)
	must(t, err)
	p = r.Players[id]
	if r.snapshot(resume, id).StunMsLeft != 1250 {
		t.Fatal("reconnection changed the stun deadline")
	}
	end := start.Add(2 * time.Second)
	last := end.Add(-time.Nanosecond)
	seq := r.Seq
	reveal, chord := cellAction(r, "reveal", 12), cellAction(r, "chord", 1)
	for _, a := range []Action{flag, reveal, chord} {
		if err := r.act(last, p, a); err != ErrStunned {
			t.Fatalf("%s during stun: %v", a.Type, err)
		}
	}
	if r.Seq != seq || r.snapshot(last, id).StunMsLeft != 1 || p.Score != -MinePenalty ||
		len(p.Marks) != 1 || r.RevealedSafe != 1 || r.pool(end) != 1 {
		t.Fatal("blocked actions changed the board, penalty, bonus or stun")
	}
	if r.snapshot(end, id).StunMsLeft != 0 {
		t.Fatal("stun lasted longer than two seconds")
	}
	for _, a := range []Action{flag, reveal, chord} {
		must(t, r.act(end, p, a))
	}
	// The first open collects the one point accrued during the two-second
	// stun. The next open at the same instant still gets its combo.
	if p.Score != -MinePenalty+10+1+11+float64(p.OpenedSafe) {
		t.Fatal("wrong action, combo or time bonus after the stun")
	}
}

func TestPracticeChordStunAndRematch(t *testing.T) {
	r := newRoom("ABC123", "practice", Settings{Normal, 1, "normal"}, DefaultConfig())
	id, err := r.join(start, account.Identity{ID: "solo"}, "socket", false)
	must(t, err)
	p := r.Players[id]
	knownBoard(r, 2)
	r.open(1, "start")
	p.Marks[0] = MarkFlag
	must(t, r.act(start, p, cellAction(r, "chord", 1)))
	if r.snapshot(start, id).StunMsLeft != 2000 || p.Score != -MinePenalty || r.RevealedSafe != 1 || p.Marks[2] != markHit {
		t.Fatal("wrong chord should trigger one private hit without revealing safe neighbors")
	}
	now := start.Add(time.Second)
	if err := r.act(now, p, cellAction(r, "mark", 0)); err != ErrStunned {
		t.Fatalf("cleared flag during stun: %v", err)
	}
	must(t, r.act(now, p, Action{Type: "resign", Round: 1}))
	if r.Phase != PhaseEnded || r.snapshot(now, id).StunMsLeft != 0 {
		t.Fatal("stun prevented resigning or outlasted the round")
	}
	must(t, r.act(now, p, Action{Type: "ready", Round: 1}))
	if r.Round != 2 || r.snapshot(now, id).StunMsLeft != 0 {
		t.Fatal("rematch retained a stun")
	}
	knownBoard(r, 0)
	must(t, r.act(now, p, cellAction(r, "reveal", 0)))
	r.disconnect(now, p, true)
	if !p.Left || r.Phase != PhaseEnded {
		t.Fatal("stun prevented leaving practice")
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
	if r.Board[center].OpenedBy() != "auto" || r.Board[35].IsOpen() || r.Board[37].OpenedBy() != p.ID ||
		p.OpenedSafe != r.safeTotal()-10 || p.Score != float64(p.OpenedSafe)+10.5 {
		t.Fatalf("blank expansion altered prior cells, flag scope or points: %+v", p)
	}
	seq, score := r.Seq, p.Score
	if err := r.act(start.Add(2*time.Second), p, move); err == nil || r.Seq != seq || p.Score != score || p.Combo != 1 {
		t.Fatal("no-op double-click collected points")
	}
	delete(p.Marks, 35)
	must(t, r.act(start.Add(3*time.Second), p, move))
	// One tile, the 11-point combo action and two seconds of shared bonus.
	if r.Result == nil || r.Result.WinnerID != "p1" || p.Score != score+13 {
		t.Fatal("failed to expand through existing empty region")
	}
}

func TestMineReactionDoesNotIdentifyOpponentTile(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		r := table(t, mode, 4)
		knownBoard(r, 0, 10, 20)
		a, b := r.Players["p1"], r.Players["p2"]
		b.Marks[0] = MarkFlag
		must(t, r.act(start, a, cellAction(r, "reveal", 0)))
		other := r.snapshot(start, b.ID)
		if other.Players[0].MineHits != 1 || other.StunMsLeft != 0 || len(other.Revealed) != 0 ||
			len(other.Marks) != 1 || other.Marks[0].State != MarkFlag {
			t.Fatal("opponent should see only the cat reaction and their own flag", mode)
		}
		if own := r.snapshot(start, a.ID); len(own.Revealed) != 1 || own.Revealed[0].OpenedBy != a.ID {
			t.Fatal("mine missing from its owner's view")
		}
		r.finish(start, Result{Reason: "score"})
		for _, c := range r.snapshot(start, b.ID).Revealed {
			if c.Value == -1 && c.OpenedBy != "" {
				t.Fatal("final mine map identified another player's hit")
			}
		}
		r.start(start)
		if r.snapshot(start, b.ID).Players[0].MineHits != 0 {
			t.Fatal("new round inherited a cat reaction")
		}
	}
}

func TestLegacyHardcoreMineBecomesPrivate(t *testing.T) {
	r := table(t, Hardcore, 3)
	knownBoard(r, 0)
	r.open(0, "p1")
	r.Players["p1"].Eliminated = "mine"
	data, err := json.Marshal(r)
	must(t, err)
	var restored Room
	must(t, json.Unmarshal(data, &restored))
	if len(restored.snapshot(start, "p2").Revealed) != 0 || restored.Players["p1"].Marks[0] != markHit {
		t.Fatal("restoring a legacy room exposed a mine")
	}
}

func TestFourPlayerEliminationAndTimeout(t *testing.T) {
	r := table(t, Hardcore, 4)
	knownBoard(r, 0, 10, 20)
	p1, p2, p3 := r.Players["p1"], r.Players["p2"], r.Players["p3"]
	must(t, r.act(start, p1, cellAction(r, "reveal", 0)))
	if r.Phase != PhasePlaying || p1.Eliminated != "mine" || !p1.StunnedUntil.IsZero() || p1.Marks[0] != markHit || r.Board[0].IsOpen() {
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
		if result.Capacity != 4 || result.GameMode != Hardcore || result.MostMineHits || (result.Outcome == "win") != (id == "p4") ||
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
	r.afterReveal(start, nil)
	for id, expected := range map[string]string{"p1": "loss", "p2": "draw", "p3": "draw", "p4": "loss"} {
		if r.outcome(id) != expected || r.results()["owner-"+id].Outcome != expected {
			t.Errorf("wrong outcome: %s", id)
		}
	}
	backToWaiting(t, r, start)
	readyAndStart(t, r, start)
	if r.Round != 2 || p["p1"].Eliminated != "" || p["p1"].Score != 0 {
		t.Fatal("spectator was not reset")
	}
}

func TestMaximumRoomSize(t *testing.T) {
	r := table(t, Normal, 4)
	r.Config.Width, r.Config.Height, r.Config.MineCount = 100, 100, 9990
	r.generateBoard()
	for i, c := range r.Board {
		if !c.IsOpen() {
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
		if c := r.Board[i]; c.Mine || c.IsOpen() {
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
	expected := float64(moves)*(cfg.ScoreRate+cfg.ScoreRate/20) + float64(total-initial)*cfg.CellBonus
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

func TestCellStorageFormats(t *testing.T) {
	// Describe both formats independently of the representation in memory.
	type legacyCell struct {
		Mine     bool   `json:"m,omitempty"`
		Value    int    `json:"v,omitempty"`
		OpenedBy string `json:"o,omitempty"`
	}
	var legacy []legacyCell
	packed := []byte{1}
	for owner, name := range []string{"", "start", "auto", "p1", "p2", "p3", "p4"} {
		for value := range 9 {
			for mine := range 2 {
				legacy = append(legacy, legacyCell{mine == 1, value, name})
				packed = append(packed, byte(owner<<5|mine<<4|value))
			}
		}
	}
	array, err := json.Marshal(legacy)
	must(t, err)
	binary, err := json.Marshal(packed)
	must(t, err)
	for _, input := range [][]byte{array, binary} {
		var board boardCells
		must(t, json.Unmarshal(input, &board))
		if len(board) != len(legacy) {
			t.Fatal("wrong board size")
		}
		for i, c := range board {
			want := legacy[i]
			if c.Mine != want.Mine || int(c.Value) != want.Value || c.OpenedBy() != want.OpenedBy || c.IsOpen() != (want.OpenedBy != "") {
				t.Fatalf("changed cell at %d", i)
			}
		}
		plain, err := json.Marshal([]Cell(board))
		must(t, err)
		data, err := json.Marshal(board)
		must(t, err)
		if !bytes.Equal(plain, array) || !bytes.Equal(data, binary) {
			t.Fatal("changed a persisted cell encoding")
		}
	}
	for _, input := range []string{`[{"o":"p5"}]`, `[{"o":3}]`} {
		if json.Unmarshal([]byte(input), new(boardCells)) == nil {
			t.Fatal("accepted invalid opener")
		}
	}
	if _, err := json.Marshal(boardCells{{Opener: openerFor("p5")}}); err == nil {
		t.Fatal("packed an unknown owner")
	}
}

func TestPackedStorageCompatibility(t *testing.T) {
	board := make(boardCells, 1024)
	notes := make(cellMarks)
	for i := range board {
		board[i] = Cell{Value: int8(i % 9), Mine: i%2 != 0, Opener: cellOpener(i % len(packedOwners))}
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

func TestPackedStorageAllSizes(t *testing.T) {
	for _, level := range Levels {
		t.Run(level, func(t *testing.T) {
			cfg, err := DefaultConfig().Level(level)
			must(t, err)
			board := make(boardCells, cfg.Width*cfg.Height)
			for i := range board {
				board[i] = Cell{Value: int8(i % 9), Mine: i%6 == 0}
				if i%3 == 1 {
					board[i].Opener = openerFor("p2")
				}
			}
			plain, err := json.Marshal([]Cell(board))
			must(t, err)
			packed, err := json.Marshal(board)
			must(t, err)
			if packed[0] != '"' || len(packed) >= len(plain) {
				t.Fatal("board not packed")
			}
			for _, data := range [][]byte{plain, packed} {
				var restored boardCells
				must(t, json.Unmarshal(data, &restored))
				if !slices.Equal(restored, board) {
					t.Fatal("board changed on reload")
				}
			}
			t.Logf("%s board JSON bytes: array=%d packed=%d", level, len(plain), len(packed))
		})
	}
	for _, empty := range []boardCells{nil, {}} {
		raw, err := json.Marshal(empty)
		must(t, err)
		var restored boardCells
		must(t, json.Unmarshal(raw, &restored))
		if len(restored) != 0 || (restored == nil) != (empty == nil) {
			t.Fatal("empty board changed shape")
		}
	}
}
