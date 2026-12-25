package game

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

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
			other.Marks = cellMarks{i: MarkFlag}
			if mode == Normal {
				other.Marks[i] = markHit
			}
			if got := r.botChoices(observer); !slices.Equal(got, neighbors) {
				t.Fatalf("%s: hidden mine or another player's marks affected choices at %d: %v", mode, i, got)
			}
			if mode == Normal {
				observer.Marks[i] = markHit
			} else {
				r.open(i, other.ID)
			}
			want := slices.DeleteFunc(slices.Clone(neighbors), func(j int) bool { return j == i })
			if got := r.botChoices(observer); !slices.Equal(got, want) {
				t.Fatalf("%s: ignored a visible mine at %d, got %v", mode, i, got)
			}
			delete(observer.Marks, i)
		}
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

func TestBotMegaBoard(t *testing.T) {
	r := table(t, Normal, 4)
	cfg, err := r.Config.Level("mega")
	must(t, err)
	r.Config = cfg
	r.generateBoard()
	p := r.Players["p4"]
	for n := 1; n <= 16 && r.Phase == PhasePlaying; n++ {
		move, ok := r.botMove(p)
		if !ok {
			t.Fatal("stalled on large board")
		}
		must(t, r.act(start.Add(time.Duration(n)*3*time.Second), p, move))
	}
}
