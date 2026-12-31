//go:build mmsdocs

package game

import (
	"math/bits"
	"slices"
	"testing"
	"time"
)

// Enumerate the three 4×4 clue arrangements from docs/architecture/bots.md.
// These are synthetic mid-game views. No starting flood or hidden tile is
// supplied to the decision as an extra clue.
func TestDocumentedBotChoices(t *testing.T) {
	for _, example := range []struct {
		name string
		open []int
	}{
		{"subset", []int{0, 1}},
		{"overlap", []int{1, 2}},
		{"contradiction", []int{1, 3, 8}},
	} {
		t.Run(example.name, func(t *testing.T) {
			checkVisibleChoices(t, example.open)
		})
	}
}

func checkVisibleChoices(t *testing.T, open []int) {
	t.Helper()
	type observation struct {
		numbers string
		mines   int
		level   int
		mode    string
		slip    bool
	}
	type decision struct {
		candidates []int
		thought    time.Duration
		intent     botIntent
	}
	seen := make(map[observation]decision)
	r := table(t, Normal, 2)
	r.Config.Width, r.Config.Height = 4, 4
	bot := r.Players["p2"]
	bot.Bot = true
	// Check the playable edge independently of the bot's own frontier flag.
	var edge [16]bool
	var visible, positions int
	for _, i := range open {
		visible |= 1 << i
		for j := range edge {
			dx, dy := i%4-j%4, i/4-j/4
			if dx*dx+dy*dy <= 2 && i != j {
				edge[j] = true
			}
		}
	}
	for mask := 1; mask < 1<<16; mask++ {
		// Keep at least ten safe cells, as required by Config.Validate.
		count := bits.OnesCount(uint(mask))
		if mask&visible != 0 || count > 6 {
			continue
		}
		positions++
		var mines []int
		for i := range 16 {
			if mask&(1<<i) != 0 {
				mines = append(mines, i)
			}
		}
		knownBoard(r, mines...)
		var numbers []byte
		for _, i := range open {
			r.open(i, "start")
			numbers = append(numbers, byte('0'+r.Board[i].Value))
		}
		// Move another player's private mark along with the hidden layout.
		r.Players["p1"].Marks = cellMarks{mines[0]: markHit}
		for level := 1; level <= len(BotLevels); level++ {
			bot.BotLevel = level
			view, _ := r.botView(bot)
			for i, tile := range view {
				if tile.clue == botSafe && r.Board[i].Mine || tile.clue == botMine && !r.Board[i].Mine {
					t.Fatalf("level %d, mines %v, tile %d classified as %d", level, mines, i, tile.clue)
				}
			}
			for _, mode := range []string{Normal, Hardcore} {
				r.GameMode = mode
				// Exercise both branches directly, even at levels where the
				// random roll would never trigger the mistake branch in play.
				for _, slip := range []bool{false, true} {
					key := observation{string(numbers), count, level, mode, slip}
					choices, delay, intent := r.botCandidates(bot, slip)
					if prev, ok := seen[key]; ok {
						if !slices.Equal(choices, prev.candidates) || delay != prev.thought || intent != prev.intent {
							t.Fatalf("%+v changed with hidden layout %v", key, mines)
						}
					} else {
						seen[key] = decision{slices.Clone(choices), delay, intent}
					}
					if !slip && mode == Hardcore && intent == botGuess {
						t.Fatalf("%+v guessed in Hardcore", key)
					}
					for _, i := range choices {
						if !edge[i] || r.Board[i].OpenedBy != "" || view[i].clue == botMine ||
							intent == botDeduction && r.Board[i].Mine {
							t.Fatalf("%+v selected ineligible tile %d, mines %v", key, i, mines)
						}
					}
				}
			}
		}
	}
	t.Logf("%d layouts for open indices %v", positions, open)
}
