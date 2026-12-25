package game

// botMove chooses a reveal; the usual action handler still applies scores,
// mine hits and stuns. A bot never writes flags or changes another seat's view.
func (r *Room) botMove(p *seat) (Action, bool) {
	if r.Phase != PhasePlaying || !p.Connected || p.Eliminated != "" {
		return Action{}, false
	}
	choices := r.botChoices(p)
	if len(choices) == 0 {
		return Action{}, false
	}
	i := choices[randomIndex(len(choices))]
	x, y := i%r.Config.Width, i/r.Config.Width
	return Action{Type: "reveal", RoomID: r.ID, Phase: r.Phase, Round: r.Round, X: &x, Y: &y}, true
}

func (r *Room) botChoices(p *seat) []int {
	const hidden, mine = -2, -1
	type tile struct {
		clue int8
		risk float32
	}
	// Project only exposed cells and this seat's private hits. No hidden
	// values, other players' flags or server-only mine positions enter play.
	view := make([]tile, len(r.Board))
	for i := range view {
		switch {
		case p.Marks[i] == markHit:
			view[i].clue = mine
		case r.Board[i].OpenedBy == "":
			view[i] = tile{clue: hidden, risk: 1}
		case r.Board[i].Mine:
			view[i].clue = mine
		default:
			view[i].clue = int8(r.Board[i].Value)
		}
	}

	// If the clue accounts for every covered or exploded neighbor, all
	// those tiles are mines. Counting both makes this pass order independent.
	for i, cell := range view {
		if cell.clue <= 0 {
			continue
		}
		covered := 0
		r.neighbors(i, func(j int) {
			if view[j].clue < 0 {
				covered++
			}
		})
		if covered == int(cell.clue) {
			r.neighbors(i, func(j int) {
				if view[j].clue == hidden {
					view[j].clue = mine
				}
			})
		}
	}

	// A satisfied clue proves all its remaining neighbors safe. Otherwise
	// use the lowest local mine fraction as a heuristic when forced to guess.
	remaining, unknown := r.Config.MineCount, 0
	for i, cell := range view {
		switch cell.clue {
		case hidden:
			unknown++
			continue
		case mine:
			remaining--
			continue
		}
		left, covered := int(cell.clue), 0
		r.neighbors(i, func(j int) {
			switch view[j].clue {
			case mine:
				left--
			case hidden:
				covered++
			}
		})
		if covered > 0 {
			risk := float32(left) / float32(covered)
			r.neighbors(i, func(j int) {
				view[j].risk = min(view[j].risk, risk)
			})
		}
	}
	if unknown <= remaining {
		return nil
	}

	// Use the public mine count for tiles with no adjacent clues.
	base := float32(remaining) / float32(unknown)
	best := float32(1)
	var choices []int
	for i, cell := range view {
		if cell.clue != hidden || p.Marks[i] == MarkFlag {
			continue
		}
		risk := cell.risk
		if risk == 1 {
			risk = base
		}
		if risk < best {
			best = risk
			choices = choices[:0]
		}
		if risk == best {
			choices = append(choices, i)
		}
	}
	return choices
}
