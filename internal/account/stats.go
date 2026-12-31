package account

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

type Match struct {
	Level       string  `json:"level,omitempty"`
	RoomType    string  `json:"roomType,omitempty"`
	Play        *Play   `json:"play,omitempty"`
	GameMode    string  `json:"gameMode,omitempty"`
	Capacity    int     `json:"capacity,omitempty"`
	BotCount    int     `json:"botCount,omitempty"`
	BotLevel    int     `json:"botLevel,omitempty"`
	CoinsEarned int     `json:"coinsEarned,omitempty"`
	At          int64   `json:"at"`
	Opponent    string  `json:"opponent"`
	Score       float64 `json:"score"`
	OtherScore  float64 `json:"otherScore"`
	Outcome     string  `json:"outcome"`
	Reason      string  `json:"reason"`

	// Sole highest positive count in a qualifying match, including guest seats.
	MostMineHits bool `json:"-"`

	// Server-only round facts for secret perks. Never expose them in history.
	LastAtHalf     bool `json:"-"`
	AllRivalsMined bool `json:"-"`
	NoBoardActions bool `json:"-"`
	PerfectFlags   bool `json:"-"`
	WaitBonus      bool `json:"-"`
	Board100x100   bool `json:"-"`
}

// Play is absent for matches saved before move and timing statistics.
type Play struct {
	OpenedSafe int   `json:"openedSafe"`
	MineHits   int   `json:"mineHits"`
	DurationMs int64 `json:"durationMs"`
}

// Each score belongs to exactly one entry per dimension. The keys are the
// server's finite game settings, never room codes or opponent names.
type ScoreSummary struct {
	Games        int     `json:"games"`
	Wins         int     `json:"wins"`
	Losses       int     `json:"losses"`
	Draws        int     `json:"draws"`
	TotalScore   float64 `json:"totalScore"`
	AverageScore float64 `json:"averageScore"`
	BestScore    float64 `json:"bestScore"`
	LowestScore  float64 `json:"lowestScore"`
}

func (s *ScoreSummary) add(m Match) {
	if s.Games == 0 || m.Score > s.BestScore {
		s.BestScore = m.Score
	}
	if s.Games == 0 || m.Score < s.LowestScore {
		s.LowestScore = m.Score
	}
	s.Games++
	switch m.Outcome {
	case "win":
		s.Wins++
	case "loss":
		s.Losses++
	case "draw":
		s.Draws++
	}
	// Scores are awarded in tenths. Never add rounded averages together.
	tenths := math.Round(s.TotalScore*10) + math.Round(m.Score*10)
	s.TotalScore = tenths / 10
	s.AverageScore = math.Round(tenths/float64(s.Games)) / 10
}

type breakdown map[string]ScoreSummary

func (b *breakdown) add(key string, m Match) {
	if *b == nil {
		*b = make(breakdown)
	}
	if key == "" {
		key = "unknown"
	}
	row := (*b)[key]
	row.add(m)
	(*b)[key] = row
}

type Stats struct {
	Coins           *int                   `json:"coins,omitempty"` // Absent on legacy profiles. Zero is a spent balance.
	QuickStreak     int                    `json:"quickStreak"`
	BestQuickStreak int                    `json:"bestQuickStreak"`
	Inventory       Inventory              `json:"inventory,omitempty"`
	Wardrobe        Wardrobe               `json:"wardrobe,omitempty"`
	Achievements    map[string]Achievement `json:"achievements,omitzero"`
	PendingPerks    map[string]int64       `json:"pendingPerks,omitempty"`
	QuickBoards     map[string]bool        `json:"quickBoards,omitzero"`  // Server-only. Nil until quick wins by board are migrated.
	HighestWing     float64                `json:"highestWing,omitempty"` // Legacy score tier, used only during migration.

	// Only these human match summaries count toward rewards and AI pacing.
	Scores     ScoreSummary `json:"scores"`
	ByRoomType breakdown    `json:"byRoomType,omitempty"`
	matchDetails

	Wins      int      `json:"wins"`
	Losses    int      `json:"losses"`
	Draws     int      `json:"draws"`
	BestScore float64  `json:"bestScore"`
	Recent    []Match  `json:"recent"`
	AI        *AIStats `json:"ai,omitempty"`
}

// AIStats keeps a separate history even for quick matches with one AI seat.
type AIStats struct {
	Scores     ScoreSummary `json:"scores"`
	ByRoomType breakdown    `json:"byRoomType,omitempty"`
	ByBotLevel breakdown    `json:"byBotLevel,omitempty"`
	matchDetails
	Recent   []Match `json:"recent"`
	SoloWins *int    `json:"soloWins,omitempty"` // Server-only. Nil until the first migration.
}

// Embedding keeps the original JSON keys on existing profiles.
type matchDetails struct {
	ByGameMode breakdown `json:"byGameMode,omitempty"`
	ByCapacity breakdown `json:"byCapacity,omitempty"`
	ByLevel    breakdown `json:"byLevel,omitempty"`
	ByOutcome  breakdown `json:"byOutcome,omitempty"`
	BySetup    breakdown `json:"bySetup,omitempty"`
	PlayGames  int       `json:"playGames"`
	PlayTotals Play      `json:"playTotals"`
}

func (s *matchDetails) add(m Match) {
	capacity := strconv.Itoa(m.Capacity)
	// One row per matchmaking configuration, independent of how the player joined.
	setup := ""
	if m.Level != "" && m.isMultiplayer() {
		setup = m.GameMode + "/" + capacity + "/" + m.Level
	}
	s.ByGameMode.add(m.GameMode, m)
	s.ByCapacity.add(capacity, m)
	s.ByLevel.add(m.Level, m)
	s.ByOutcome.add(m.Outcome, m)
	s.BySetup.add(setup, m)
	if m.Play != nil {
		s.PlayGames++
		s.PlayTotals.OpenedSafe += m.Play.OpenedSafe
		s.PlayTotals.MineHits += m.Play.MineHits
		s.PlayTotals.DurationMs += m.Play.DurationMs
	}
}

func (s *Stats) addScore(m Match) {
	s.Scores.add(m)
	s.ByRoomType.add(m.RoomType, m)
	s.matchDetails.add(m)
}

func recentWith(recent []Match, m Match) []Match {
	return append([]Match{m}, recent[:min(len(recent), 9)]...)
}

func (m Match) isMultiplayer() bool {
	return (m.GameMode == "normal" || m.GameMode == "hardcore") && (m.RoomType == "quick" || m.RoomType == "create")
}

func (m Match) beatThreeBots() bool {
	return m.isMultiplayer() && m.Outcome == "win" && m.Capacity == 4 && m.BotCount == 3
}

func (m Match) isSoloWin() bool {
	return m.BotLevel >= 6 && m.beatThreeBots()
}

// Keep all progress earned under the level 5 rule. Only profiles predating
// the counter need to recover those wins from their remaining match history.
func (s *AIStats) soloWins() int {
	if s.SoloWins != nil {
		return *s.SoloWins
	}
	wins := 0
	for _, m := range s.Recent {
		if m.BotLevel == 5 && m.beatThreeBots() {
			wins++
		}
	}
	return wins
}

func (s *AIStats) add(m Match) {
	wins := s.soloWins()
	if m.isSoloWin() {
		wins++
	}
	s.SoloWins = &wins
	s.Scores.add(m)
	s.ByRoomType.add(m.RoomType, m)
	s.ByBotLevel.add(strconv.Itoa(m.BotLevel), m)
	s.matchDetails.add(m)
	s.Recent = recentWith(s.Recent, m)
}

// Restore historical summaries before checking legacy achievement evidence.
func (s *Stats) backfill(now int64) {
	if owned := s.Inventory[cosmosEffect.id]; owned.Gift != "" {
		owned.Gift = canonicalGift(owned.Gift)
		s.Inventory[cosmosEffect.id] = owned
	}
	s.backfillQuickBoards()
	s.backfillScores()
	if s.Achievements == nil {
		s.migrateAchievements(now)
	}
}

// Old profiles kept lifetime outcomes and the high score, but only the last
// ten actual scores. Reuse those once, preserving the original lifetime data.
func (s *Stats) backfillScores() {
	if s.Scores.Games != 0 {
		return
	}
	for i := range s.Recent {
		m := &s.Recent[i]
		// The first version supported only two-player hardcore matches.
		if m.GameMode == "" {
			m.GameMode = "hardcore"
		}
		if m.Capacity == 0 {
			m.Capacity = 2
		}
		s.addScore(*m)
	}
}

// PlayerAverage gives a match one sample per player, regardless of how
// many games they have played. Older profiles use the same backfill as
// the profile screen. No history is distinct from a real zero score.
func PlayerAverage(tx storage.Tx, id string) (float64, bool, error) {
	var stats Stats
	if _, err := tx.Get("mms_stats/"+id, &stats); err != nil {
		return 0, false, err
	}
	stats.backfillScores()
	return stats.Scores.AverageScore, stats.Scores.Games > 0, nil
}

// MemberProfile batches the profile with the current device and owner.
// Never migrate or expose a predicted record before checking all paths.
func (s *Service) MemberProfile(ctx context.Context, token string) (Session, Stats, error) {
	var stats *Stats
	session, err := s.lobbyAccess(ctx, token, func(paths sessionPaths, read map[string]any) {
		stats = nil // A retry must not inherit fields from the discarded profile.
		if paths.stats != "" {
			read[paths.stats] = &stats
		}
	})
	if err != nil {
		return Session{}, Stats{}, err
	}
	if session.Guest || stats == nil {
		return Session{}, Stats{}, ErrSession
	}
	result, err := s.prepareStats(ctx, session, *stats)
	return session, result, err
}

func (s *Service) Stats(ctx context.Context, session Session) (Stats, error) {
	var stats Stats
	if session.Guest {
		return stats, nil
	}
	key := "mms_stats/" + session.ID
	if found, err := s.db.Get(ctx, key, &stats); err != nil {
		return Stats{}, err
	} else if !found {
		return Stats{}, ErrSession
	}
	return s.prepareStats(ctx, session, stats)
}

func (s *Service) prepareStats(ctx context.Context, session Session, stats Stats) (Stats, error) {
	if stats.Coins == nil || stats.Achievements == nil {
		// Save migrated grants and their original timestamps once. Re-read in
		// the transaction so concurrent claims and games cannot be overwritten.
		if err := s.db.Run(ctx, func(tx storage.Tx) error {
			var err error
			stats, err = updateCoins(tx, "mms_stats/"+session.ID, nil)
			return err
		}); err != nil {
			return Stats{}, err
		}
	}
	now := time.Now().UnixMilli()
	stats.backfill(now)
	stats.HighestWing = 0
	stats.QuickBoards = nil
	if stats.AI != nil {
		// Keep progress toward secret perks out of the profile response.
		stats.AI.SoloWins = nil
	}
	admin := s.IsAdmin(session.Identity)
	if admin {
		// Unlimited access follows the current role. Keep the member balance
		// intact in storage if the administrator changes.
		stats.Coins = new(-1)
	}
	for _, look := range stats.Wardrobe {
		if look != nil {
			*look = look.restore(&stats, now, admin)
		}
	}
	return stats, nil
}

// Record stores all participants' results in the transaction ending the round.
// Leave only recorded matches and the actual amounts credited in results so
// a deleted account or full wallet cannot produce a misleading receipt.
func Record(tx storage.Tx, results map[string]Match) error {
	updates := make(map[string]Stats, len(results))
	for id, match := range results {
		key := "mms_stats/" + id
		var stats Stats
		if found, err := tx.Get(key, &stats); err != nil {
			return err
		} else if !found {
			// The account may have been deleted while a round was in progress.
			delete(results, id)
			continue
		}
		// An AI match without a coin or solo win cannot change achievements.
		// Leave old human summaries untouched in that case.
		if match.BotCount == 0 || match.CoinsEarned > 0 || match.isSoloWin() {
			stats.backfill(time.Now().UnixMilli())
		}
		match.CoinsEarned = stats.creditCoins(match.CoinsEarned)
		if match.CoinsEarned > 0 {
			stats.checkCoinReward(match.At, match.CoinsEarned)
		}
		results[id] = match
		if match.BotCount > 0 {
			if stats.AI == nil {
				stats.AI = &AIStats{}
			}
			stats.AI.add(match)
			if match.isSoloWin() && stats.AI.soloWins() >= laserGoal {
				laserGlasses.earn(&stats, match.At)
			}
			updates[key] = stats
			continue
		}
		stats.addScore(match)
		stats.recordWings(match.At)
		stats.recordStreak(match)
		stats.recordWinPerks(match)
		// A first normal-mode score can be negative.
		if stats.Wins+stats.Losses+stats.Draws == 0 || stats.BestScore < match.Score {
			stats.BestScore = match.Score
		}
		switch match.Outcome {
		case "win":
			stats.Wins++
		case "loss":
			stats.Losses++
		case "draw":
			stats.Draws++
		}
		stats.Recent = recentWith(stats.Recent, match)
		updates[key] = stats
	}
	for key, stats := range updates {
		if err := tx.Put(key, stats, time.Time{}); err != nil {
			return err
		}
	}
	return nil
}
