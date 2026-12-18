package account

import (
	"context"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

type Match struct {
	GameMode   string  `json:"gameMode,omitempty"`
	Capacity   int     `json:"capacity,omitempty"`
	At         int64   `json:"at"`
	Opponent   string  `json:"opponent"`
	Score      float64 `json:"score"`
	OtherScore float64 `json:"otherScore"`
	Outcome    string  `json:"outcome"`
	Reason     string  `json:"reason"`
}

type Stats struct {
	Wins      int     `json:"wins"`
	Losses    int     `json:"losses"`
	Draws     int     `json:"draws"`
	BestScore float64 `json:"bestScore"`
	Recent    []Match `json:"recent"`
}

func (s *Service) Stats(ctx context.Context, session Session) (Stats, error) {
	var stats Stats
	if session.Guest {
		return stats, nil
	}
	_, err := s.db.Get(ctx, "mms_stats/"+session.ID, &stats)
	return stats, err
}

// Record stores all participants' results in the transaction ending the round.
func Record(tx storage.Tx, results map[string]Match) error {
	updates := make(map[string]Stats, len(results))
	for id, match := range results {
		key := "mms_stats/" + id
		var stats Stats
		if found, err := tx.Get(key, &stats); err != nil {
			return err
		} else if !found {
			// The account may have been deleted while a round was in progress.
			continue
		}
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
		stats.Recent = append([]Match{match}, stats.Recent...)
		if len(stats.Recent) > 10 {
			stats.Recent = stats.Recent[:10]
		}
		updates[key] = stats
	}
	for key, stats := range updates {
		if err := tx.Put(key, stats, time.Time{}); err != nil {
			return err
		}
	}
	return nil
}
