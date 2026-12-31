package game

import (
	"encoding/json"
	"maps"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
)

func TestBoardCursor(t *testing.T) {
	r := table(t, Normal, 2)
	r.Config.Width, r.Config.Height = 100, 100
	knownBoard(r, 302, 9999)
	r.open(5050, "start")
	marks := r.Players["p1"].Marks
	marks[302] = MarkQuestion
	var cursor boardCursor // Legacy large boards already support deltas.
	view := func() Snapshot { return r.visibleSnapshot(start, "p1", &cursor) }
	s := view()
	if s.Delta || len(s.Revealed) != 1 || len(s.Marks) != 1 {
		t.Fatal("first frame was incomplete")
	}
	marks[302], marks[101] = markHit, MarkFlag
	s = view()
	if !s.Delta || len(s.Revealed) != 1 || s.Revealed[0].Value != -1 || len(s.Marks) != 2 || s.Marks[1].State != "" {
		t.Fatal("lost hit or mark removal")
	}
	if next := view(); !next.Delta || len(next.Revealed) != 0 || len(next.Marks) != 0 {
		t.Fatal("repeated unchanged private board")
	}
	r.Round++
	knownBoard(r, 302, 9999)
	clear(marks)
	r.open(5050, "start")
	if s = view(); s.Delta || len(s.Revealed) != 1 {
		t.Fatal("rematch retained prior cursor")
	}
	r.Phase = PhaseEnded
	if s = view(); s.Delta || len(s.Revealed) != 3 {
		t.Fatal("ended game needs full board with mines")
	}
}

func TestFinalBoardReuse(t *testing.T) {
	r := table(t, Normal, 2)
	knownBoard(r, 0, 100)
	r.open(1, "start")
	a, b := r.Players["p1"], r.Players["p2"]
	a.Marks[0], a.Marks[2], b.Marks[2] = markHit, MarkQuestion, MarkFlag
	var legacy boardCursor
	alice, bob := boardCursor{updates: BoardUpdates{Results: true}}, boardCursor{updates: BoardUpdates{AllSizes: true, Results: true}}
	view := func(p *seat, c *boardCursor) Snapshot { return r.visibleSnapshot(start, p.ID, c) }
	view(a, &alice)
	view(b, &bob)
	if view(a, &alice).Delta || !view(b, &bob).Delta {
		t.Fatal("result negotiation changed playing deltas")
	}
	r.finish(start, Result{Reason: "score"})
	full := func(p *seat, c *boardCursor, owner, mark string) {
		t.Helper()
		s := view(p, c)
		if s.Delta || len(s.Revealed) != 3 || s.Revealed[0].OpenedBy != owner ||
			len(s.Marks) != 1 || s.Marks[0].State != mark {
			t.Fatal("missing complete viewer-specific result")
		}
	}
	full(a, &alice, a.ID, MarkQuestion)
	full(b, &bob, "", MarkFlag)
	full(a, &legacy, a.ID, MarkQuestion)
	must(t, r.act(start, a, Action{Type: "chat", Text: "Good game", RoomID: r.ID, Phase: r.Phase, Round: r.Round, Roster: r.Roster}))
	for _, s := range []Snapshot{view(a, &alice), view(b, &bob)} {
		if !s.Delta || s.Revealed == nil || len(s.Revealed) != 0 || s.Marks == nil ||
			len(s.Marks) != 0 || len(s.Chat) != 1 || s.Result == nil || len(s.Players) != 2 {
			t.Fatal("expected empty board changes and updated result chat")
		}
	}
	full(a, &legacy, a.ID, MarkQuestion)
	fresh := boardCursor{updates: alice.updates}
	full(a, &fresh, a.ID, MarkQuestion)
	r.Roster++
	full(a, &alice, a.ID, MarkQuestion)
	r.Round++ // The watch may have coalesced a whole round.
	full(a, &alice, a.ID, MarkQuestion)
	must(t, r.reopen(start, a.ID))
	if s := view(a, &alice); s.Delta || len(s.Revealed) != 0 || len(s.Marks) != 0 || s.Phase != PhaseWaiting {
		t.Fatal("waiting room retained finished board")
	}
}

// Apply coalesced updates for two independent viewers and compare each
// reconstruction with the full visible board, including empty deltas.
func TestBoardDeltaReconstruction(t *testing.T) {
	r := table(t, Normal, 2)
	knownBoard(r, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9)
	r.open(66, "start")
	type client struct {
		cursor boardCursor
		opened map[int]PublicCell
		marked map[int]string
	}
	clients := map[string]*client{"p1": {}, "p2": {}}
	for step := range 40 {
		a, b := r.Players["p1"].Marks, r.Players["p2"].Marks
		switch step % 4 {
		case 0:
			a[step/4] = MarkQuestion
			b[step/4] = MarkFlag
			a[100+step] = MarkFlag
		case 1:
			a[step/4] = markHit
			b[step/4] = MarkQuestion
			r.open(99+step, "p2")
			r.open(10+step, "auto")
		case 2:
			delete(b, step/4)
		}
		for id, c := range clients {
			if id == "p2" && step%4 == 2 {
				continue
			}
			c.cursor.updates.AllSizes = true
			if step == 17 {
				c.cursor = boardCursor{updates: BoardUpdates{AllSizes: true}}
			}
			got := r.visibleSnapshot(start, id, &c.cursor)
			if got.Delta != (step != 0 && step != 17) {
				t.Fatalf("bad delta flag at %d", step)
			}
			if !got.Delta {
				c.opened = make(map[int]PublicCell)
				c.marked = make(map[int]string)
			}
			index := func(x, y int) int { return y*r.Config.Width + x }
			for _, tile := range got.Revealed {
				i := index(tile.X, tile.Y)
				if _, ok := c.opened[i]; ok {
					t.Fatalf("repeated cell %d", i)
				}
				c.opened[i] = tile
			}
			for _, m := range got.Marks {
				i := index(m.X, m.Y)
				if m.State == "" {
					delete(c.marked, i)
				} else {
					c.marked[i] = m.State
				}
			}
			full := r.snapshot(start, id)
			opened, marked := make(map[int]PublicCell), make(map[int]string)
			for _, tile := range full.Revealed {
				opened[index(tile.X, tile.Y)] = tile
			}
			for _, m := range full.Marks {
				marked[index(m.X, m.Y)] = m.State
			}
			if !maps.Equal(c.opened, opened) || !maps.Equal(c.marked, marked) {
				t.Fatalf("%s diverged at step %d", id, step)
			}
			if id == "p2" && len(c.opened) != r.RevealedSafe {
				t.Fatal("private hit leaked")
			}
		}
	}
}

func megaBenchmarkBoard(b *testing.B) (*Room, time.Time) {
	b.Helper()
	cfg, err := DefaultConfig().Level("mega")
	if err != nil {
		b.Fatal(err)
	}
	r := newRoom("ABCD12", "quick", Settings{Normal, 4, "mega"}, cfg)
	now := time.Now()
	for _, id := range seatIDs {
		if _, err := r.join(now, account.Identity{ID: id, Name: id}, id, false); err != nil {
			b.Fatal(err)
		}
	}
	r.Phase, r.Round = PhasePlaying, 1
	r.Board = make(boardCells, cfg.Width*cfg.Height)
	for i := range 6000 {
		r.open(i, "p1")
	}
	return r, now
}

func BenchmarkMegaCellUpdate(b *testing.B) {
	r, now := megaBenchmarkBoard(b)
	var cursor boardCursor
	r.visibleSnapshot(now, "p1", &cursor)
	r.open(6000, "p2")
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		cursor.cells[6000], cursor.safe = coveredCell, 6000
		frame := r.visibleSnapshot(now, "p1", &cursor)
		if len(frame.Revealed) != 1 || !frame.Delta || frame.Revealed[0].OpenedBy != "p2" {
			b.Fatal("wrong frame")
		}
	}
}

// Read a stored four-player room, open one safe cell, then encode the room
// as a storage transaction would. Exclude the database and network calls.
func BenchmarkMegaRoomUpdate(b *testing.B) {
	r, _ := megaBenchmarkBoard(b)
	for i := r.safeTotal(); i < len(r.Board); i++ {
		r.Board[i].Mine = true
		r.neighbors(i, func(j int) { r.Board[j].Value++ })
	}
	raw, err := json.Marshal(r)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		var room Room
		if err := json.Unmarshal(raw, &room); err != nil {
			b.Fatal(err)
		}
		room.open(6000, "p2")
		room.Seq++
		if _, err := json.Marshal(&room); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMegaFinalBoard(b *testing.B) {
	r, now := megaBenchmarkBoard(b)
	for i := r.safeTotal(); i < len(r.Board); i++ {
		r.Board[i].Mine = true
	}
	r.finish(now, Result{Reason: "survival"})
	for _, test := range []struct {
		name  string
		reuse bool
	}{{"full", false}, {"reuse", true}} {
		b.Run(test.name, func(b *testing.B) {
			cursor := boardCursor{updates: BoardUpdates{Results: test.reuse}}
			first := r.visibleSnapshot(now, "p1", &cursor)
			if first.Delta || len(first.Revealed) != 8000 {
				b.Fatal("incomplete final board")
			}
			want := len(first.Revealed)
			if test.reuse {
				want = 0
			}
			b.ReportAllocs()
			for b.Loop() {
				frame := r.visibleSnapshot(now, "p1", &cursor)
				if frame.Delta != test.reuse || len(frame.Revealed) != want {
					b.Fatal("wrong result update")
				}
			}
		})
	}
}
