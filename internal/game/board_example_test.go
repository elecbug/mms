//go:build mmsdocs

package game

import (
	"testing"
	"time"
)

// Play the same 4×4 position from docs/architecture/board.md in both modes.
// Use three seats so a Hardcore elimination does not immediately end the round.
func TestDocumentedChord(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		t.Run(mode, func(t *testing.T) {
			r := table(t, mode, 3)
			r.Config.Width, r.Config.Height = 4, 4
			knownBoard(r, 1, 3, 4, 12)
			r.open(10, "start")
			r.neighbors(10, func(i int) { r.open(i, "start") })
			r.flood([]int{10}, "start", nil, true)
			if r.RevealedSafe != 9 || r.safeTotal() != 12 || r.Board[5].Value != 2 {
				t.Fatal("wrong starting position")
			}
			now := start.Add(time.Second)
			p1, p2 := r.Players["p1"], r.Players["p2"]
			flag := func(p *seat, i int) {
				a := cellAction(r, "mark", i)
				a.State = MarkFlag
				must(t, r.act(now, p, a))
			}
			flag(p1, 2)
			flag(p1, 8)
			flag(p2, 1)
			flag(p2, 4)
			move := cellAction(r, "chord", 5)
			must(t, r.act(now, p1, move))
			if r.RevealedSafe != 9 || p1.LastOpen != nil || p1.mineHits() != 1 || p1.Marks[1] != markHit {
				t.Fatal("the wrong chord must hit exactly one mine without opening a safe prefix")
			}
			for _, id := range r.ids() {
				s := r.snapshot(now, id)
				tiles, marks := 9, 2
				if id == "p1" {
					tiles++
				}
				if id == "p3" {
					marks = 0
				}
				if len(s.Revealed) != tiles || len(s.Marks) != marks || s.Players[0].MineHits != 1 ||
					(s.StunMsLeft > 0) != (mode == Normal && id == "p1") {
					t.Fatalf("unexpected %s view after p1's chord", id)
				}
			}
			must(t, r.act(now, p2, move))
			if r.Result == nil || r.Result.WinnerID != "p2" || p2.OpenedSafe != 3 ||
				p2.LastOpen == nil || p2.LastOpen.Index != 5 || r.Board[5].OpenedBy != "start" {
				t.Fatal("wrong outcome for the correct chord")
			}
			for _, i := range []int{0, 2, 8} {
				if r.Board[i].OpenedBy != "p2" || r.Board[i].Value != 2 || p1.Marks[i] != "" {
					t.Fatalf("wrong owner, number or stale flag at %d", i)
				}
			}
			for _, id := range r.ids() {
				s := r.snapshot(now, id)
				if len(s.Revealed) != 16 || len(s.Marks) != 0 || s.StunMsLeft != 0 {
					t.Fatalf("unexpected %s view at round end", id)
				}
			}
		})
	}
}

// Enumerate the possible draws outside the central region on the smallest
// board. All retry positions have a mine at index 1 and leave index 0 safe.
func TestDocumentedOpening(t *testing.T) {
	r := table(t, Normal, 2)
	r.Config.Width, r.Config.Height = 4, 4
	candidates := []int{0, 1, 2, 3, 4, 8, 12}
	var draws, clears, retry int
	for mask := 1; mask < (1<<len(candidates))-1; mask++ {
		var mines []int
		for bit, i := range candidates {
			if mask&(1<<bit) != 0 {
				mines = append(mines, i)
			}
		}
		knownBoard(r, mines...)
		r.flood([]int{10}, "start", nil, true)
		draws++
		if r.RevealedSafe == r.safeTotal() {
			clears++
		}
		if r.Board[1].Mine && !r.Board[0].Mine {
			retry++
			if r.Board[0].OpenedBy != "" {
				t.Fatalf("reserved corner opened with mines at %v", mines)
			}
		}
	}
	t.Logf("%d draws, %d immediate clears, %d retry positions", draws, clears, retry)
	if draws != 126 || retry != 32 || clears != 13 {
		t.Fatal("unexpected opening coverage")
	}
}
