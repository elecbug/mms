package transport

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
)

func TestShopAPI(t *testing.T) {
	s, server := testServer(t, game.DefaultConfig())
	_, guest := request(t, server, "/api/auth/guest", "{}", nil, 200)
	_, member := signup(t, server, "Buyer", "member-password", nil)
	const buy, avatar = "/api/shop/buy", "/api/auth/avatar"
	const prop = `{"item":"hand:phoenix","expectedPrice":30}`
	for _, cookie := range []*http.Cookie{nil, guest} {
		body, _ := request(t, server, "/api/auth/session", "", cookie, 200)
		var config struct {
			Shop      []account.ShopItem
			Inventory account.Inventory
			Coins     *int
		}
		if err := json.Unmarshal(body, &config); err != nil || !slices.Equal(config.Shop, account.ShopItems()) || config.Inventory != nil || config.Coins != nil {
			t.Fatal("invalid public catalog", string(body), err)
		}
		request(t, server, buy, prop, cookie, 401)
	}
	for _, cookie := range []*http.Cookie{guest, member} {
		request(t, server, avatar, `{"avatar":{"left":"phoenix"}}`, cookie, 403)
		request(t, server, avatar, `{"wardrobe":[{"right":"phoenix"}]}`, cookie, 403)
	}
	for _, body := range []string{
		`{"item":"glasses:comet"}`, `{"item":"left:phoenix"}`, `{"item":"right:phoenix"}`,
		`{"item":"head:orbit","price":1}`, `{"item":"neck:prism","admin":true}`,
	} {
		request(t, server, buy, body, member, 400)
	}
	conflict := func(body, code string) {
		t.Helper()
		data, _ := request(t, server, buy, body, member, 409)
		var got struct{ Code string }
		if err := json.Unmarshal(data, &got); err != nil || got.Code != code {
			t.Fatalf("expected %s, got %s", code, data)
		}
	}
	conflict(`{"item":"hand:phoenix","expectedPrice":1}`, "price_changed")
	conflict(prop, "insufficient_coins")
	// A buyer with the previous starting balance can still spend all of it.
	buyer, err := s.accounts.Session(t.Context(), member.Value)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.Run(t.Context(), func(tx storage.Tx) error {
		return tx.Put("mms_stats/"+buyer.ID, account.Stats{Coins: new(100)}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	data, _ := request(t, server, buy, prop, member, 200)
	var purchase account.Purchase
	if err := json.Unmarshal(data, &purchase); err != nil || purchase.Coins != 70 || purchase.Inventory["hand:phoenix"].GrantedAt == 0 {
		t.Fatal("wrong receipt", string(data), err)
	}
	conflict(prop, "shop_owned")
	request(t, server, avatar, `{"avatar":{"left":"phoenix","right":"phoenix"}}`, member, 200)
	request(t, server, buy, `{"item":"effect:aurora"}`, member, 200)
	conflict(`{"item":"head:orbit"}`, "insufficient_coins")
	request(t, server, buy, `{"item":"neck:prism"}`, member, 200)
	data, _ = request(t, server, "/api/profile", "", member, 200)
	var profile struct {
		account.Stats
		Shop []account.ShopItem
	}
	if err := json.Unmarshal(data, &profile); err != nil || !slices.Equal(profile.Shop, account.ShopItems()) ||
		profile.Coins == nil || *profile.Coins != 0 || len(profile.Inventory) != 3 {
		t.Fatal("profile disagrees with shop", string(data), err)
	}
}
