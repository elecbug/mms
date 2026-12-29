package account

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

var (
	ErrShopItem     = errors.New("판매 중인 아이템을 선택해 주세요.")
	ErrShopOwned    = errors.New("이미 보유한 아이템이에요.")
	ErrPriceChanged = errors.New("가격이 바뀌었어요. 상점을 다시 열어 주세요.")
)

// The same slot:value key identifies a purchase and an administrator gift.
type ShopItem struct {
	Item  string `json:"item"`
	Price int    `json:"price"`
}

var shopItems = []ShopItem{
	{"head:orbit", 40},
	{"neck:prism", 20},
	{"effect:aurora", 50},
	{"hand:phoenix", 30},

	{"fur:panda", 30},
	{"fur:bengal", 30},
	{"fur:snowleopard", 30},
	{"fur:redpanda", 30},
	{"fur:marble", 30},
	{"fur:cloud", 30},
	{"fur:galaxy", 30},
	{"fur:koi", 30},

	{"mark:cherry", 10},
	{"mark:crescent", 10},
	{"mark:petals", 10},
	{"mark:stripes", 10},
	{"mark:diamond", 10},
	{"mark:paw", 10},

	{"mood:angry", 15},
	{"mood:tears", 15},
	{"mood:pleading", 15},
	{"mood:dizzy", 15},
	{"mood:smug", 15},
	{"mood:content", 15},
	{"mood:tongue", 15},
	{"mood:sparkle", 15},

	{"palette:sunset", 20},
	{"palette:lagoon", 20},
	{"palette:sakura", 20},
	{"palette:nebula", 20},
	{"palette:honey", 20},
	{"palette:matcha", 20},
	{"palette:berry", 20},
	{"palette:midnight", 20},

	{"fur:cookie", 35},
	{"fur:orca", 45},
	{"fur:tiger", 55},
	{"fur:jade", 85},
	{"fur:opal", 220},

	{"mark:clover", 10},
	{"mark:blaze", 20},
	{"mark:constellation", 40},

	{"mood:yawn", 15},
	{"mood:determined", 25},
	{"mood:coin", 55},

	{"palette:peacock", 25},
	{"palette:volcano", 35},
	{"palette:champagne", 70},

	{"head:mushroom", 35},
	{"head:pilot", 55},
	{"head:pirate", 90},
	{"head:dragon", 300},

	{"glasses:flower", 30},
	{"glasses:goggles", 65},
	{"glasses:neon", 125},

	{"neck:headphones", 50},
	{"neck:compass", 100},

	{"hand:ramen", 35},
	{"hand:boba", 40},
	{"hand:saber", 100},
	{"hand:wyvern", 250},

	{"effect:butterflies", 80},
	{"effect:meteors", 160},
	{"effect:eclipse", 400},
}

func ShopItems() []ShopItem { return slices.Clone(shopItems) }

func shopPrice(item string) int {
	for _, offer := range shopItems {
		if offer.Item == item {
			return offer.Price
		}
	}
	return 0
}

func isShopItem(item string) bool { return shopPrice(item) > 0 }

type Purchase struct {
	Coins     int       `json:"coins"`
	Inventory Inventory `json:"inventory"`
}

// BuyItem grants permanent ownership without changing the equipped look.
// An expected price only protects the buyer against a stale catalog.
func (s *Service) BuyItem(ctx context.Context, session Session, item string, expectedPrice *int) (Purchase, error) {
	price := shopPrice(item)
	if price == 0 {
		return Purchase{}, ErrShopItem
	}
	if expectedPrice != nil && *expectedPrice != price {
		return Purchase{}, ErrPriceChanged
	}
	// Role-based access must not turn into free permanent ownership.
	if s.IsAdmin(session.Identity) {
		return Purchase{}, ErrShopOwned
	}
	var purchase Purchase
	err := s.db.Run(ctx, func(tx storage.Tx) error {
		return s.SpendCoins(tx, session, price, func(stats *Stats) error {
			now := time.Now().UnixMilli()
			stats.backfill(now)
			if err := (reward{id: item}).grant(stats, now, ""); err != nil {
				if err == ErrGiftOwned {
					return ErrShopOwned
				}
				return err
			}
			purchase = Purchase{Coins: *stats.Coins, Inventory: stats.Inventory}
			return nil
		})
	})
	if err != nil {
		return Purchase{}, err
	}
	return purchase, nil
}
