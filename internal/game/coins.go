package game

import (
	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

// Use the actual lineup, including guests and eliminated bots. Only members
// get a receipt, but a guest or bot placing ahead still takes that place.
func (r *Room) matchCoins(id string, bots, level int) int {
	first, second := 6, 3
	if bots > 0 {
		if level < 1 || level > len(BotLevels) {
			return 0
		}
		// Even the optional challenge levels pay less than human matches.
		first = min(level, 5)
		second = max(1, first/2)
	}

	p := r.Players[id]
	if p.Eliminated == "resign" || p.Eliminated == "disconnect" {
		return 0
	}
	if id == r.Result.WinnerID {
		return first
	}
	// Round the top half down: only a four-seat match pays a runner-up.
	if len(r.Players) < 4 {
		return 0
	}
	if p.Eliminated != "" {
		// The last mine hit that left one survivor decided second place.
		if p.Eliminated == "mine" && r.Result.LoserID == id {
			return second
		}
		return 0
	}

	// Ties use the last place occupied by the group, never seat order.
	// Two joint leaders earn second place. A tie across the cutoff earns none.
	place := 1
	for peerID, peer := range r.Players {
		if peerID != id && peer.Eliminated == "" && peer.Score >= p.Score {
			place++
		}
	}
	if place == 2 {
		return second
	}
	return 0
}

// Persist the private receipt with the same transaction as the wallet and
// history, including a round that ended while another player rejoined.
func (r *Room) recordResults(tx storage.Tx, results map[string]account.Match) error {
	if len(results) == 0 {
		return nil
	}
	if err := account.Record(tx, results); err != nil {
		return err
	}
	for _, p := range r.Players {
		if match, ok := results[p.Owner]; ok {
			p.LastResult = &RoundSummary{Outcome: match.Outcome, Score: match.Score, CoinsEarned: match.CoinsEarned}
		}
	}
	return nil
}
