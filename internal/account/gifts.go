package account

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/elecbug/mms/internal/storage"
	"golang.org/x/text/unicode/norm"
)

var (
	ErrAdmin           = errors.New("관리자만 사용할 수 있는 기능이에요.")
	ErrRecipientFormat = errors.New("올바른 닉네임이나 계정 ID를 입력해 주세요.")
	ErrGiftSelf        = errors.New("다른 회원의 닉네임이나 계정 ID를 입력해 주세요.")
	ErrGiftRecipient   = errors.New("해당 닉네임이나 계정 ID로 가입한 회원을 찾을 수 없어요.")
	ErrGiftOwned       = errors.New("이미 보유한 특전이거나 받은 선물이에요.")
	ErrGiftUnavailable = errors.New("지금은 이 아이템을 선물할 수 없어요.")
)

// Old gift requests and records use the original slot. The ownership ID
// remains "cosmos", so both spellings share the same grant and expiry.
func canonicalGift(item string) string {
	if item == "decoration:cosmos" {
		return "effect:cosmos"
	}
	return item
}

// Special items use the same inventory key, award window and lifetime as
// earned rewards. Free items have one keepsake per catalog entry.
func giftItem(item string) (reward, error) {
	part, value, ok := strings.Cut(item, ":")
	// A prop can be worn in either paw. Keep old clients' item references
	// readable in delivery history while treating all three as one gift.
	if part == "left" || part == "right" {
		part = "hand"
	}
	if r, ok := rewardFor(part, value); ok {
		return r, nil
	}
	if part == "hand" {
		if value == "" || !held(value) {
			return reward{}, ErrAvatar
		}
		if isShopItem("hand:" + value) {
			item = "hand:" + value
		}
		return reward{id: item, slot: "hand", value: value}, nil
	}
	if item == "decoration:admin" {
		return reward{}, ErrAvatar
	}
	// Older clients used per-slot keys for free colors. Keep their records
	// readable, but only the shared palette key can unlock a paid color.
	if part == "palette" || slices.Contains(itemSlots("palette"), part) {
		if value == "" || !color(value) || part == "lens" || (part != "palette" && isShopItem("palette:"+value)) {
			return reward{}, ErrAvatar
		}
		return reward{id: item, slot: "palette", value: value}, nil
	}
	// These named cosmetics are represented by empty avatar fields. Empty
	// equipment slots and automatic colors have no corresponding item.
	switch item {
	case "head:default", "fur:default", "mark:default", "mood:default":
		return reward{id: item, slot: part}, nil
	}
	var look Avatar
	slot := look.slot(part)
	if !ok || slot == nil || value == "" || value == "bare" {
		return reward{}, ErrAvatar
	}
	*slot = value
	if !look.valid() {
		return reward{}, ErrAvatar
	}
	return reward{id: item, slot: part, value: value}, nil
}

func (s *Service) SendGift(ctx context.Context, token, name, item string) error {
	if item == "" {
		return ErrAvatar
	}
	return s.deliver(ctx, token, name, InboxEntry{Item: canonicalGift(item)})
}

func (s *Service) withAdmin(ctx context.Context, token string, action func(storage.Tx, string) error) error {
	session, err := s.Session(ctx, token)
	if err != nil {
		return err
	}
	if !s.IsAdmin(session.Identity) {
		return ErrAdmin
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		sender, err := session.account(tx)
		if err != nil {
			return err
		}
		if !s.IsAdmin(sender.Identity) {
			return ErrAdmin
		}
		return action(tx, sender.ID)
	})
}

func recipientID(tx storage.Tx, senderID, name string) (string, error) {
	name = norm.NFC.String(strings.TrimSpace(name))
	var id string
	switch {
	case validName.MatchString(name):
		var recipient Identity
		if found, err := tx.Get(nameKey(name), &recipient); err != nil {
			return "", err
		} else if !found || recipient.Guest || recipient.ID == "" {
			return "", ErrGiftRecipient
		}
		id = recipient.ID
	case validAdminID.MatchString(name):
		// Account IDs are case-sensitive and longer than nicknames. Only
		// members have a stats record, created and deleted with the account.
		if found, err := tx.Get("mms_stats/"+name, &struct{}{}); err != nil {
			return "", err
		} else if !found {
			return "", ErrGiftRecipient
		}
		id = name
	default:
		return "", ErrRecipientFormat
	}
	if id == senderID {
		return "", ErrGiftSelf
	}
	return id, nil
}

// CheckRecipient returns no account details. Delivery always repeats the
// lookup inside its own transaction in case the account was deleted.
func (s *Service) CheckRecipient(ctx context.Context, token, name string) error {
	return s.withAdmin(ctx, token, func(tx storage.Tx, senderID string) error {
		_, err := recipientID(tx, senderID, name)
		return err
	})
}

// Check the sender, resolve the member and record the notification in one
// transaction. A failed delivery can never leave an unannounced grant.
func (s *Service) deliver(ctx context.Context, token, name string, entry InboxEntry) error {
	return s.withAdmin(ctx, token, func(tx storage.Tx, senderID string) error {
		var gift reward
		if entry.Item != "" {
			var err error
			gift, err = giftItem(entry.Item)
			if err != nil {
				return err
			}
		} else {
			entry.Text = cleanMessage(entry.Text)
			if !validMessage(entry.Text) {
				return ErrMessage
			}
		}
		if entry.Announcement {
			return publishAnnouncement(tx, entry)
		}
		id, err := recipientID(tx, senderID, name)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		var box mailbox
		if err := box.prepareDelivery(tx, id, entry, now); err != nil {
			return err
		}
		if entry.Item != "" {
			if err := grantGift(tx, id, gift, entry.Item, now); err != nil {
				return err
			}
		}
		return tx.Put(inboxKey(id), box, time.Time{})
	})
}

// Read the inbox and collect earlier broadcasts before writing a gift or
// private message. A full inbox must reject the entire transaction.
func (b *mailbox) prepareDelivery(tx storage.Tx, id string, entry InboxEntry, now int64) error {
	var window removalWindow
	if err := tx.GetAll(map[string]any{inboxKey(id): b, announcementRemovals: &window}); err != nil {
		return err
	}
	if err := b.collectAnnouncements(tx, window); err != nil {
		return err
	}
	return b.add(entry, now)
}

func grantGift(tx storage.Tx, id string, r reward, item string, now int64) error {
	key := "mms_stats/" + id
	var stats Stats
	if found, err := tx.Get(key, &stats); err != nil {
		return err
	} else if !found {
		return ErrGiftRecipient
	}
	stats.backfill(now)
	if r.slot == "hand" || r.slot == "palette" {
		for _, part := range append(itemSlots(r.slot), r.slot) {
			owned := stats.Inventory[part+":"+r.value]
			if owned.GrantedAt > now || owned.active(now) {
				return ErrGiftOwned
			}
		}
	}
	// An unclaimed achievement does not prevent a gift of the same item.
	if err := r.grant(&stats, now, item); err != nil {
		return err
	}
	return tx.Put(key, stats, time.Time{})
}
