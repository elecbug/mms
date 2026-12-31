package game

import "testing"

func TestFloodAcrossOpenRow(t *testing.T) {
	r := table(t, Normal, 2)
	r.Config.Width, r.Config.Height = 100, 100
	knownBoard(r, 9999)
	a, b := r.Players["p1"], r.Players["p2"]
	for i := 4900; i < 5000; i++ {
		r.open(i, b.ID)
	}
	a.Marks[63], b.Marks[63], a.Marks[64] = MarkQuestion, MarkFlag, MarkFlag
	// Overlapping seeds above the row stop at cells opened by the other
	// player. Only the acting player's flag can block this expansion.
	if n := r.flood([]int{0, 1, 1}, a.ID, a.Marks, false); n != 4899 || r.RevealedSafe != 4999 {
		t.Fatal("ordinary opening", n, r.RevealedSafe)
	}
	if r.Board[5000].IsOpen() || r.Board[64].IsOpen() || a.Marks[63] != "" || b.Marks[63] != "" {
		t.Fatal("wrong boundary or private marks")
	}
	// A blank chord crosses the row without changing its ownership.
	if n := r.flood([]int{0}, a.ID, a.Marks, true); n != 4999 || r.RevealedSafe != 9998 {
		t.Fatal("blank chord", n, r.RevealedSafe)
	}
	if r.Board[4900].OpenedBy() != b.ID || r.Board[9998].OpenedBy() != a.ID || r.Board[9999].IsOpen() {
		t.Fatal("changed owner or opened a mine")
	}
	if n := r.flood([]int{0}, a.ID, a.Marks, true); n != 0 {
		t.Fatal("duplicate credit", n)
	}
	if n := r.flood([]int{0}, b.ID, b.Marks, true); n != 1 || a.Marks[64] != "" || r.RevealedSafe != r.safeTotal() {
		t.Fatal("missing final unflagged cell", n, r.RevealedSafe)
	}
}

func BenchmarkMegaFlood(b *testing.B) {
	for _, test := range []struct {
		name  string
		seeds []int
		want  int
	}{
		{"number", []int{1}, 1},
		{"chord", []int{1, 100, 101}, 3},
		{"sparse", []int{5050}, 9999},
	} {
		b.Run(test.name, func(b *testing.B) {
			r, _ := megaBenchmarkBoard(b)
			knownBoard(r, 0)
			clean := append(boardCells(nil), r.Board...)
			b.ReportAllocs()
			for b.Loop() {
				if test.want > len(test.seeds) {
					copy(r.Board, clean)
				} else {
					for _, i := range test.seeds {
						r.Board[i].Opener = 0
					}
				}
				r.RevealedSafe = 0
				if n := r.flood(test.seeds, "p2", nil, false); n != test.want || n != r.RevealedSafe {
					b.Fatal(n, r.RevealedSafe)
				}
			}
		})
	}
}
