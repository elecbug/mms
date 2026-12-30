package game

import (
	"testing"
	"time"
)

func TestMatchCoinsByScore(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scores []float64
		want   []int
	}{
		{"duel", []float64{2, 3}, []int{0, 6}},
		{"duel draw", []float64{5, 5}, []int{0, 0}},
		{"three players", []float64{0, 2, 3}, []int{0, 0, 6}},
		{"three players draw", []float64{3, 2, 3}, []int{0, 0, 0}},
		{"four players", []float64{1, 2, 3, 4}, []int{0, 0, 3, 6}},
		{"negative scores", []float64{-2, -3, -2.1, -4}, []int{6, 0, 3, 0}},
		{"shared first", []float64{4, 3, 4, 1}, []int{3, 0, 3, 0}},
		{"shared second", []float64{4, 3, 3, 1}, []int{6, 0, 0, 0}},
		{"three leaders", []float64{4, 4, 4, 1}, []int{0, 0, 0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := table(t, Normal, len(tc.scores))
			for i, id := range r.ids() {
				r.Players[id].Score = tc.scores[i]
			}
			r.finishByScore(start, "score", "")
			results := r.results()
			for i, id := range r.ids() {
				if got := results[r.Players[id].Owner].CoinsEarned; got != tc.want[i] {
					t.Errorf("%s received %d coins, want %d", id, got, tc.want[i])
				}
			}
		})
	}
}

func TestMatchCoinsWithAIAndGuests(t *testing.T) {
	for i, second := range []int{1, 1, 1, 2, 2, 2, 2, 2, 2, 2} {
		level := i + 1
		r := table(t, Hardcore, 4)
		p := r.Players
		p["p1"].Score, p["p2"].Score = 40, 30
		p["p3"].Bot, p["p3"].BotLevel, p["p3"].Eliminated = true, level, "mine"
		p["p4"].Guest = true
		r.finishByScore(start, "score", "")
		results := r.results()
		if len(results) != 2 || results["owner-p1"].CoinsEarned != min(level, 5) || results["owner-p2"].CoinsEarned != second {
			t.Errorf("level %d, including an eliminated bot: %+v", level, results)
		}
	}
	r := table(t, Normal, 4)
	r.Players["p1"].Bot, r.Players["p1"].BotLevel, r.Players["p1"].Score = true, 5, 50
	r.Players["p2"].Guest, r.Players["p2"].Score = true, 40
	r.Players["p3"].Score = 30
	r.finishByScore(start, "score", "")
	for id, m := range r.results() {
		if m.CoinsEarned != 0 {
			t.Fatalf("%s was promoted past a bot or guest", id)
		}
	}
}

func TestMatchCoinsByElimination(t *testing.T) {
	for _, reason := range []string{"mine", "resign", "disconnect"} {
		r := table(t, Hardcore, 4)
		r.Players["p1"].Score = 500
		r.eliminate(start, r.Players["p1"], "mine", "")
		r.eliminate(start, r.Players["p2"], "mine", "")
		r.eliminate(start, r.Players["p3"], reason, "")
		results := r.results()
		second := 0
		if reason == "mine" {
			second = 3
		}
		if results["owner-p1"].CoinsEarned != 0 || results["owner-p2"].CoinsEarned != 0 ||
			results["owner-p3"].CoinsEarned != second || results["owner-p4"].CoinsEarned != 6 {
			t.Errorf("last elimination by %s: %+v", reason, results)
		}
	}
}

func TestNoMatchCoinsWithoutSettledCompetition(t *testing.T) {
	r := table(t, Normal, 2)
	r.finish(start, Result{Reason: "abandoned"})
	if len(r.results()) != 0 {
		t.Fatal("abandoned game produced a reward")
	}
	r = newRoom("ABC123", "practice", Settings{Normal, 1, "easy"}, DefaultConfig())
	r.Players["p1"] = &seat{Player: Player{ID: "p1"}, Owner: "member"}
	r.finish(start, Result{WinnerID: "p1", Reason: "clear"})
	if len(r.results()) != 0 {
		t.Fatal("practice produced a reward")
	}
	// Reading a completed room from before coin rewards cannot mint coins.
	r = table(t, Normal, 2)
	r.finish(start, Result{WinnerID: "p1", Reason: "resign"})
	if r.snapshot(start.Add(time.Second), "p1").CoinsEarned != 0 {
		t.Fatal("reported coins without a transaction")
	}
}
