package game

import (
	"encoding/json"
	"testing"
	"time"
)

func TestNormalFastOpensAgainstDelayedMove(t *testing.T) {
	for _, tc := range []struct {
		name       string
		bot, old   bool
		fast, slow float64
		winner     string
	}{
		{"saved legacy round", true, true, 9.6, 81, "p2"},
		{"against AI", true, false, 36.3, 15, "p1"},
		{"against human", false, false, 36.3, 15, "p1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := table(t, Normal, 2)
			knownBoard(r, 0, 143)
			// Leave four numbered cells. Each action opens exactly one.
			for i, cell := range r.Board {
				if !cell.Mine && i != 1 && i != 12 && i != 13 && i != 142 {
					r.open(i, "start")
				}
			}
			if tc.old {
				r.ActionScoring = false // omitted from rooms saved before the change
			}
			for n, i := range []int{1, 12, 13} {
				now := start.Add(time.Duration(n+1) * 200 * time.Millisecond)
				must(t, r.act(now, r.Players["p1"], cellAction(r, "reveal", i)))
			}
			due := r.LastAction.Add(8 * time.Second)
			if tc.bot {
				bot := r.Players["p2"]
				bot.Bot, bot.BotLevel, r.BotInterval = true, 3, botPace(3)
				bot.BotTarget, bot.BotSeen, bot.BotIntent, bot.NextMove = 142+1, r.RevealedSafe, botGuess, due
			}
			// Resume from storage for the final move, including the AI timer.
			data, err := json.Marshal(r)
			must(t, err)
			var resumed Room
			must(t, json.Unmarshal(data, &resumed))
			if tc.bot {
				resumed.advance(due)
			} else {
				must(t, resumed.act(due, resumed.Players["p2"], cellAction(&resumed, "reveal", 142)))
			}
			fast, slow := resumed.Players["p1"].Score, resumed.Players["p2"].Score
			if fast != tc.fast || slow != tc.slow || resumed.Result == nil || resumed.Result.WinnerID != tc.winner {
				t.Fatalf("fast %.1f, slow %.1f, result %+v", fast, slow, resumed.Result)
			}
			resumed.start(due.Add(time.Minute))
			if !resumed.ActionScoring {
				t.Fatal("next round did not switch to action scoring")
			}
		})
	}
}

func TestNormalComboDoesNotMultiplyWaiting(t *testing.T) {
	r := table(t, Normal, 2)
	knownBoard(r, 0, 5, 143)
	p := r.Players["p1"]
	for _, i := range []int{1, 12, 13, 4, 6} {
		must(t, r.act(start, p, cellAction(r, "reveal", i)))
	}
	if p.Score != 11+12+13+14+15 {
		t.Fatalf("unexpected combo progression: %.1f", p.Score)
	}
	must(t, r.act(start, p, cellAction(r, "reveal", 130)))
	if p.Score != 65+16 {
		t.Fatalf("instant full combo should beat a delayed first move: %.1f", p.Score)
	}
	s := r.snapshot(start.Add(7500*time.Millisecond), p.ID)
	if s.ActionPoints != 10 || s.CellBonus != 1 || s.ScoreRate != .5 || s.ScoreLimit != 4 || s.ScorePool != 3.75 {
		t.Fatalf("incorrect live rules %+v or pool %v", s.ScoreRules, s.ScorePool)
	}
	must(t, r.act(start.Add(time.Minute), p, cellAction(r, "reveal", 131)))
	if p.Score != 81+15+1+4 || !p.WaitBonus {
		t.Fatalf("full combo with a capped wait: %.1f, hourglass %v", p.Score, p.WaitBonus)
	}
}
