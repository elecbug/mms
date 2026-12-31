package game

import "testing"

func TestLastOpenTracksPressedTile(t *testing.T) {
	r := match(t)
	knownBoard(r, 1, 143)
	p1, p2 := r.Players["p1"], r.Players["p2"]
	must(t, r.act(start, p1, cellAction(r, "reveal", 0)))
	reveal := SafeOpen{Seq: r.Seq, Index: 0}
	p2.Marks[1] = MarkFlag
	must(t, r.act(start, p2, cellAction(r, "chord", 0)))
	chord := SafeOpen{Seq: r.Seq, Index: 0}
	if p2.OpenedSafe != 2 || r.Board[0].OpenedBy() != "p1" {
		t.Fatal("expected a multi-tile chord on another player's number")
	}
	// Two clicks at the same timestamp must survive a single combined update.
	for _, id := range r.ids() {
		ps := r.snapshot(start, id).Players
		if ps[0].LastOpen == nil || *ps[0].LastOpen != reveal || ps[1].LastOpen == nil || *ps[1].LastOpen != chord {
			t.Fatalf("wrong public step anchors for %s: %v %v", id, ps[0].LastOpen, ps[1].LastOpen)
		}
	}
	r.open(40, "start")
	must(t, r.act(start, p1, cellAction(r, "chord", 40)))
	if p1.LastOpen.Index != 40 || p1.LastOpen.Seq != r.Seq || p1.OpenedSafe < 3 {
		t.Fatal("zero flood lost its origin")
	}
	r.start(start)
	if p1.LastOpen != nil || p2.LastOpen != nil {
		t.Fatal("a new round replayed a previous step")
	}
}

func TestMineDoesNotPublishStep(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		for _, kind := range []string{"chord", "reveal"} {
			r := table(t, mode, 2)
			knownBoard(r, 0, 143)
			p := r.Players["p1"]
			must(t, r.act(start, p, cellAction(r, "reveal", 1)))
			last := *p.LastOpen
			target := 0
			if kind == "chord" {
				p.Marks[2] = MarkFlag
				target = 1
			}
			must(t, r.act(start, p, cellAction(r, kind, target)))
			for _, viewer := range r.ids() {
				s := r.snapshot(start, viewer)
				if got := s.Players[0].LastOpen; got == nil || *got != last {
					t.Fatalf("%s %s changed the public step after a mine: %v", mode, kind, got)
				}
				privateHit := false
				for _, cell := range s.Revealed {
					if cell.Value == -1 && cell.OpenedBy != "" {
						if cell.X != 0 || cell.Y != 0 || cell.OpenedBy != p.ID {
							t.Fatalf("wrong impact tile: %+v", cell)
						}
						privateHit = true
					}
				}
				if privateHit != (viewer == p.ID) {
					t.Fatalf("%s %s impact visibility for %s: %t", mode, kind, viewer, privateHit)
				}
			}
		}
	}
}
