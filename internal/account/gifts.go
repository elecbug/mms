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
	ErrAdmin           = errors.New("관리자만 아이템을 선물할 수 있어요.")
	ErrGiftSelf        = errors.New("다른 회원의 닉네임을 입력해 주세요.")
	ErrGiftRecipient   = errors.New("해당 닉네임으로 가입한 회원을 찾을 수 없어요.")
	ErrGiftOwned       = errors.New("이미 보유한 특전이거나 받은 선물이에요.")
	ErrGiftUnavailable = errors.New("지금은 이 아이템을 선물할 수 없어요.")
)

// Special items use the same inventory key, award window and lifetime as
// earned rewards. Free items have one keepsake per catalog entry.
func giftItem(item string) (reward, error) {
	part, value, ok := strings.Cut(item, ":")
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

// SendGift authorizes the sender and resolves the recipient in the same
// transaction as the grant. A gift never replaces a look or a match result.
func (s *Service) SendGift(ctx context.Context, token, name, item string) error {
	session, err := s.Session(ctx, token)
	if err != nil {
		return err
	}
	if !s.IsAdmin(session.Identity) {
		return ErrAdmin
	}
	name = norm.NFC.String(strings.TrimSpace(name))
	if !validName.MatchString(name) {
		return ErrName
	}
	r, err := giftItem(item)
	if err != nil {
		return err
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		sender, err := session.account(tx)
		if err != nil {
			return err
		}
		if !s.IsAdmin(sender.Identity) {
			return ErrAdmin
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
		key := "mms_stats/" + recipient.ID
		var stats Stats
		if found, err := tx.Get(key, &stats); err != nil {
			return err
		} else if !found {
			return ErrGiftRecipient
		}
		now := time.Now().UnixMilli()
		stats.backfill(now)
		if err := r.grant(&stats, now, item); err != nil {
			return err
		}
		return tx.Put(key, stats, time.Time{})
	})
}
