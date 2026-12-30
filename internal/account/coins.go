package account

import (
	"errors"
	"math"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

const startingCoins = 10

// Keep every balance exactly representable by both Go and the browser.
const maxCoinBalance = min(int64(math.MaxInt), 1<<53-1)

// A full wallet should never block a game settlement or cosmetic claim.
// Return the amount actually credited for the player's receipt.
func (s *Stats) creditCoins(amount int) int {
	if amount <= 0 {
		return 0
	}
	if s.Coins == nil {
		s.Coins = new(startingCoins)
	}
	if *s.Coins < 0 || int64(*s.Coins) >= maxCoinBalance {
		return 0
	}
	credited := min(amount, int(maxCoinBalance)-*s.Coins)
	*s.Coins += credited
	return credited
}

var (
	ErrCoinPrice         = errors.New("코인 가격이 올바르지 않아요.")
	ErrInsufficientCoins = errors.New("코인이 부족해요.")
)

// SpendCoins applies a server-defined price and item grant to the same
// document. Firestore requires all reads to finish before the first write.
func (s *Service) SpendCoins(tx storage.Tx, session Session, price int, grant func(*Stats) error) error {
	if price <= 0 {
		return ErrCoinPrice
	}
	member, err := session.account(tx)
	if err != nil {
		return err
	}
	_, err = updateCoins(tx, "mms_stats/"+member.ID, func(stats *Stats) error {
		if !s.IsAdmin(member.Identity) {
			if *stats.Coins < price {
				return ErrInsufficientCoins
			}
			*stats.Coins -= price
		}
		if grant != nil {
			return grant(stats)
		}
		return nil
	})
	return err
}

// Migrate before changing an old balance, even on the first purchase or gift.
func updateCoins(tx storage.Tx, key string, change func(*Stats) error) (Stats, error) {
	var stats Stats
	if found, err := tx.Get(key, &stats); err != nil {
		return Stats{}, err
	} else if !found {
		return Stats{}, ErrSession
	}
	if stats.Coins == nil {
		stats.Coins = new(startingCoins)
	} else if change == nil && stats.Achievements != nil {
		return stats, nil
	}
	stats.backfill(time.Now().UnixMilli())
	if change != nil {
		if err := change(&stats); err != nil {
			return Stats{}, err
		}
	}
	return stats, tx.Put(key, stats, time.Time{})
}
