package game

import (
	"slices"
	"strings"
	"time"

	"github.com/elecbug/mms/internal/account"
)

func (r *Room) snapshot(now time.Time, viewer string) Snapshot {
	return r.visibleSnapshot(now, viewer, nil)
}

func (r *Room) visibleSnapshot(now time.Time, viewer string, cursor *boardCursor) Snapshot {
	c := r.Config
	s := Snapshot{Settings: r.Settings, RoomID: r.ID, Roster: r.Roster, Mode: r.Mode, Seq: r.Seq, Phase: r.Phase, Round: r.Round,
		Width: c.Width, Height: c.Height, MineCount: c.MineCount, SafeTotal: r.safeTotal(),
		RevealedSafe: r.RevealedSafe, ScorePool: r.pool(now), ScoreRules: r.scoring(),
		IdleMs: c.IdleAfter.Milliseconds(),
		Marks:  []PublicMark{}, Events: make([]Event, 0, len(r.Events)), Players: make([]Player, 0, len(r.Players))}
	// The committed room may be read by several connections at once. Keep
	// every mutable part of the outgoing view private to its recipient.
	if r.Result != nil {
		result := *r.Result
		result.TiedIDs = slices.Clone(result.TiedIDs)
		s.Result = &result
		s.SoloResult = r.soloResult()
	}
	if r.keepsPractice() {
		s.PracticeVersion = r.PracticeVersion
	}
	if r.Phase == PhaseWaiting {
		s.HostID, s.ReturnedBy, s.SettingsVersion = r.HostID, r.ReturnedBy, r.SettingsVersion
		if !r.CountdownUntil.IsZero() {
			s.CountdownMsLeft = max(1, min(countdown, r.CountdownUntil.Sub(now)).Milliseconds())
		}
	}
	for _, event := range r.Events {
		if event.Type != "hit" || event.PlayerID == viewer {
			s.Events = append(s.Events, event)
		}
	}
	if r.Phase == PhasePlaying && c.IdleAfter > 0 {
		s.IdleMsLeft = max(0, r.LastAction.Add(c.IdleAfter).Sub(now).Milliseconds())
	}
	if !r.Started.IsZero() {
		end := now
		if r.Phase == PhaseEnded {
			end = r.Finished
		}
		s.ElapsedMs = max(0, end.Sub(r.Started).Milliseconds())
	}
	for _, id := range r.ids() {
		if p := r.Players[id]; p != nil {
			player := p.Player
			if p.LastOpen != nil {
				last := *p.LastOpen
				player.LastOpen = &last
			}
			player.Outcome = r.outcome(id)
			// Opponents can animate this cat without receiving a tile or stun timer.
			player.MineHits = p.mineHits()
			if !p.Connected && !p.Left && p.Eliminated == "" {
				player.GraceMsLeft = max(0, p.DisconnectedAt.Add(c.DisconnectGrace).Sub(now).Milliseconds())
			}
			s.Players = append(s.Players, player)
		}
	}
	var marks map[int]string
	if p := r.Players[viewer]; p != nil {
		marks = p.Marks
		s.Chat = r.visibleChat(p, now)
		if r.Phase == PhaseWaiting && p.LastResult != nil {
			last := *p.LastResult
			s.LastResult = &last
		} else if r.Phase == PhaseEnded && p.LastResult != nil {
			s.CoinsEarned = p.LastResult.CoinsEarned
		}
		if r.Phase == PhasePlaying && p.Eliminated == "" && now.Before(p.StunnedUntil) {
			// Round up so the last fraction of a millisecond still blocks input.
			left := min(MineStun, p.StunnedUntil.Sub(now))
			s.StunMsLeft = (left + time.Millisecond - 1).Milliseconds()
		}
	}
	r.projectBoard(&s, viewer, marks, cursor)
	return s
}

// During play an opened cell cannot change owners or close. Track only
// what this connection has seen, never the hidden value of a cell.
type boardCursor struct {
	updates     BoardUpdates
	round, safe int
	cells       []byte
	final       resultBoard
}

// A watch belongs to one room and viewer. Chat and connection changes can
// update the result screen, but neither tiles nor private marks can change.
type resultBoard struct {
	round, width, height, mines, safe int
	roster                            uint64
}

const (
	coveredCell byte = iota
	visibleCell
	flaggedCell
	questionCell
)

// Encode only the cell already projected for this viewer. A triple is
// X, Y, then the owner code above the four low bits of value+1. A mine
// has value -1. JSON encodes each triple in four base64 characters.
func (s *Snapshot) appendReveal(c PublicCell) {
	if s.RevealedData == nil {
		s.Revealed = append(s.Revealed, c)
		return
	}
	const _ byte = maxSide - 1
	tag := byte(openerFor(c.OpenedBy))<<4 | byte(c.Value+1)
	s.RevealedData = append(s.RevealedData, byte(c.X), byte(c.Y), tag)
}

func (r *Room) projectBoard(s *Snapshot, viewer string, marks map[int]string, cursor *boardCursor) {
	var previous []byte
	capacity := r.RevealedSafe
	if r.Phase == PhaseEnded {
		capacity += r.Config.MineCount
	}
	if cursor != nil {
		if r.Phase == PhaseEnded && cursor.updates.Results && r.Round > 0 {
			key := resultBoard{r.Round, s.Width, s.Height, s.MineCount, r.RevealedSafe, r.Roster}
			if cursor.final == key {
				s.Delta = true
				s.Revealed = []PublicCell{}
				return
			}
			cursor.final = key
		} else {
			cursor.final = resultBoard{}
		}
		// Older clients only accept deltas on boards with at least 1,024 tiles.
		if r.Phase != PhasePlaying || (!cursor.updates.AllSizes && len(r.Board) < 1024) {
			cursor.cells = nil
		} else {
			if cursor.cells != nil && cursor.round == r.Round && len(cursor.cells) == len(r.Board) && cursor.safe <= capacity {
				s.Delta = true
				capacity -= cursor.safe
			} else {
				cursor.cells = make([]byte, len(r.Board))
			}
			cursor.round, cursor.safe = r.Round, r.RevealedSafe
			previous = cursor.cells
		}
	}
	// Keep small moves on the ordinary JSON path. Use a single allocation
	// for larger batches, including the first full view after a reconnect.
	if cursor != nil && cursor.updates.Compact && capacity >= 16 {
		s.Revealed = []PublicCell{}
		s.RevealedData = make([]byte, 0, 3*capacity)
	} else {
		s.Revealed = make([]PublicCell, 0, capacity)
	}
	w := r.Config.Width
	for i, cell := range r.Board {
		prior := coveredCell
		if previous != nil {
			prior = previous[i]
			if prior == visibleCell {
				continue
			}
		}
		var mark string
		if len(marks) != 0 {
			mark = marks[i]
		}
		if cell.IsOpen() || mark == markHit || r.Phase == PhaseEnded && cell.Mine {
			value, by := int(cell.Value), cell.OpenedBy()
			if cell.Mine {
				value = -1
			}
			if mark == markHit {
				by = viewer
			}
			s.appendReveal(PublicCell{X: i % w, Y: i / w, Value: value, OpenedBy: by})
			if previous != nil {
				previous[i] = visibleCell
			}
			if prior != coveredCell {
				s.Marks = append(s.Marks, PublicMark{X: i % w, Y: i / w})
			}
		} else if mark != "" || prior != coveredCell {
			if previous != nil {
				next := coveredCell
				switch mark {
				case MarkFlag:
					next = flaggedCell
				case MarkQuestion:
					next = questionCell
				}
				if prior == next {
					continue
				}
				previous[i] = next
			}
			s.Marks = append(s.Marks, PublicMark{X: i % w, Y: i / w, State: mark})
		}
	}
}

func (r *Room) results() map[string]account.Match {
	if r.Mode == "practice" || r.Result.Reason == "abandoned" {
		return nil
	}
	// Guests and eliminated seats still count when comparing mine hits.
	// Compute the hit totals before filtering out guests and bots.
	bots, level := 0, 0
	hits := make(map[string]int, len(r.Players))
	for id, p := range r.Players {
		hits[id] = p.mineHits()
		if p.Bot {
			bots++
			level = p.BotLevel
		}
	}
	compareHits := bots == 0 && r.GameMode == Normal && (r.Mode == "quick" || r.Mode == "create")
	out := make(map[string]account.Match, r.Capacity)
	for id, p := range r.Players {
		if p.Guest || p.Bot {
			continue
		}
		m := account.Match{GameMode: r.GameMode, Capacity: r.Capacity, Level: r.Level, RoomType: r.Mode,
			BotCount: bots, BotLevel: level,
			LastAtHalf: p.LastAtHalf, NoBoardActions: p.NoBoardActions, WaitBonus: p.WaitBonus,
			Board100x100: r.Config.Width == 100 && r.Config.Height == 100,
			PerfectFlags: r.perfectFlags(p),
			CoinsEarned:  r.matchCoins(id, bots, level),
			Play:         &account.Play{OpenedSafe: p.OpenedSafe, MineHits: hits[id], DurationMs: max(0, r.Finished.Sub(r.Started).Milliseconds())},
			At:           r.Finished.UnixMilli(),
			Score:        p.Score, Reason: r.Result.Reason, Outcome: r.outcome(id)}
		if p.Eliminated != "" {
			m.Reason = p.Eliminated
		} else if m.Reason == "draw" && m.Outcome == "loss" {
			m.Reason = "score"
		} else if r.Capacity > 2 && m.Reason != "score" && m.Reason != "draw" {
			m.Reason = "survival"
		}
		var opponents []string
		maxOtherHits, minedRivals := 0, 0
		for _, other := range r.ids() {
			if other != id {
				peer := r.Players[other]
				if peer.Eliminated == "mine" {
					minedRivals++
				}
				maxOtherHits = max(maxOtherHits, hits[other])
				opponents = append(opponents, peer.Name)
				if r.Capacity == 2 {
					m.OtherScore = peer.Score
				}
			}
		}
		m.MostMineHits = compareHits && hits[id] > maxOtherHits
		m.AllRivalsMined = r.GameMode == Hardcore && r.Capacity == 4 && minedRivals == 3
		m.Opponent = strings.Join(opponents, ", ")
		out[p.Owner] = m
	}
	return out
}

func (r *Room) perfectFlags(p *seat) bool {
	const required = 30
	if len(p.Marks) < required {
		return false
	}
	flags := 0
	for i, mark := range p.Marks {
		if mark != MarkFlag {
			continue
		}
		if i < 0 || i >= len(r.Board) || !r.Board[i].Mine {
			return false
		}
		flags++
	}
	return flags >= required
}

// Count only this player's confirmed hits, not flags or exposed mines on
// another player's board. No coordinates are retained in match history.
func (p *seat) mineHits() int {
	if p.Eliminated == "mine" {
		return 1
	}
	hits := 0
	for _, mark := range p.Marks {
		if mark == markHit {
			hits++
		}
	}
	return hits
}
