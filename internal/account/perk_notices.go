package account

import (
	"context"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

// Keep one outstanding notice per perk in the same transaction as its award.
func (s *Stats) queuePerk(id string, at int64) {
	if at <= 0 {
		return
	}
	if s.PendingPerks == nil {
		s.PendingPerks = make(map[string]int64)
	}
	s.PendingPerks[id] = at
}

// Both earning and claiming a tier survive a later drop in score.
func (s *Stats) recordWings(at int64) {
	for _, d := range decorations {
		if d.minTotal > 0 && s.Scores.TotalScore >= d.minTotal {
			s.earn("decoration:"+d.id, at)
		}
	}
}

// A delayed acknowledgement from another tab must not remove a later grant.
// Never write client-supplied IDs, timestamps or ownership to the account.
func (s *Service) AcknowledgePerks(ctx context.Context, session Session, shown map[string]int64) error {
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
		// An older client can acknowledge a pre-upgrade popup before the
		// first profile read. Keep that historical evidence during migration.
		if stats.Achievements == nil {
			stats.backfill(time.Now().UnixMilli())
		}
		before := len(stats.PendingPerks)
		for id, at := range stats.PendingPerks {
			if shown[id] == at {
				delete(stats.PendingPerks, id)
			}
		}
		if len(stats.PendingPerks) == before {
			return nil
		}
		return tx.Put(key, stats, time.Time{})
	})
}
