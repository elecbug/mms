package account

import (
	"context"
	"errors"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

var ErrAvatar = errors.New("모자 색과 안경을 다시 선택해 주세요.")

// Empty values keep the default seat color and the original cat.
// Only palette and accessory IDs can travel between players.
type Avatar struct {
	Hat     string `json:"hat"`
	Glasses string `json:"glasses"`
}

func (a Avatar) valid() bool {
	switch a.Hat {
	case "", "blue", "gold", "mint", "violet", "rose", "coral":
	default:
		return false
	}
	switch a.Glasses {
	case "", "round", "square", "shades":
		return true
	default:
		return false
	}
}

func (s *Service) SetAvatar(ctx context.Context, token string, avatar Avatar) error {
	if !avatar.valid() {
		return ErrAvatar
	}
	session, err := s.Session(ctx, token)
	if err != nil {
		return err
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		if session.Guest {
			if err := session.Check(tx); err != nil {
				return err
			}
			session.Avatar = avatar
			return tx.Put(session.key, session, session.ExpiresAt)
		}
		c, err := session.account(tx)
		if err != nil {
			return err
		}
		c.Avatar = avatar
		return tx.Put(nameKey(c.Name), c, time.Time{})
	})
}
