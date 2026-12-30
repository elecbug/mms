package game

import (
	"math"
	"time"
)

// ScoreRules is shared by the game, live bonus display and rules dialog.
// A zero limit leaves the time pool governed by the Hardcore idle timer.
type ScoreRules struct {
	ActionPoints float64 `json:"actionPoints,omitempty"`
	CellBonus    float64 `json:"cellBonus"`
	ScoreRate    float64 `json:"scoreRate"`
	ScoreLimit   float64 `json:"scoreLimit,omitempty"`
}

const normalBonusWindow = 8 * time.Second

func (c Config) NormalScoring() ScoreRules {
	// One successful move is worth a full second at the configured rate.
	// Waiting can add at most 40%, less than the 50% full combo boost.
	rate := c.ScoreRate / 20
	return ScoreRules{ActionPoints: c.ScoreRate, CellBonus: c.CellBonus,
		ScoreRate: rate, ScoreLimit: rate * normalBonusWindow.Seconds()}
}

func (r *Room) scoring() ScoreRules {
	if r.ActionScoring {
		return r.Config.NormalScoring()
	}
	return ScoreRules{ScoreRate: r.Config.ScoreRate, CellBonus: r.Config.CellBonus}
}

func (r *Room) pool(now time.Time) float64 {
	if r.Phase != PhasePlaying {
		return 0
	}
	rules := r.scoring()
	elapsed := max(0, now.Sub(r.LastAction))
	if r.Config.IdleAfter > 0 {
		elapsed = min(elapsed, r.Config.IdleAfter)
	}
	bonus := elapsed.Seconds() * rules.ScoreRate
	if rules.ScoreLimit > 0 {
		return min(bonus, rules.ScoreLimit)
	}
	return bonus
}

// Called only after a successful reveal or chord, once per move regardless
// of the size of a flood. Bots use the same scoring path as human players.
func (r *Room) awardOpen(now time.Time, p *seat, opened int) float64 {
	rules := r.scoring()
	base := float64(opened) * rules.CellBonus
	bonus := r.pool(now)
	factor := comboMultiplier(p.Combo)
	if r.ActionScoring {
		base += rules.ActionPoints * factor
	} else {
		bonus *= factor
	}
	gain := math.Round(10*(base+bonus)) / 10
	// The hourglass counts real time since the last safe move even after
	// the bonus stops growing. A combo alone must not qualify.
	if r.GameMode == Normal && now.Sub(r.LastAction) >= 30*time.Second && gain > math.Round(10*base)/10 {
		p.WaitBonus = true
	}
	p.Score = math.Round(10*(p.Score+gain)) / 10
	return gain
}
