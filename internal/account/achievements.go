package account

import (
	"context"
	"errors"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

const achievementCoins = 5

var (
	ErrAchievement       = errors.New("올바른 업적을 선택해 주세요.")
	ErrAchievementLocked = errors.New("아직 달성하지 못한 업적이에요.")
)

// An achievement records the player's own progress. An administrator role or
// a gift can independently grant item access without completing the goal.
type Achievement struct {
	EarnedAt  int64 `json:"earnedAt"`
	ClaimedAt int64 `json:"claimedAt,omitempty"`
	Coins     int   `json:"coins"`
}

func (s *Stats) earn(id string, at int64) {
	if at <= 0 || s.Achievements[id].EarnedAt > 0 {
		return
	}
	if s.Achievements == nil {
		s.Achievements = make(map[string]Achievement)
	}
	s.Achievements[id] = Achievement{EarnedAt: at, Coins: achievementCoins}
	s.queuePerk(id, at)
}

func (s *Stats) releaseItem(id string, at int64) {
	if s.Inventory == nil {
		s.Inventory = make(Inventory)
	}
	// A gift may have arrived before or after the achievement. Preserve its
	// provenance, even if a timed gift becomes permanent on claim.
	item := s.Inventory[id]
	if !item.active(at) {
		item = Ownership{GrantedAt: at}
	}
	item.ExpiresAt = 0
	s.Inventory[id] = item
}

// A nil achievement map identifies a profile from before manual claims. Run
// once, before adding a win, score or coins. Empty maps are saved too, so
// crossing an old threshold later can never bypass the claim step.
func (s *Stats) migrateAchievements(now int64) {
	s.Achievements = make(map[string]Achievement)
	recognize := func(id string, eligible bool) {
		item := s.Inventory[id]
		at := s.PendingPerks[id]
		if item.Gift == "" && item.active(now) && item.ExpiresAt == 0 {
			at = item.GrantedAt
		}
		if at == 0 {
			if !eligible || item.ExpiresAt != 0 {
				return
			}
			at = now
		}
		s.Achievements[id] = Achievement{EarnedAt: at, ClaimedAt: at}
		if item.GrantedAt == 0 {
			s.releaseItem(id, at)
		}
	}
	for _, r := range rewards {
		eligible := r.reachedQuickWins(s) || r.quickWins > 0 && max(s.QuickStreak, s.BestQuickStreak) >= r.quickWins
		switch r.id {
		case coinGlasses.id:
			eligible = s.Coins != nil && *s.Coins >= coinGoal
		case laserGlasses.id:
			eligible = s.AI != nil && s.AI.soloWins() >= laserGoal
		case battlefield.id:
			eligible = s.QuickBoards["normal/mega"]
		case cosmosEffect.id:
			eligible = s.qualifiedForCosmos()
		}
		recognize(r.id, eligible)
	}
	for _, d := range decorations {
		if d.minTotal > 0 {
			recognize("decoration:"+d.id, max(s.HighestWing, s.Scores.TotalScore) >= d.minTotal)
		}
	}
}

func validAchievement(id string) bool {
	for _, r := range rewards {
		if r.id == id {
			return true
		}
	}
	for _, d := range decorations {
		if d.minTotal > 0 && id == "decoration:"+d.id {
			return true
		}
	}
	return false
}

// ClaimPerk serializes retries, purchases, gifts and game settlements on the
// same profile document. Notice acknowledgements have no role in claiming.
func (s *Service) ClaimPerk(ctx context.Context, session Session, id string) error {
	if !validAchievement(id) {
		return ErrAchievement
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		member, err := session.account(tx)
		if err != nil {
			return err
		}
		key := "mms_stats/" + member.ID
		var stats Stats
		if found, err := tx.Get(key, &stats); err != nil {
			return err
		} else if !found {
			return ErrSession
		}
		now := time.Now().UnixMilli()
		stats.backfill(now)
		a := stats.Achievements[id]
		if a.EarnedAt <= 0 {
			return ErrAchievementLocked
		}
		if a.ClaimedAt != 0 {
			return nil
		}
		stats.releaseItem(id, now)
		a.ClaimedAt = now
		a.Coins = stats.creditCoins(achievementCoins)
		stats.Achievements[id] = a
		stats.checkCoinReward(now, a.Coins)
		return tx.Put(key, stats, time.Time{})
	})
}
