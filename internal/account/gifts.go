package account

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/elecbug/mms/internal/storage"
	"golang.org/x/text/unicode/norm"
)

var (
	ErrAdmin           = errors.New("관리자만 선물이나 메시지를 보낼 수 있어요.")
	ErrGiftSelf        = errors.New("다른 회원의 닉네임을 입력해 주세요.")
	ErrGiftRecipient   = errors.New("해당 닉네임으로 가입한 회원을 찾을 수 없어요.")
	ErrGiftOwned       = errors.New("이미 보유한 특전이거나 받은 선물이에요.")
	ErrGiftUnavailable = errors.New("지금은 이 아이템을 선물할 수 없어요.")
)

// Special items use the same inventory key, award window and lifetime as
// earned rewards. Free items have one keepsake per catalog entry.
func giftItem(item string) (reward, error) {
	part, value, ok := strings.Cut(item, ":")
	if part == "decoration" && item != earlyWingsGift {
		return reward{}, ErrAvatar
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
	for _, r := range rewards {
		if part == r.slot && value == r.value {
			return r, nil
		}
	}
	return reward{id: item, slot: part, value: value}, nil
}

func (s *Service) SendGift(ctx context.Context, token, name, item string) error {
	if item == "" {
		return ErrAvatar
	}
	return s.deliver(ctx, token, name, InboxEntry{Item: item})
}

// Check the sender, resolve the member and record the notification in one
// transaction. A failed delivery can never leave an unannounced grant.
func (s *Service) deliver(ctx context.Context, token, name string, entry InboxEntry) error {
	session, err := s.Session(ctx, token)
	if err != nil {
		return err
	}
	if !s.IsAdmin(session.Identity) {
		return ErrAdmin
	}
	name = norm.NFC.String(strings.TrimSpace(name))
	if !entry.Announcement && !validName.MatchString(name) {
		return ErrName
	}
	var gift reward
	if entry.Item != "" {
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
	return s.db.Run(ctx, func(tx storage.Tx) error {
		sender, err := session.account(tx)
		if err != nil {
			return err
		}
		if !s.IsAdmin(sender.Identity) {
			return ErrAdmin
		}
		if entry.Announcement {
			return publishAnnouncement(tx, entry)
		}
		var recipient Identity
		if found, err := tx.Get(nameKey(name), &recipient); err != nil {
			return err
		} else if !found || recipient.Guest || recipient.ID == "" {
			return ErrGiftRecipient
		}
		if recipient.ID == sender.ID {
			return ErrGiftSelf
		}
		var box mailbox
		if _, err := tx.Get(inboxKey(recipient.ID), &box); err != nil {
			return err
		}
		// Keep offline broadcasts ahead of later gifts and private messages.
		if err := box.collectAnnouncements(tx); err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		if err := box.add(entry, now); err != nil {
			return err
		}
		if entry.Item != "" {
			if err := grantGift(tx, recipient.ID, gift, entry.Item, now); err != nil {
				return err
			}
		}
		return tx.Put(inboxKey(recipient.ID), box, time.Time{})
	})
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
	if err := r.grant(&stats, now, item); err != nil {
		return err
	}
	return tx.Put(key, stats, time.Time{})
}
