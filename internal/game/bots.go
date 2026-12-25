package game

import (
	"fmt"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

// Consent applies only to the players and number of open seats shown
// in the confirmation dialog. Chat and ordinary ready changes are harmless.
func (r *Room) rosterChanged() {
	r.Roster++
	for _, p := range r.Players {
		// A vote for an unranked AI game must not start a rated human
		// game if another person fills the final seat in the meantime.
		if p.BotReady {
			p.BotReady, p.Ready = false, false
		}
	}
}

func (r *Room) confirmBots(p *seat, a Action) (bool, error) {
	if r.Phase != PhaseWaiting || (r.Mode != "quick" && r.Mode != "create") ||
		p.Bot || !p.Connected || a.RoomID != r.ID || a.Phase != r.Phase || a.Round != r.Round {
		return false, ErrRequest
	}
	const changed RuleError = "대기 인원이 바뀌었어요. 다시 확인해 주세요."
	if a.BotCount <= 0 || a.BotCount != r.Capacity-len(r.Players) || a.Roster != r.Roster {
		return false, changed
	}
	all := true
	for _, other := range r.Players {
		if !other.Connected {
			return false, changed
		}
		if other != p && !other.BotReady {
			all = false
		}
	}
	if !p.BotReady {
		p.Ready, p.BotReady = true, true
		r.Seq++
	}
	return all, nil
}

// Calibrate each bot from the mean of human profile averages. The curve
// keeps the first few hundred points meaningful and has a lower time bound
// even for very large boards. New players get a moderate opening pace.
func botInterval(average float64) time.Duration {
	ms := 900 + 2700*700/(700+max(0, average))
	return time.Duration(ms) * time.Millisecond
}

func (r *Room) startWithBots(tx storage.Tx, now time.Time) error {
	var total float64
	var rated int
	for _, p := range r.Players {
		if p.Guest || p.Bot {
			continue
		}
		average, found, err := account.PlayerAverage(tx, p.Owner)
		if err != nil {
			return err
		}
		if found {
			total += average
			rated++
		}
	}
	average := 350.0
	if rated > 0 {
		average = total / float64(rated)
	}
	r.BotInterval = botInterval(average)
	looks := [...]account.Avatar{
		{Fur: "silver", Head: "beanie", Hat: "mint", Glasses: "visor", Right: "pick"},
		{Fur: "ginger", Head: "cap", Hat: "blue", Glasses: "visor", Right: "shovel"},
		{Fur: "tuxedo", Head: "sprout", Hat: "lime", Glasses: "visor", Right: "flag"},
	}
	n := 0
	for _, id := range r.ids() {
		if r.Players[id] != nil {
			continue
		}
		r.Players[id] = &seat{Player: Player{
			ID: id, Name: fmt.Sprintf("AI %d", n+1), Bot: true, Connected: true, Avatar: looks[n],
		}}
		n++
	}
	r.start(now)
	return nil
}

// Persist the schedule with the board. All Cloud Run instances observe
// the same deadline and only the transaction that advances it can move.
func (r *Room) scheduleBots(now time.Time) {
	if r.BotInterval == 0 {
		return
	}
	next := now.Add(r.BotInterval)
	for _, id := range r.ids() {
		if p := r.Players[id]; p.Bot {
			p.NextMove = next
			next = next.Add(r.BotInterval / 3)
		}
	}
}

func (r *Room) nextBot() *seat {
	if r.BotInterval == 0 || r.Phase != PhasePlaying || r.PendingDisconnect != nil {
		return nil
	}
	var next *seat
	for _, id := range r.ids() {
		p := r.Players[id]
		if p.Bot && p.Eliminated == "" && (next == nil || p.NextMove.Before(next.NextMove)) {
			next = p
		}
	}
	return next
}

// Let one connected human's server wake for the bot move. Other servers
// keep a staggered fallback if the first instance drops out. The next
// committed room update replaces all of these timers.
func (r *Room) deadlineFor(viewer string) time.Time {
	next := r.deadline()
	bot := r.nextBot()
	if bot == nil {
		return next
	}
	due := bot.NextMove
	for _, id := range r.ids() {
		if id == viewer {
			break
		}
		if p := r.Players[id]; !p.Bot && p.Connected {
			due = due.Add(time.Second)
		}
	}
	if next.IsZero() || due.Before(next) {
		return due
	}
	return next
}

func (r *Room) playBot(now time.Time) {
	p := r.nextBot()
	if p == nil || now.Before(p.NextMove) {
		return
	}
	if move, ok := r.botMove(p); ok {
		if err := r.act(now, p, move); err != nil {
			return
		}
	}
	// Stagger turns by up to 10%. Schedule from now rather than replaying
	// missed moves in a burst after an instance restart.
	p.NextMove = now.Add(r.BotInterval * time.Duration(90+randomIndex(21)) / 100)
	if p.NextMove.Before(p.StunnedUntil) {
		p.NextMove = p.StunnedUntil
	}
}
