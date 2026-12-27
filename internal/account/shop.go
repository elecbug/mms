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
