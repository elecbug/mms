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
	r.ensureHost()
	// Countdown seats are provisional. Losing a human or cancelling
	// readiness returns the vacancies to the human queue immediately.
	r.CountdownUntil = time.Time{}
	r.BotInterval = 0
	for id, p := range r.Players {
		if p.Bot {
			delete(r.Players, id)
			continue
		}
		// A vote for an unranked AI game must not start a rated human
		// game if another person fills the final seat in the meantime.
		if p.BotReady {
			p.BotReady, p.Ready = false, false
			p.BotLevel = 0
		}
	}
}

func (r *Room) confirmBots(p *seat, a Action) (bool, error) {
	if r.Phase != PhaseWaiting || (r.Mode != "quick" && r.Mode != "create") ||
		p.Bot || !p.Connected || a.RoomID != r.ID || a.Phase != r.Phase || a.Round != r.Round ||
		a.BotLevel < 0 || a.BotLevel > len(BotLevels) {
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
		if other.BotReady && other.BotLevel != a.BotLevel {
			return false, rule("다른 AI 난이도가 제안됐어요. 다시 확인해 주세요.")
		}
		if other != p && !other.BotReady {
			all = false
		}
	}
	if !p.BotReady {
		p.Ready, p.BotReady, p.BotLevel = true, true, a.BotLevel
		r.Seq++
	}
	return all, nil
}

const defaultBotLevel = 2

// The level picker and shop use the same rules as match settlement.
// Mistake is the percentage chance of overlooking a deduction.
var BotLevels = [...]struct {
	PaceMs      int `json:"paceMs"`
	Mistake     int `json:"mistake"`
	FirstCoins  int `json:"firstCoins"`
	SecondCoins int `json:"secondCoins"`
}{
	{6200, 18, 1, 1},
	{5000, 12, 2, 1},
	{4100, 8, 3, 1},
	{3200, 4, 4, 2},
	{2400, 2, 5, 2},
	{1800, 1, 6, 3},
	{1300, 0, 7, 3},
	{900, 0, 8, 4},
	{550, 0, 9, 4},
	{280, 0, 10, 5},
}

func botPace(level int) time.Duration {
	return time.Duration(BotLevels[level-1].PaceMs) * time.Millisecond
}

func autoBotLevel(average float64) int {
	// Faster challenge levels are opt-in, even for high-scoring players.
	for i, score := range [...]float64{250, 1000, 2000, 5000} {
		if average < score {
			return i + 1
		}
	}
	return 5
}

func (r *Room) agreedBotLevel(tx storage.Tx) (int, error) {
	// A nonzero proposal was explicitly accepted by every human.
	for _, p := range r.Players {
		if p.BotReady && p.BotLevel != 0 {
			return p.BotLevel, nil
		}
	}
	var total float64
	var rated int
	for _, p := range r.Players {
		if p.Guest || p.Bot {
			continue
		}
		average, found, err := account.PlayerAverage(tx, p.Owner)
		if err != nil {
			return 0, err
		}
		if found {
			total += average
			rated++
		}
	}
	if rated == 0 {
		return defaultBotLevel, nil
	}
	return autoBotLevel(total / float64(rated)), nil
}

func (r *Room) startWithBots(tx storage.Tx, now time.Time) error {
	level, err := r.agreedBotLevel(tx)
	if err != nil {
		return err
	}
	r.BotInterval = botPace(level)
	// The Bot flag selects the robot cat. Player cosmetics stay empty.
	n := 0
	for _, id := range r.ids() {
		if r.Players[id] != nil {
			continue
		}
		r.Players[id] = &seat{Player: Player{
			ID: id, Name: fmt.Sprintf("AI %d", n+1), Bot: true, BotLevel: level, Connected: true, Ready: true,
		}}
		n++
	}
	r.CountdownUntil = now.Add(countdown)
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
			r.planBot(p, next)
			next = next.Add(r.BotInterval / 3)
		}
	}
}

const botBonusWait = normalBonusWindow

// Choose from the visible board first, then allow time to think before
// clicking. Persist the choice so polling or reconnecting never rerolls it.
func (r *Room) planBot(p *seat, earliest time.Time) {
	r.planBotMove(p, earliest, botMistake(p.BotLevel, randomIndex(100)))
}

func (r *Room) planBotMove(p *seat, earliest time.Time, mistake bool) {
	choices, thought, intent := r.botCandidates(p, mistake)
	p.BotTarget, p.BotSeen, p.BotIntent = 0, r.RevealedSafe, intent
	if len(choices) == 0 {
		// No timer or repeated mistake rolls while the board is unchanged.
		// The next safe reveal (including Hardcore's auto-open) wakes us.
		p.NextMove = time.Time{}
		return
	}
	p.BotTarget = choices[randomIndex(len(choices))] + 1
	p.NextMove = earliest.Add(thought)
	if intent == botGuess {
		// Stagger bets on the same bonus instead of making every bot
		// click at exactly the eight-second mark.
		bonus := r.LastAction.Add(botBonusWait + time.Duration(randomIndex(1501))*time.Millisecond)
		if p.NextMove.Before(bonus) {
			p.NextMove = bonus
		}
	}
}

// A new clue may break a stalemate. Never cash in a previously planned
// guess after someone else has collected the bonus. Leave moves already
// being worked out alone so rapid human moves cannot starve the bots.
func (r *Room) reconsiderBots(now time.Time, actor *seat) {
	if r.BotInterval == 0 {
		return
	}
	for _, id := range r.ids() {
		p := r.Players[id]
		if !p.Bot || p == actor || p.Eliminated != "" {
			continue
		}
		ready := now
		if ready.Before(p.StunnedUntil) {
			ready = p.StunnedUntil
		}
		switch {
		case p.NextMove.IsZero():
			r.planBot(p, ready.Add(r.BotInterval))
		case p.BotIntent == botGuess:
			// Same pending turn. Extra human clicks must not multiply
			// the chance of making a mistake.
			r.planBotMove(p, ready.Add(r.BotInterval), false)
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
		if p.Bot && p.Eliminated == "" && !p.NextMove.IsZero() && (next == nil || p.NextMove.Before(next.NextMove)) {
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
	i := p.BotTarget - 1
	if i < 0 || i >= len(r.Board) || p.BotIntent == "" ||
		(p.BotSeen != r.RevealedSafe && (p.BotIntent == botGuess || !r.botTargetAvailable(p, i))) {
		// Someone opened our tile or uncovered a clue proving it unsafe.
		// A replacement choice also needs a moment before the click.
		r.planBot(p, now.Add(r.BotInterval/3))
		r.Seq++
		return
	}
	if err := r.act(now, p, r.botReveal(i)); err != nil {
		r.planBot(p, now.Add(r.BotInterval))
		r.Seq++
		return
	}
	p.BotFocus = i + 1
	if r.Phase == PhasePlaying && p.Eliminated == "" {
		// Resume thinking after a stun. Do not replay missed turns in a burst.
		if now.Before(p.StunnedUntil) {
			now = p.StunnedUntil
		}
		pace := r.BotInterval * time.Duration(90+randomIndex(21)) / 100
		r.planBot(p, now.Add(pace))
	}
}
