package game

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// Compare the full set of equally good choices before any random slip.
func (r *Room) botChoices(p *seat) []int {
	choices, _, _ := r.botCandidates(p, false)
	return choices
}

func (r *Room) botMove(p *seat) (Action, bool) {
	choices := r.botChoices(p)
	if len(choices) == 0 {
		return Action{}, false
	}
	return r.botReveal(choices[0]), true
}

func TestBotDeducesMinesBeforeChoosingSafeTiles(t *testing.T) {
	r := table(t, Normal, 2)
	r.Config.Width, r.Config.Height = 4, 4
	knownBoard(r, 0, 14)
	// The last clue (15) proves 14 is a mine. The earlier clues at 10
	// and 11 can then be used to prove five safe tiles around them.
	for _, i := range []int{10, 11, 15} {
		r.open(i, "start")
	}
	p := r.Players["p2"]
	p.Marks[5] = MarkFlag
	want := []int{6, 7, 9, 13}
	before, err := json.Marshal(r)
	must(t, err)
	if got := r.botChoices(p); !slices.Equal(got, want) {
		t.Fatalf("safe choices %v, want %v", got, want)
	}
	move, ok := r.botMove(p)
	if !ok || move.Type != "reveal" || move.RoomID != r.ID || move.Round != r.Round || move.Phase != r.Phase ||
		move.X == nil || move.Y == nil || !slices.Contains(want, *move.Y*r.Config.Width+*move.X) {
		t.Fatalf("invalid move: %+v", move)
	}
	after, err := json.Marshal(r)
	must(t, err)
	if !bytes.Equal(before, after) {
		t.Fatal("choosing a move changed the room")
	}
	must(t, r.act(start.Add(time.Second), p, move))
	if p.Score <= 0 || p.OpenedSafe == 0 {
		t.Fatal("bot did not score through the ordinary reveal rules")
	}
}

func TestBotSeesOnlyPublicCluesAndItsOwnHits(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		r := table(t, mode, 3)
		r.Config.Width, r.Config.Height = 4, 4
		observer, other := r.Players["p3"], r.Players["p2"]
		// Clue 5 is always a one. Every neighbor should remain an equally
		// plausible guess as the hidden mine and another seat's marks move.
		neighbors := []int{0, 1, 2, 4, 6, 8, 9, 10}
		for _, i := range neighbors {
			knownBoard(r, i, 12, 15)
			r.open(5, "start")
			other.Marks = cellMarks{i: markHit, 12: MarkFlag}
			for level := 1; level <= len(BotLevels); level++ {
				observer.BotLevel = level
				got, _, intent := r.botCandidates(observer, mode == Hardcore)
				if !slices.Equal(got, neighbors) || mode == Hardcore && intent != botSlip {
					t.Fatalf("%s level %d: hidden mine or another player's marks affected choices at %d: %v", mode, level, i, got)
				}
			}
			observer.Marks[i] = markHit
			want := slices.DeleteFunc(slices.Clone(neighbors), func(j int) bool { return j == i })
			if got := r.botChoices(observer); !slices.Equal(got, want) {
				t.Fatalf("%s: ignored a visible mine at %d, got %v", mode, i, got)
			}
			delete(observer.Marks, i)
		}
	}
}

func TestBotReasoningLevels(t *testing.T) {
	r := table(t, Normal, 2)
	r.Config.Width, r.Config.Height = 4, 4
	p := r.Players["p2"]
	check := func(level int, want []int, delay time.Duration) {
		t.Helper()
		p.BotLevel = level
		got, thought, _ := r.botCandidates(p, false)
		if !slices.Equal(got, want) || thought != delay {
			t.Fatalf("level %d got %v in %v, want %v in %v", level, got, thought, want, delay)
		}
	}
	// Even a lower estimated global mine density cannot justify a
	// guess deep in covered territory.
	knownBoard(r, 1)
	r.open(0, "start")
	for level := 1; level <= len(BotLevels); level++ {
		check(level, []int{1, 4, 5}, 2*time.Second)
	}

	// Clues 0 and 1 each need one mine. {4,5} is a subset of {2,4,5,6}.
	// Level 2 uses the lower estimate, 3 combines overlapping estimates,
	// and 4 proves that both squares in the difference are safe.
	knownBoard(r, 4, 8, 9, 13, 14, 15)
	r.open(0, "start")
	r.open(1, "start")
	check(2, []int{2, 4, 5, 6}, 2*time.Second)
	check(3, []int{2, 6}, 2*time.Second)
	check(4, []int{2, 6}, 700*time.Millisecond)

	// Clue 1 needs three mines in {0,4,5,6}, clue 2 needs one in
	// {3,5,6,7}. They overlap but neither is a subset of the other.
	knownBoard(r, 0, 4, 5, 12)
	r.open(1, "start")
	r.open(2, "start")
	check(4, []int{3, 7}, 2*time.Second)
	check(5, []int{3, 7}, 700*time.Millisecond)
	if r.botTargetAvailable(p, 0) || r.botTargetAvailable(p, 4) {
		t.Fatal("level 5 retained a mine proven by overlapping clues")
	}
	// High levels should also get faster on moves that need extra thought.
	for level, ms := range []int{180, 130, 90, 55, 28} {
		check(level+6, []int{3, 7}, time.Duration(ms)*time.Millisecond)
	}
}

func TestBotProvesSafeTileByContradiction(t *testing.T) {
	r := table(t, Hardcore, 2)
	r.Config.Width, r.Config.Height = 4, 4
	p := r.Players["p2"]
	// All layouts have the same visible clues. If 7 were mined, the one
	// at 3 would clear 2 and 6. The three at 1 would need both 4 and 5
	// mined, contradicting the one at 8.
	for _, mines := range [][]int{{0, 2, 4}, {0, 5, 6}, {0, 2, 5}, {0, 4, 6}} {
		knownBoard(r, mines...)
		for _, i := range []int{1, 3, 8} {
			r.open(i, "start")
		}
		p.BotLevel = 7
		if len(r.botChoices(p)) != 0 {
			t.Fatal("a pairwise comparison alone cannot prove this move")
		}
		view, _ := r.botView(p)
		before := slices.Clone(view)
		if r.botMineContradicts(view, 7, 1) || !r.botMineContradicts(view, 7, 8) ||
			r.botMineContradicts(view, 0, 32) || !slices.Equal(view, before) {
			t.Fatal("trial leaked pencil marks or exceeded the chain limit")
		}
		for level := 8; level <= 10; level++ {
			p.BotLevel = level
			choices, delay, intent := r.botCandidates(p, false)
			if !slices.Equal(choices, []int{7}) || intent != botDeduction || delay != botPace(level)/10 {
				t.Fatalf("level %d, mines %v: got %v %s after %v", level, mines, choices, intent, delay)
			}
		}
	}
}

func TestBotMistakesAndFocus(t *testing.T) {
	r := table(t, Normal, 2)
	r.Config.Width, r.Config.Height = 4, 4
	p := r.Players["p2"]
	knownBoard(r, 0, 14)
	for _, i := range []int{1, 10, 11} {
		r.open(i, "start")
	}
	if !r.botTargetAvailable(p, 14) {
		t.Fatal("changed target before a mine could be deduced")
	}
	r.open(15, "p1")
	if r.botTargetAvailable(p, 15) || r.botTargetAvailable(p, 14) {
		t.Fatal("kept an opened tile or a mine proven by the new clue")
	}
	p.BotFocus = 10 + 1
	for level, rate := range []int{0, 18, 12, 8, 4, 2, 1, 0, 0, 0, 0} {
		p.BotLevel = level
		for roll := range 100 {
			if botMistake(level, roll) != (roll < rate) {
				t.Fatalf("wrong mistake threshold at level %d, roll %d", level, roll)
			}
		}
		if got, delay, intent := r.botCandidates(p, false); !slices.Equal(got, []int{6, 9}) || delay != 0 || intent != botDeduction {
			t.Fatalf("level %d lost focus near the previous safe click: %v in %v", level, got, delay)
		}
		// A slip can try an uncertain neighbor even with guaranteed safe
		// choices available. It cannot aim at the known mine at 14.
		if got, delay, intent := r.botCandidates(p, true); !slices.Equal(got, []int{2}) || delay != time.Second || intent != botSlip {
			t.Fatalf("level %d did not make a plausible nearby slip: %v in %v", level, got, delay)
		}
	}
	p.Marks[0] = markHit
	if got, _, _ := r.botCandidates(p, true); !slices.Equal(got, []int{6, 9}) {
		t.Fatalf("forced a slip when every mine was known: %v", got)
	}
}

func TestBotNoMove(t *testing.T) {
	r := table(t, Hardcore, 2)
	knownBoard(r, 0)
	p := r.Players["p2"]
	p.Eliminated = "mine"
	if _, ok := r.botMove(p); ok {
		t.Fatal("eliminated seat can play")
	}
	p.Eliminated = ""
	for i := 1; i < len(r.Board); i++ {
		r.open(i, "start")
	}
	if _, ok := r.botMove(p); ok {
		t.Fatal("chose a mine after every safe tile was opened")
	}
}

func TestBotOnlyPlaysTheVisibleEdge(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		r := table(t, mode, 2)
		r.Config.Width, r.Config.Height = 4, 4
		bot := r.Players["p2"]
		bot.Bot = true
		for level := 1; level <= len(BotLevels); level++ {
			bot.BotLevel = level
			for _, mistake := range []bool{false, true} {
				knownBoard(r, 1, 4, 5)
				// No clues at all, then a three surrounded by known mines.
				// Even proving the remaining interior safe is not a reason
				// to jump across the sealed border.
				for step := range 2 {
					if step == 1 {
						r.open(0, "start")
					}
					if choices, _, _ := r.botCandidates(bot, mistake); len(choices) > 0 {
						t.Fatalf("no playable edge: %s level %d offered %v", mode, level, choices)
					}
				}
				knownBoard(r, 1)
				r.open(0, "start")
				if r.botTargetAvailable(bot, 15) {
					t.Fatal("stale plan outside the visible edge survived")
				}
				choices, _, intent := r.botCandidates(bot, mistake)
				if !mistake && mode == Hardcore {
					if len(choices) != 0 {
						t.Fatal("hardcore guessed without a mistake")
					}
					continue
				}
				if !slices.Equal(choices, []int{1, 4, 5}) || (intent == botSlip) != mistake {
					t.Fatalf("wrong edge, mode %s level %d mistake %v: %v %s", mode, level, mistake, choices, intent)
				}
			}
		}
	}
}

func TestBotDeductionsPreservePlayableEdge(t *testing.T) {
	r := table(t, Normal, 2)
	r.Config.Width, r.Config.Height = 4, 4
	knownBoard(r, 2, 10, 12)
	r.open(0, "start")
	r.open(15, "start")
	p := r.Players["p2"]
	p.Marks = cellMarks{1: MarkFlag, 4: MarkQuestion, 10: markHit}
	check := func(want []int) {
		t.Helper()
		for level := 1; level <= len(BotLevels); level++ {
			p.BotLevel = level
			got, delay, intent := r.botCandidates(p, false)
			if !slices.Equal(got, want) || delay != 0 || intent != botDeduction {
				t.Fatalf("level %d got %v after %v (%s), want %v", level, got, delay, intent, want)
			}
		}
	}
	// Both the open zero and the one satisfied by a private hit must offer
	// safe neighbors. The hit itself cannot extend the playable edge.
	check([]int{4, 5, 11, 14})
	r.open(11, "p1")
	check([]int{4, 5, 6, 7, 14})
}

func BenchmarkMegaBotMove(b *testing.B) {
	cfg, err := DefaultConfig().Level("mega")
	if err != nil {
		b.Fatal(err)
	}
	r := newRoom("ABCD12", "quick", Settings{Normal, 4, "mega"}, cfg)
	r.Phase, r.Round = PhasePlaying, 1
	// Recreate the same position with the safe cells of the first 75 rows open.
	rng := rand.New(rand.NewPCG(6, 82))
	knownBoard(r, rng.Perm(cfg.Width * cfg.Height)[:cfg.MineCount]...)
	for i := range 75 * cfg.Width {
		if !r.Board[i].Mine {
			r.open(i, "p1")
		}
	}
	p := &seat{Player: Player{ID: "p2", Bot: true, BotLevel: 10, Connected: true}}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if choices, _, intent := r.botCandidates(p, false); len(choices) == 0 || intent != botDeduction {
			b.Fatal("missing safe choice")
		}
	}
}

func TestBotMegaBoard(t *testing.T) {
	r := table(t, Normal, 4)
	cfg, err := r.Config.Level("mega")
	must(t, err)
	r.Config = cfg
	r.generateBoard()
	p := r.Players["p4"]
	p.BotLevel = 10
	for n := 1; n <= 16 && r.Phase == PhasePlaying; n++ {
		view, _ := r.botView(p)
		for i, tile := range view {
			if tile.clue == botSafe && r.Board[i].Mine || tile.clue == botMine && !r.Board[i].Mine {
				t.Fatalf("incorrect deduction on turn %d at %d", n, i)
			}
		}
		move, ok := r.botMove(p)
		if !ok {
			for _, tile := range view {
				if tile.frontier && (tile.clue == botSafe || tile.clue == botUnknown) {
					t.Fatal("stalled with a playable edge on a large board")
				}
			}
			break
		}
		must(t, r.act(start.Add(time.Duration(n)*3*time.Second), p, move))
		p.BotFocus = 1 + *move.Y*r.Config.Width + *move.X
	}
}
