package game

import (
	"slices"
	"time"
)

// A mistake means overlooking a deduction and trying an uncertain tile
// on the frontier. It never means inspecting a tile to force a mine hit.
func botMistake(level, roll int) bool {
	return level > 0 && level <= len(BotLevels) && roll < BotLevels[level-1].Mistake
}

// The normal reveal handler applies scoring, penalties and stuns.
func (r *Room) botReveal(i int) Action {
	x, y := i%r.Config.Width, i/r.Config.Width
	return Action{Type: "reveal", RoomID: r.ID, Phase: r.Phase, Round: r.Round, X: &x, Y: &y}
}

const (
	botMine    = -1
	botUnknown = -2
	botSafe    = -3
)

type botTile struct {
	clue     int8 // Negative values are private pencil marks, never board values.
	votes    int8
	risk     float32
	frontier bool // Touches an open tile, including diagonally.
}

// Each visible clue says exactly how many mines are left in a set of
// at most eight neighbors. Keep the scratch work off the shared board.
type botClue struct {
	tiles   [8]int
	n, left int
}

func (r *Room) botClue(view []botTile, i int) botClue {
	c := botClue{left: int(view[i].clue)}
	r.neighbors(i, func(j int) {
		switch view[j].clue {
		case botMine:
			c.left--
		case botUnknown:
			c.tiles[c.n] = j
			c.n++
		}
	})
	return c
}

func (c botClue) mark(view []botTile, value int8) {
	for _, j := range c.tiles[:c.n] {
		view[j].clue = value
	}
}

func (c botClue) outside(other botClue) botClue {
	var diff botClue
	for _, i := range c.tiles[:c.n] {
		if !slices.Contains(other.tiles[:other.n], i) {
			diff.tiles[diff.n] = i
			diff.n++
		}
	}
	return diff
}

// When the mine count difference equals the number of squares exclusive
// to the larger count, every one of those squares must be a mine. For
// example, two mines in {A,B,C} and one in {B,C,D} force A mined, D safe.
func (a botClue) compare(b botClue, view []botTile, level int) bool {
	onlyA, onlyB := a.outside(b), b.outside(a)
	if onlyA.n == a.n || onlyA.n+onlyB.n == 0 {
		return false
	}
	// Level 4 understands subsets. Level 5 can also use partial overlaps.
	if level == 4 && onlyA.n > 0 && onlyB.n > 0 {
		return false
	}
	switch {
	case a.left-b.left == onlyA.n:
		onlyA.mark(view, botMine)
		onlyB.mark(view, botSafe)
	case b.left-a.left == onlyB.n:
		onlyB.mark(view, botMine)
		onlyA.mark(view, botSafe)
	default:
		return false
	}
	return true
}

func (r *Room) compareBotClues(view []botTile, level int) bool {
	changed := false
	w := r.Config.Width
	for i, tile := range view {
		if tile.clue <= 0 {
			continue
		}
		a := r.botClue(view, i)
		if a.n < 2 {
			continue
		}
		// Only clues within two cells can share a neighbor. Compare
		// each pair once even on a fully populated 100 by 100 board.
		for y := i / w; y <= min(i/w+2, r.Config.Height-1); y++ {
			for x := max(0, i%w-2); x <= min(w-1, i%w+2); x++ {
				j := y*w + x
				if j <= i || view[j].clue <= 0 {
					continue
				}
				if b := r.botClue(view, j); b.n >= 2 && a.compare(b, view, level) {
					changed = true
					a = r.botClue(view, i)
				}
			}
		}
	}
	return changed
}

func (r *Room) markBotMines(view []botTile) {
	for i, tile := range view {
		if tile.clue > 0 {
			c := r.botClue(view, i)
			if c.n == c.left {
				c.mark(view, botMine)
			}
		}
	}
}

func (r *Room) deduceBotTiles(view []botTile, level int) time.Duration {
	// Count obvious mines first so every satisfied number can make use
	// of them. Stop at a playable deduction instead of solving the board.
	for pass := 0; ; pass++ {
		r.markBotMines(view)
		safe := false
		for i, tile := range view {
			if tile.clue >= 0 {
				c := r.botClue(view, i)
				if c.left == 0 && c.n > 0 {
					safe = true
					c.mark(view, botSafe)
				}
			}
			safe = safe || view[i].clue == botSafe
		}
		if safe {
			// Even a slip should not select a square now known to be mined.
			r.markBotMines(view)
		}
		// Allow one comparison pass at level 4 and a second at level 5.
		if safe || pass >= level-3 || !r.compareBotClues(view, level) {
			return time.Duration(pass) * 700 * time.Millisecond
		}
	}
}

func (r *Room) botView(p *seat) ([]botTile, time.Duration) {
	level := p.BotLevel
	if level < 1 || level > len(BotLevels) {
		level = defaultBotLevel
	}
	// The only board inputs are public numbers and this player's own hits.
	view := make([]botTile, len(r.Board))
	for i := range view {
		switch {
		case p.Marks[i] == markHit:
			view[i].clue = botMine
		case r.Board[i].OpenedBy == "":
			view[i].clue = botUnknown
		default:
			view[i].clue = int8(r.Board[i].Value)
			r.neighbors(i, func(j int) { view[j].frontier = true })
		}
	}
	thought := r.deduceBotTiles(view, level)
	remaining, unknown := r.Config.MineCount, 0
	for i, tile := range view {
		switch tile.clue {
		case botMine:
			remaining--
		case botUnknown:
			unknown++
		case botSafe:
			continue
		default:
			c := r.botClue(view, i)
			for _, j := range c.tiles[:c.n] {
				cell := &view[j]
				risk := float32(c.left) / float32(c.n)
				// Level 2 trusts the most promising clue. Stronger
				// players weigh all clues touching a candidate.
				if level == 2 {
					if cell.votes == 0 || risk < cell.risk {
						cell.risk = risk
					}
				} else {
					cell.risk += risk
				}
				cell.votes++
			}
		}
	}

	for i := range view {
		tile := &view[i]
		if tile.clue != botUnknown {
			continue
		}
		switch {
		case remaining == 0:
			tile.clue = botSafe
		case remaining == unknown:
			tile.clue = botMine
		case tile.votes == 0:
			continue // No local clues. Never offer this tile as a guess.
		case level == 1:
			tile.risk = 0.5 // No estimate beyond counting obvious clues.
		case level >= 3:
			tile.risk /= float32(tile.votes)
		}
	}
	return view, thought
}

// Another player may have exposed a new clue while the bot was thinking.
func (r *Room) botTargetAvailable(p *seat, i int) bool {
	if i < 0 || i >= len(r.Board) || r.Board[i].OpenedBy != "" || p.Marks[i] == MarkFlag {
		return false
	}
	view, _ := r.botView(p)
	return view[i].frontier && view[i].clue != botMine
}

type botIntent string

const (
	botDeduction botIntent = "safe"
	botGuess     botIntent = "guess"
	botSlip      botIntent = "mistake"
)

// An ordinary guess is a last resort in Normal. An independent slip
// can override a safe choice or break a stalemate in either mode.
func (r *Room) botCandidates(p *seat, mistake bool) ([]int, time.Duration, botIntent) {
	if r.Phase != PhasePlaying || !p.Connected || p.Eliminated != "" {
		return nil, 0, ""
	}
	view, thought := r.botView(p)
	best, nearest := float32(2), 0
	var choices []int
	for i, tile := range view {
		if !tile.frontier || p.Marks[i] == MarkFlag || tile.clue != botSafe && tile.clue != botUnknown {
			continue
		}
		risk := tile.risk
		if tile.clue == botUnknown {
			if tile.votes == 0 || r.GameMode == Hardcore && !mistake {
				continue
			}
			if mistake {
				risk = -1
			}
		}
		// Continue working the same patch when moves are equally good.
		distance := 0
		if last := p.BotFocus - 1; last >= 0 && last < len(view) {
			w := r.Config.Width
			dx, dy := i%w-last%w, i/w-last/w
			distance = dx*dx + dy*dy
		}
		if risk < best || risk == best && distance < nearest {
			best, nearest = risk, distance
			choices = choices[:0]
		}
		if risk == best && distance == nearest {
			choices = append(choices, i)
		}
	}
	switch {
	case len(choices) == 0:
		return nil, 0, ""
	case best < 0:
		// An impulsive move can beat the default eight-second auto-open
		// even at the slowest level.
		return choices, time.Second, botSlip
	case best > 0:
		return choices, 2 * time.Second, botGuess
	default:
		return choices, thought, botDeduction
	}
}
