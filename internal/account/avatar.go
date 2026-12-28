package account

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

var (
	ErrAvatar = errors.New("고양이 꾸미기 항목을 다시 선택해 주세요.")
	ErrLocked = errors.New("아직 획득하지 않았거나 사용 기간이 끝난 아이템이에요.")
)

// Only the equipped, allowlisted sprite IDs travel to other players. The
// original two-field avatar still describes the same white mining cat.
type Avatar struct {
	Hat        string `json:"hat"`
	Glasses    string `json:"glasses"`
	Fur        string `json:"fur,omitempty"`
	Mark       string `json:"mark,omitempty"`
	Mood       string `json:"mood,omitempty"`
	Lens       string `json:"lens,omitempty"`
	Head       string `json:"head,omitempty"`
	Frame      string `json:"frame,omitempty"`
	Neck       string `json:"neck,omitempty"`
	Accent     string `json:"accent,omitempty"`
	Left       string `json:"left,omitempty"`
	Right      string `json:"right,omitempty"`
	Effect     string `json:"effect,omitempty"`
	Decoration string `json:"decoration,omitempty"`
}

// giftItem applies the catalog's gift restrictions to these slots.
func (a *Avatar) slot(name string) *string {
	switch name {
	case "fur":
		return &a.Fur
	case "mark":
		return &a.Mark
	case "mood":
		return &a.Mood
	case "lens":
		return &a.Lens
	case "head":
		return &a.Head
	case "hat":
		return &a.Hat
	case "glasses":
		return &a.Glasses
	case "frame":
		return &a.Frame
	case "neck":
		return &a.Neck
	case "accent":
		return &a.Accent
	case "left":
		return &a.Left
	case "right":
		return &a.Right
	case "effect":
		return &a.Effect
	case "decoration":
		return &a.Decoration
	}
	return nil
}

// Shared items use one inventory entry for all their equipment slots.
func itemSlots(part string) []string {
	switch part {
	case "hand":
		return []string{"left", "right"}
	case "palette":
		return []string{"hat", "frame", "accent", "lens"}
	}
	return []string{part}
}

func option(value string, allowed ...string) bool {
	return value == "" || slices.Contains(allowed, value)
}

func color(value string) bool {
	return catalogOption("palette", value, "blue", "gold", "mint", "violet", "rose", "coral", "ice", "ink", "lime")
}

func catalogOption(slot, value string, allowed ...string) bool {
	return option(value, allowed...) || isShopItem(slot+":"+value)
}

func held(value string) bool {
	return catalogOption("hand", value, "pick", "flag", "fish", "milk", "wand", "balloon", "flower", "sword", "shovel", "lantern", "gamepad", "detector")
}

func (a Avatar) valid() bool {
	return color(a.Hat) && color(a.Frame) && color(a.Accent) && color(a.Lens) &&
		held(a.Left) && held(a.Right) &&
		(a.Decoration == "" || slices.ContainsFunc(decorations, func(d decoration) bool { return d.id == a.Decoration })) &&
		catalogOption("fur", a.Fur, "tabby", "ginger", "siamese", "calico", "tortie", "black", "tuxedo", "cream", "silver", "lilac", "peach") &&
		catalogOption("mark", a.Mark, "heart", "freckle", "bandage", "whiskers", "bolt", "star", "dots") &&
		catalogOption("mood", a.Mood, "smile", "wink", "doze", "star", "shock", "grin", "heart") &&
		catalogOption("head", a.Head, "bare", "cap", "beanie", "wizard", "crown", "sprout", "chef", "ribbon", "frog", "trophy", "laurel") &&
		option(a.Glasses, "round", "square", "shades", "heart", "visor", "mono", "patch", "comet", "dollar", "laser") &&
		catalogOption("neck", a.Neck, "scarf", "bell", "bow", "bandana", "gem", "sailor", "camera", "medal") &&
		catalogOption("effect", a.Effect, "stars", "hearts", "bubbles", "music", "lightning", "snow", "leaves", "fireworks")
}

// Empty slots stay in place. An omitted wardrobe preserves all saved looks.
type Wardrobe []*Avatar

func (w Wardrobe) check(a Avatar, stats *Stats, admin bool) error {
	now := time.Now().UnixMilli()
	if !a.valid() || len(w) > 4 {
		return ErrAvatar
	}
	if !admin && a.available(stats, now) != a {
		return ErrLocked
	}
	for _, look := range w {
		if look == nil {
			continue
		}
		if !look.valid() {
			return ErrAvatar
		}
		if !admin && look.available(stats, now) != *look {
			return ErrLocked
		}
	}
	return nil
}

func (s *Service) SetAvatar(ctx context.Context, token string, avatar Avatar) error {
	return s.SetOutfit(ctx, token, avatar, nil)
}

// SetOutfit checks entitlements and saves both the active avatar and any
// changed private slots in one transaction, alongside the latest match stats.
func (s *Service) SetOutfit(ctx context.Context, token string, avatar Avatar, wardrobe Wardrobe) error {
	session, err := s.Session(ctx, token)
	if err != nil {
		return err
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		if session.Guest {
			if err := wardrobe.check(avatar, nil, false); err != nil {
				return err
			}
			// Preserve any guest restrictions applied since the first read.
			current, err := session.current(tx)
			if err != nil {
				return err
			}
			current.Avatar = avatar
			return current.save(tx)
		}
		c, err := session.account(tx)
		if err != nil {
			return err
		}
		key := "mms_stats/" + c.ID
		var stats Stats
		if found, err := tx.Get(key, &stats); err != nil {
			return err
		} else if !found {
			return ErrSession
		}
		stats.backfill(time.Now().UnixMilli())
		if err := wardrobe.check(avatar, &stats, s.IsAdmin(c.Identity)); err != nil {
			return err
		}
		if wardrobe != nil {
			stats.Wardrobe = wardrobe
			if err := tx.Put(key, stats, time.Time{}); err != nil {
				return err
			}
		}
		c.Avatar = avatar
		return tx.Put(nameKey(c.Name), c, time.Time{})
	})
}
