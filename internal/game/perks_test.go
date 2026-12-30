package game

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

// Exercise the real settlement, including private results for the other seats.
func checkWinPerks(t *testing.T, r *Room, want ...string) {
	t.Helper()
	if r.Result == nil || r.Result.WinnerID != "p1" {
		t.Fatalf("expected p1 to win: %+v", r.Result)
	}
	ctx, db := t.Context(), testDB(t)
	results := r.results()
	if results["owner-p1"].Outcome != "win" {
		t.Fatal("missing winner's result")
	}
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		for owner := range results {
			if err := tx.Put("mms_stats/"+owner, account.Stats{}, time.Time{}); err != nil {
				return err
			}
		}
		return nil
	}))
	must(t, db.Run(ctx, func(tx storage.Tx) error { return r.recordResults(tx, results) }))
	for owner := range results {
		var stats account.Stats
		_, err := db.Get(ctx, "mms_stats/"+owner, &stats)
		must(t, err)
		for _, item := range []string{"ghost", "superghost", "comeback", "scope", "hourglass", "battlefield"} {
			a := stats.Achievements[item]
			if (a.EarnedAt > 0) != (owner == "owner-p1" && slices.Contains(want, item)) || a.ClaimedAt != 0 || stats.Inventory[item].GrantedAt != 0 {
				t.Errorf("%s achievement for %s = %+v, expected winner perks %v", item, owner, a, want)
			}
		}
	}
	data, err := json.Marshal([]any{r.snapshot(r.Finished, "p2"), results})
	must(t, err)
	for _, field := range []string{"noBoardActions", "allRivalsMined", "lastAtHalf", "perfectFlags", "waitBonus", "board100x100"} {
		if bytes.Contains(bytes.ToLower(data), bytes.ToLower([]byte(field))) {
			t.Errorf("private fact %s escaped into snapshot or history", field)
		}
	}
}

func TestBattlefieldCustomBoard(t *testing.T) {
	for _, width := range []int{99, 100} {
		r := table(t, Normal, 2)
		r.Mode = "quick"
		// The configurable intermediate preset can also use the maximum size.
		r.Config.Width, r.Config.Height = width, 100
		knownBoard(r, 0)
		must(t, r.act(start, r.Players["p2"], Action{Type: "resign", Round: 1}))
		if width == 100 {
			checkWinPerks(t, r, "battlefield")
		} else {
			checkWinPerks(t, r)
		}
	}
}

func TestGhostPerks(t *testing.T) {
	for _, tc := range []struct {
		action string
		want   []string
	}{
		{"idle", []string{"ghost", "superghost"}},
		{"flag", []string{"ghost"}},
		{"question", []string{"ghost"}},
		{"reveal", []string{"ghost"}},
		{"chord", []string{"ghost"}},
		{"legacy", []string{"ghost"}},
		{"resign", nil},
		{"disconnect", nil},
		{"AI", nil},
	} {
		t.Run(tc.action, func(t *testing.T) {
			r := table(t, Hardcore, 4)
			r.Mode = "quick"
			// A column of mines stops the blank chord from clearing the board.
			knownBoard(r, 0, 3, 15, 27, 39, 51, 63, 75, 87, 99, 111, 123, 135)
			r.open(60, "start")
			winner := r.Players["p1"]
			r.Players["p4"].Guest = true
			switch tc.action {
			case "idle":
				must(t, r.act(start, winner, Action{Type: "chat", RoomID: r.ID, Text: "안녕하세요"}))
				if err := r.act(start, winner, cellAction(r, "reveal", 60)); err == nil {
					t.Fatal("accepted reveal on an open cell")
				}
				must(t, r.act(start, winner, cellAction(r, "mark", 0))) // Already unmarked.
			case MarkFlag, MarkQuestion:
				mark := cellAction(r, "mark", 0)
				mark.State = tc.action
				must(t, r.act(start, winner, mark))
				if tc.action == MarkQuestion {
					mark.State = ""
					must(t, r.act(start, winner, mark))
				}
			case "reveal":
				must(t, r.act(start, winner, cellAction(r, "reveal", 1)))
			case "chord":
				must(t, r.act(start, winner, cellAction(r, "chord", 60)))
			case "AI":
				r.Players["p2"].Bot = true
				r.Players["p2"].BotLevel = 3
			}
			must(t, r.act(start, r.Players["p2"], cellAction(r, "reveal", 0)))
			must(t, r.act(start, r.Players["p3"], cellAction(r, "reveal", 3)))
			now := start.Add(r.Config.IdleAfter)
			r.advance(now) // System opening doesn't count as the survivor's action.
			data, err := json.Marshal(r)
			must(t, err)
			if tc.action == "legacy" {
				data = bytes.ReplaceAll(data, []byte(`,"NoBoardActions":true`), nil)
			}
			must(t, json.Unmarshal(data, r))
			last := r.Players["p4"]
			switch tc.action {
			case "resign":
				must(t, r.act(now, last, Action{Type: "resign", Round: r.Round}))
			case "disconnect":
				r.disconnect(now, last, false)
				r.advance(now.Add(r.Config.DisconnectGrace))
			default:
				must(t, r.act(now, last, cellAction(r, "reveal", 15)))
			}
			checkWinPerks(t, r, tc.want...)
		})
	}
}

func TestComebackAndWaitBonusSettlement(t *testing.T) {
	r := table(t, Normal, 4)
	r.Mode = "quick"
	knownBoard(r, 0)
	for i := 2; i <= 72; i++ {
		r.open(i, "start") // 71 of 143 safe cells.
	}
	p := r.Players["p1"]
	p.Score, r.Players["p3"].Score, r.Players["p4"].Score = 5, 15, 20
	// p2 moves out of last place on the action that crosses halfway.
	must(t, r.act(start.Add(time.Second), r.Players["p2"], cellAction(r, "reveal", 1)))
	flag := cellAction(r, "mark", 143)
	flag.State = MarkFlag
	must(t, r.act(start.Add(2*time.Second), p, flag))
	must(t, r.act(start.Add(31*time.Second), p, cellAction(r, "reveal", 140)))
	data, err := json.Marshal(r)
	must(t, err)
	must(t, json.Unmarshal(data, r))
	must(t, r.act(start.Add(32*time.Second), r.Players["p2"], cellAction(r, "reveal", 143)))
	checkWinPerks(t, r, "comeback", "hourglass")
	backToWaiting(t, r, r.Finished)
	readyAndStart(t, r, start.Add(33*time.Second))
	for _, peer := range r.Players {
		if peer.LastAtHalf || peer.WaitBonus || !peer.NoBoardActions {
			t.Fatal("new round inherited perk progress")
		}
	}
}

func TestHalfwayAutoOpen(t *testing.T) {
	for _, tied := range []bool{true, false} {
		r := table(t, Hardcore, 4)
		knownBoard(r, 0, 143)
		for i := 1; i <= 70; i++ {
			r.open(i, "start")
		}
		r.Players["p2"].Score, r.Players["p3"].Score = 10, 20
		guest := r.Players["p4"]
		guest.Guest, guest.Eliminated = true, "mine"
		if !tied {
			guest.Score = 30
		}
		r.advance(start.Add(r.Config.IdleAfter))
		if r.RevealedSafe != 71 || r.Players["p1"].LastAtHalf == tied {
			t.Fatalf("incorrect checkpoint at exactly half, tie with eliminated guest = %v", tied)
		}
		r.Players["p1"].Score = 15
		r.advance(start.Add(2 * r.Config.IdleAfter))
		for id, p := range r.Players {
			if p.LastAtHalf != (id == "p1" && !tied) {
				t.Fatal("later score change rewrote the checkpoint")
			}
		}
	}
}

func TestHalfwayFlood(t *testing.T) {
	r := table(t, Normal, 4)
	knownBoard(r, 0)
	r.open(80, "start")
	r.Players["p1"].Score, r.Players["p3"].Score, r.Players["p4"].Score = 5, 15, 20
	must(t, r.act(start, r.Players["p2"], cellAction(r, "chord", 80)))
	if r.Phase != PhaseEnded || !r.results()["owner-p1"].LastAtHalf {
		t.Fatal("a flood skipping over halfway missed the checkpoint")
	}
}

func TestPerfectFlagsSettlement(t *testing.T) {
	r := table(t, Normal, 4)
	r.Mode = "quick"
	mines := make([]int, 32)
	for i := range mines {
		mines[i] = i
	}
	knownBoard(r, mines...)
	for i, n := range []int{30, 29, 31, 31} {
		p := r.Players[seatIDs[i]]
		for j := range n {
			a := cellAction(r, "mark", j)
			a.State = MarkFlag
			must(t, r.act(start, p, a))
		}
		p.Marks[31], p.Marks[33] = markHit, MarkQuestion
	}
	r.Players["p3"].Marks[34] = MarkFlag
	for _, id := range []string{"p2", "p3", "p4"} {
		must(t, r.act(start, r.Players[id], Action{Type: "resign", Round: r.Round}))
	}
	for owner, match := range r.results() {
		if match.PerfectFlags != (owner == "owner-p1" || owner == "owner-p4") {
			t.Errorf("incorrect final flags for %s", owner)
		}
	}
	checkWinPerks(t, r, "scope")
}

func TestWaitBonusNeedsPaidSafeMove(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		wait       time.Duration
		want       bool
	}{
		{"too early", Normal, 30*time.Second - time.Nanosecond, false},
		{"mine", Normal, 31 * time.Second, false},
		{"no bonus", Normal, 31 * time.Second, false},
		{"hardcore", Hardcore, 31 * time.Second, false},
		{"chord", Normal, 31 * time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := table(t, tc.mode, 2)
			knownBoard(r, 0)
			r.open(80, "start")
			a := cellAction(r, "reveal", 1)
			switch tc.name {
			case "mine":
				a = cellAction(r, "reveal", 0)
			case "no bonus":
				r.Config.ScoreRate = 0
			case "chord":
				a = cellAction(r, "chord", 80)
			}
			p := r.Players["p1"]
			must(t, r.act(start.Add(tc.wait), p, a))
			if p.WaitBonus != tc.want || p.NoBoardActions {
				t.Fatalf("WaitBonus=%v, NoBoardActions=%v", p.WaitBonus, p.NoBoardActions)
			}
		})
	}
}
