package game

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Decode using the published codes, independently of the storage codec.
func checkCellBatch(t *testing.T, want, got Snapshot, packed bool) {
	t.Helper()
	if want.RevealedData != nil || (got.RevealedData != nil) != packed {
		t.Fatal("unexpected reveal format")
	}
	if packed {
		if got.Revealed == nil || len(got.Revealed) != 0 || len(got.RevealedData) != 3*len(want.Revealed) {
			t.Fatal("invalid reveal length")
		}
		owners := [...]string{"", "start", "auto", "p1", "p2", "p3", "p4"}
		for data := got.RevealedData; len(data) > 0; data = data[3:] {
			tag := data[2]
			got.Revealed = append(got.Revealed, PublicCell{
				X: int(data[0]), Y: int(data[1]), Value: int(tag&15) - 1, OpenedBy: owners[tag>>4],
			})
		}
		got.RevealedData = nil
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatal("decoding changed the projected snapshot")
	}
}

func TestCompactCellsPerViewer(t *testing.T) {
	r := table(t, Normal, 4)
	knownBoard(r, 0, 143)
	for i := 1; i <= 24; i++ {
		r.open(i, []string{"start", "auto", "p1", "p2", "p3", "p4"}[i%6])
	}
	r.Players["p1"].Marks[0] = markHit
	r.Players["p2"].Marks[0] = MarkQuestion
	r.Players["p2"].Marks[35] = MarkFlag
	var plain, compact [4]boardCursor
	for i := range plain {
		plain[i].updates = BoardUpdates{AllSizes: true, Results: true}
		compact[i].updates = BoardUpdates{AllSizes: true, Results: true, Compact: true}
	}
	check := func(packed, delta bool) {
		t.Helper()
		for i, id := range r.ids() {
			want := r.visibleSnapshot(start, id, &plain[i])
			got := r.visibleSnapshot(start, id, &compact[i])
			checkCellBatch(t, want, got, packed)
			if got.Delta != delta {
				t.Fatal("unexpected board baseline")
			}
			if !delta {
				hit := want.Revealed[0]
				if r.Phase == PhasePlaying && (hit.Value == -1) != (id == "p1") {
					t.Fatal("wrong viewer for a private mine")
				}
				if r.Phase == PhaseEnded && len(want.Revealed) != r.RevealedSafe+2 {
					t.Fatal("incomplete result")
				}
			}
		}
	}
	check(true, false)
	r.open(25, "p4")
	check(false, true)
	for i := 26; i <= 45; i++ {
		r.open(i, "p3")
	}
	check(true, true)
	r.finish(start, Result{Reason: "score"})
	check(true, false)
	check(false, true)
	for i := range plain {
		plain[i] = boardCursor{updates: plain[i].updates}
		compact[i] = boardCursor{updates: compact[i].updates}
	}
	check(true, false)
}

func TestCompactCellsLargestBoard(t *testing.T) {
	r := table(t, Normal, 4)
	var err error
	r.Config, err = r.Config.Level("mega")
	must(t, err)
	r.Board = make(boardCells, maxCells)
	r.RevealedSafe = 0
	for i := range r.Board {
		if i < r.Config.MineCount {
			r.Board[i].Mine = true
			continue
		}
		r.Board[i].Value = int8(i % 9)
		r.open(i, "p4")
	}
	r.finish(start, Result{Reason: "score"})
	got := r.visibleSnapshot(start, "p2", &boardCursor{updates: BoardUpdates{Compact: true}})
	checkCellBatch(t, r.snapshot(start, "p2"), got, true)
	if len(got.RevealedData) != 30000 {
		t.Fatal("expected 10,000 triples")
	}
}

// Project and marshal the first result with 6,000 safe cells and 2,000 mines.
func BenchmarkMegaReveals(b *testing.B) {
	r, now := megaBenchmarkBoard(b)
	for i := r.safeTotal(); i < len(r.Board); i++ {
		r.Board[i].Mine = true
	}
	r.finish(now, Result{Reason: "survival"})
	for _, test := range []struct {
		name    string
		compact bool
	}{{"plain", false}, {"compact", true}} {
		b.Run(test.name, func(b *testing.B) {
			cursor := boardCursor{updates: BoardUpdates{Compact: test.compact}}
			var size int
			b.ReportAllocs()
			for b.Loop() {
				frame := r.visibleSnapshot(now, "p1", &cursor)
				data, err := json.Marshal(&frame)
				if err != nil {
					b.Fatal(err)
				}
				size = len(data)
			}
			b.ReportMetric(float64(size), "bytes/frame")
		})
	}
}
