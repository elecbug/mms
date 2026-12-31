package game

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"slices"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

const ErrNoOpenRoom RuleError = "입장할 수 있는 대기방이 없어요."

// SwitchOpen keeps the current seat and ready state if the search fails.
func (m *Manager) SwitchOpen(ctx context.Context, from *Link) (*Link, error) {
	return m.joinOpen(ctx, from.session, from)
}

type openQueues map[string]*queue

// Keep the first valid reference to each room in its original position.
// Only the index changes. A disconnected seat can still resume its room.
func (qs openQueues) prune(keep map[string]string) openQueues {
	changed := make(openQueues)
	for key, q := range qs {
		retained := q.Codes[:0]
		for _, code := range q.Codes {
			if keep[code] == key {
				retained = append(retained, code)
				delete(keep, code)
			}
		}
		if len(retained) == 0 || len(retained) != len(q.Codes) {
			q.Codes = retained
			changed[key] = q
		}
	}
	return changed
}

func (qs openQueues) save(tx storage.Tx, now time.Time) error {
	for key, q := range qs {
		if err := q.save(tx, key, now); err != nil {
			return err
		}
	}
	return nil
}

// Only an explicit "any" request can inspect other quick queues. There is
// no wildcard queue, and private invitations are never candidates.
func (m *Manager) joinOpen(ctx context.Context, session account.Session, from *Link) (*Link, error) {
	connection := rand.Text()
	var link *Link
	err := m.db.Run(ctx, func(tx storage.Tx) error {
		link = nil // A retried transaction may no longer find the same vacancy.
		var source Room
		if from != nil {
			if err := session.ReadForPlay(tx, rooms+from.RoomID, &source, false); err != nil {
				return err
			}
			if source.ID != from.RoomID || from.player(&source) == nil {
				return ErrReplaced
			}
			if source.Mode != "quick" || source.Phase != PhaseWaiting || len(source.Players) >= source.Capacity {
				return ErrRequest
			}
		} else if err := session.Check(tx); err != nil {
			return err
		}
		now := time.Now().UTC()

		// At most one document per combination of rules, capacity and board.
		// Read only the queue collection, never scan active room documents.
		raw, err := tx.List("mms_queue")
		if err != nil {
			return err
		}
		queues := make(openQueues, len(raw))
		var codes []string
		keys := make(map[string][]string)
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
				if keys[code] == nil {
					codes = append(codes, code)
				}
				keys[code] = append(keys[code], key)
			}
		}
		// A queue can contain many reopened rooms. Read each referenced
		// document once, bounding the decoded room data held at a time.
		var target *Room
		var bestMissing int
		var oldest time.Time
		keep := make(map[string]string, len(codes))
		if from != nil {
			keep[source.ID] = source.queueKey()
		}
		for group := range slices.Chunk(codes, 32) {
			batch := make([]Room, len(group))
			read := make(map[string]any, len(group))
			for i, code := range group {
				read[rooms+code] = &batch[i]
			}
			if err := tx.GetAll(read); err != nil {
				return err
			}
			for i, code := range group {
				r := &batch[i]
				if r.ID != code || r.Mode != "quick" || r.Phase != PhaseWaiting ||
					!slices.Contains(keys[code], r.queueKey()) || len(r.Players) >= r.Capacity {
					continue
				}
				r.advance(now)
				if r.Phase != PhaseWaiting || len(r.Players) == 0 {
					continue
				}
				// An owner's own room and seats still in grace are temporarily
				// ineligible for this search, but belong in the queue.
				keep[code] = r.queueKey()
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
				// Several rooms can reopen in one queue. Compare their
				// vacancies before using waiting time as the tiebreaker.
				missing := r.Capacity - active
				if target == nil || missing < bestMissing || missing == bestMissing && r.WaitingSince.Before(oldest) {
					target, bestMissing, oldest = r, missing, r.WaitingSince
				}
			}
		}
		changed := queues.prune(keep)
		if target == nil {
			// Commit cleanup even on a miss. Returning a rule error here
			// would roll back the writes and charge every search again.
			return changed.save(tx, now)
		}
		id, err := target.join(now, session.Identity, connection, false)
		if err != nil {
			return err
		}
		link = &Link{connection: connection, session: session, manager: m}
		link.RoomID, link.PlayerID, link.joinedSeq = target.ID, id, target.Seq
		if err := link.loadBlocks(tx, target); err != nil {
			return err
		}

		// Move both seats and both queue entries atomically, even if the
		// destination filled while another server was finding a match.
		if from != nil {
			source.expireChat(now)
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
			changed[key] = q
		}
		key := target.queueKey()
		queues[key].update(target)
		changed[key] = queues[key]
		if err := changed.save(tx, now); err != nil {
			return err
		}
		return tx.Put(rooms+target.ID, target, now.Add(retention))
	})
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, ErrNoOpenRoom
	}
	return link, nil
}
