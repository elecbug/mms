package account

import (
	"errors"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

const startingCoins = 100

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

// A nil change only initializes a legacy profile. Re-read inside the
// transaction to preserve concurrent purchases and games.
func updateCoins(tx storage.Tx, key string, change func(*Stats) error) (Stats, error) {
	var stats Stats
	if found, err := tx.Get(key, &stats); err != nil {
		return Stats{}, err
	} else if !found {
		return Stats{}, ErrSession
	}
	if stats.Coins == nil {
		stats.Coins = new(startingCoins)
	} else if change == nil {
		return stats, nil
	}
	if change != nil {
		if err := change(&stats); err != nil {
			return Stats{}, err
		}
	}
	return stats, tx.Put(key, stats, time.Time{})
}
