package game

import (
	"cmp"
	"context"
	"crypto/rand"
	"slices"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

const (
	ErrChatMissing RuleError = "이 메시지는 더 이상 확인할 수 없어요."
	ErrBlocksFull  RuleError = "차단 목록이 가득 찼어요. 기존 차단을 해제해 주세요."
	maxBlocks                = 100
)

// Block IDs are random handles scoped to the viewer. An account ID is
// never a public player identifier, even in the list of blocked players.
type ChatBlock struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Guest     bool   `json:"guest"`
	CreatedAt int64  `json:"createdAt"`
}

type blockList map[string]ChatBlock

func blockKey(id string) string { return "mms_chat_blocks/" + id }

func readBlocks(tx storage.Tx, session account.Session) (blockList, error) {
	list := make(blockList)
	if _, err := tx.Get(blockKey(session.ID), &list); err != nil {
		return nil, err
	}
	// A guest identity cannot outlive its 24-hour session.
	cutoff := time.Now().Add(-24 * time.Hour).UnixMilli()
	for owner, item := range list {
		if item.Guest && item.CreatedAt <= cutoff {
			delete(list, owner)
		}
	}
	return list, nil
}

func (list blockList) public() []ChatBlock {
	out := make([]ChatBlock, 0, len(list))
	for _, item := range list {
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b ChatBlock) int {
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	})
	return out
}

func (list blockList) apply(p *seat) {
	p.Blocked = nil
	for owner := range list {
		p.Blocked = append(p.Blocked, owner)
	}
}

// Copy only the private IDs on admission. Projecting a board update
// never needs to read a second document for each player.
func (l *Link) loadBlocks(tx storage.Tx, room *Room) error {
	if room.Mode == "practice" {
		return nil
	}
	list, err := readBlocks(tx, l.session)
	if err != nil {
		return err
	}
	list.apply(room.Players[l.PlayerID])
	return nil
}

// A snapshot or report can race the transaction deleting an expired row.
func (r *Room) visibleChat(viewer *seat, now time.Time) []ChatMessage {
	var messages []ChatMessage
	for _, m := range r.Chat {
		sender := r.Players[m.PlayerID]
		if m.ID > viewer.ChatAfter && now.Before(m.expiresAt()) && sender != nil && !slices.Contains(viewer.Blocked, sender.Owner) {
			messages = append(messages, m)
		}
	}
	return messages
}

// PrepareChatRemoval reads the room before the moderation transaction writes
// anything. The caller runs the returned write after all enforcement reads.
func PrepareChatRemoval(tx storage.Tx, report account.ChatReport) (func() error, error) {
	if !validCode.MatchString(report.RoomID) || report.TargetID == "" || report.MessageID == 0 {
		return nil, nil
	}
	i := slices.IndexFunc(report.Messages, func(m account.ReportMessage) bool { return m.ID == report.MessageID })
	if i < 0 {
		return nil, nil
	}
	original := report.Messages[i]
	key := rooms + report.RoomID
	var room Room
	found, expires, err := tx.GetWithExpiry(key, &room)
	if err != nil || !found {
		return nil, err
	}
	// A code, seat, nickname and sequence number can all be reused.
	author := room.Players[original.PlayerID]
	if room.ID != report.RoomID || room.Mode == "practice" || author == nil || author.Bot ||
		author.ID != original.PlayerID || author.Owner != report.TargetID || original.Name != report.TargetName {
		return nil, nil
	}
	row := slices.Index(room.Chat, ChatMessage{
		ID: original.ID, PlayerID: original.PlayerID, Name: original.Name, Text: original.Text, SentAt: original.SentAt,
	})
	if row < 0 {
		return nil, nil
	}
	room.Chat = slices.Delete(room.Chat, row, row+1)
	room.Seq++
	return func() error {
		room.expireChat(time.Now())
		return tx.Put(key, &room, expires)
	}, nil
}

func (m *Manager) Blocks(ctx context.Context, session account.Session) ([]ChatBlock, error) {
	var list blockList
	err := m.db.Run(ctx, func(tx storage.Tx) error {
		if err := session.Check(tx); err != nil {
			return err
		}
		var err error
		list, err = readBlocks(tx, session)
		return err
	})
	return list.public(), err
}

type ChatRequest struct {
	RoomID    string `json:"roomId"`
	MessageID uint64 `json:"messageId"`
	Reason    string `json:"reason"`
	BlockID   string `json:"blockId"`
	AlsoBlock bool   `json:"alsoBlock"`
}

func (in ChatRequest) valid(action string) bool {
	if !validCode.MatchString(in.RoomID) {
		return false
	}
	switch action {
	case "report":
		return in.MessageID != 0 && in.BlockID == ""
	case "block":
		return in.MessageID != 0 && in.BlockID == "" && !in.AlsoBlock && in.Reason == ""
	case "unblock":
		return in.MessageID == 0 && in.BlockID != "" && !in.AlsoBlock && in.Reason == ""
	}
	return false
}

// Players can only report or block the sender of a visible message.
// Derive both identities and all evidence inside the transaction.
func (m *Manager) ModerateChat(ctx context.Context, session account.Session, action string, in ChatRequest) error {
	if !in.valid(action) {
		return ErrRequest
	}
	return m.db.Run(ctx, func(tx storage.Tx) error {
		if err := session.Check(tx); err != nil {
			return err
		}
		var room Room
		if ok, err := tx.Get(rooms+in.RoomID, &room); err != nil {
			return err
		} else if !ok || room.Mode == "practice" {
			return ErrChatMissing
		}
		var viewer *seat
		for _, p := range room.Players {
			if p.Owner == session.ID && p.Connected && !p.Bot && !p.Left {
				viewer = p
				break
			}
		}
		if viewer == nil {
			return ErrChatMissing
		}
		list, err := readBlocks(tx, session)
		if err != nil {
			return err
		}
		list.apply(viewer)
		now := time.Now().UTC()
		if action == "unblock" {
			found := false
			for owner, b := range list {
				if b.ID == in.BlockID {
					delete(list, owner)
					found = true
					break
				}
			}
			if !found {
				return ErrRequest
			}
		} else {
			transcript := room.visibleChat(viewer, now)
			index := slices.IndexFunc(transcript, func(m ChatMessage) bool { return m.ID == in.MessageID })
			if index < 0 {
				return ErrChatMissing
			}
			target := room.Players[transcript[index].PlayerID]
			if target == viewer || target.Bot {
				return ErrRequest
			}
			if action == "block" || in.AlsoBlock {
				if len(list) >= maxBlocks {
					return ErrBlocksFull
				}
				list[target.Owner] = ChatBlock{ID: rand.Text(), Name: target.Name, Guest: target.Guest, CreatedAt: now.UnixMilli()}
			}
			if action == "report" {
				report := account.ChatReport{
					RoomID: room.ID, MessageID: in.MessageID, Reason: in.Reason,
					ReporterID: viewer.Owner, ReporterName: viewer.Name, ReporterGuest: viewer.Guest,
					TargetID: target.Owner, TargetName: target.Name, TargetGuest: target.Guest,
				}
				// Count context in the reported player's own visible messages.
				// Interleaved replies never enter the report or consume its limit.
				transcript = slices.DeleteFunc(transcript, func(m ChatMessage) bool { return m.PlayerID != target.ID })
				index = slices.IndexFunc(transcript, func(m ChatMessage) bool { return m.ID == in.MessageID })
				for _, m := range transcript[max(0, index-4):min(len(transcript), index+5)] {
					report.Messages = append(report.Messages, account.ReportMessage{
						ID: m.ID, Name: m.Name, PlayerID: m.PlayerID, Text: m.Text, SentAt: m.SentAt,
					})
				}
				if err := account.FileReport(tx, report); err != nil {
					return err
				}
				if !in.AlsoBlock {
					return nil
				}
			}
		}
		list.apply(viewer)
		room.expireChat(now)
		room.Seq++
		expires := time.Time{}
		if session.Guest {
			expires = session.ExpiresAt
		}
		if len(list) == 0 {
			if err := tx.Delete(blockKey(session.ID)); err != nil {
				return err
			}
		} else if err := tx.Put(blockKey(session.ID), list, expires); err != nil {
			return err
		}
		return tx.Put(rooms+room.ID, &room, now.Add(retention))
	})
}
