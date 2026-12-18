package game

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

const ErrNoOpenRoom RuleError = "입장할 수 있는 대기방이 없어요."

// SwitchOpen keeps the current seat and ready state if the search fails.
func (m *Manager) SwitchOpen(ctx context.Context, from *Link) (*Link, error) {
	return m.joinOpen(ctx, from.session, from)
}

// Only an explicit "any" request can inspect other quick queues. There is
// no wildcard queue, and private invitations are never candidates.
func (m *Manager) joinOpen(ctx context.Context, session account.Session, from *Link) (*Link, error) {
	link := &Link{connection: rand.Text(), session: session, db: m.db}
	err := m.db.Run(ctx, func(tx storage.Tx) error {
		if err := session.Check(tx); err != nil {
			return err
		}
		now := time.Now().UTC()
		var source Room
		if from != nil {
			found, err := tx.Get(rooms+from.RoomID, &source)
			if err != nil {
				return err
			}
			if !found || from.player(&source) == nil {
				return ErrReplaced
			}
			if source.Mode != "quick" || source.Phase != PhaseWaiting || len(source.Players) >= source.Capacity {
				return ErrRequest
			}
		}

		// At most one document per combination of rules, capacity and board.
		// Read only the queue collection, never scan active room documents.
		raw, err := tx.List("mms_queue")
		if err != nil {
			return err
		}
		queues := make(map[string]*queue, len(raw))
		var target *Room
		var bestMissing int
		var oldest int64
		for key, data := range raw {
			q := new(queue)
			if err := json.Unmarshal(data, q); err != nil {
				return err
			}
			queues[key] = q
			for _, code := range q.Codes {
				if code == source.ID || !validCode.MatchString(code) {
					continue
				}
				var r Room
				ok, err := tx.Get(rooms+code, &r)
				if err != nil {
					return err
				}
				if !ok || r.Mode != "quick" || r.Phase != PhaseWaiting || key != r.queueKey() || len(r.Players) >= r.Capacity {
					continue
				}
				r.advance(now)
				active, alreadyHere := 0, false
				for _, seat := range r.Players {
					if seat.Owner == session.ID {
						alreadyHere = true
					}
					if seat.Connected {
						active++
					}
				}
				if alreadyHere || active == 0 {
					continue
				}
				// Respect FIFO within each queue. Favor a room that can start
				// soonest, with the oldest waiting room first on a tie.
				waiting := now.UnixMilli()
				if len(r.Events) > 0 {
					waiting = r.Events[0].AtUnixMs
				}
				missing := r.Capacity - active
				if target == nil || missing < bestMissing || missing == bestMissing && waiting < oldest {
					target, bestMissing, oldest = &r, missing, waiting
				}
				break
			}
		}
		if target == nil {
			return ErrNoOpenRoom
		}
		id, err := target.join(now, session.Identity, link.connection, false)
		if err != nil {
			return err
		}
		link.RoomID, link.PlayerID = target.ID, id

		// Move both seats and both queue entries atomically, even if the
		// destination filled while another server was finding a match.
		if from != nil {
			source.disconnect(now, from.player(&source), true)
			if len(source.Players) == 0 {
				err = tx.Delete(rooms + source.ID)
			} else {
				err = tx.Put(rooms+source.ID, &source, now.Add(retention))
			}
			if err != nil {
				return err
			}
			key := source.queueKey()
			q := queues[key]
			if q == nil {
				q = new(queue)
			}
			q.update(&source)
			if key != target.queueKey() {
				if err := q.save(tx, key, now); err != nil {
					return err
				}
			}
		}
		if err := queues[target.queueKey()].sync(tx, target, now); err != nil {
			return err
		}
		return tx.Put(rooms+target.ID, target, now.Add(retention))
	})
	if err != nil {
		return nil, err
	}
	return link, nil
}
