package account

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestShopCatalog(t *testing.T) {
	seen := make(map[string]bool)
	for _, offer := range ShopItems() {
		if seen[offer.Item] || offer.Price <= 0 {
			t.Fatalf("invalid listing: %+v", offer)
		}
		seen[offer.Item] = true
		gift, err := giftItem(offer.Item)
		if err != nil || gift.id != offer.Item {
			t.Fatalf("gift and purchase keys must agree for %s: %+v, %v", offer.Item, gift, err)
		}
		part, value, _ := strings.Cut(offer.Item, ":")
		var look Avatar
		switch part {
		case "palette":
			look.Hat, look.Frame, look.Accent, look.Lens = value, value, value, value
		case "hand":
			look.Left, look.Right = value, value
		default:
			*look.slot(part) = value
		}
		stats := Stats{Inventory: Inventory{offer.Item: {GrantedAt: 100, ExpiresAt: 200}}}
		if !look.valid() || look.available(nil, 100) != (Avatar{}) ||
			look.available(&stats, 100) != look || look.available(&stats, 200) != (Avatar{}) {
			t.Fatalf("invalid access rules for %s", offer.Item)
		}
	}
	for _, item := range []string{"palette:", "palette:default", "palette:unknown", "hat:sunset", "frame:sunset", "accent:sunset", "lens:sunset", "lens:blue"} {
		if _, err := giftItem(item); err != ErrAvatar || isShopItem(item) {
			t.Fatalf("accepted a palette alias: %q", item)
		}
	}
	for _, item := range []string{"palette:blue", "hat:blue", "frame:blue", "accent:blue"} {
		if gift, err := giftItem(item); err != nil || gift.id != item || gift.slot != "palette" || isShopItem(item) {
			t.Fatalf("lost free color keepsake: %s", item)
		}
	}
}

func TestShopOwnership(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	admin, err := registerTest(ctx, s, Input{Name: "Admin", Password: "admin-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	user := Input{Name: "Buyer", Password: "member-password"}
	player, err := registerTest(ctx, s, user, "")
	if err != nil {
		t.Fatal(err)
	}
	seedPreviousGrant(t, db, player.Session)
	all := Avatar{
		Head: "orbit", Neck: "prism", Left: "phoenix", Right: "phoenix", Effect: "aurora",
		Fur: "galaxy", Mark: "paw", Mood: "smug", Hat: "sunset", Frame: "berry", Accent: "midnight",
	}
	if !all.valid() || all.available(nil, time.Now().UnixMilli()) != (Avatar{}) {
		t.Fatal("shop items must be valid but locked by default")
	}
	for _, method := range []string{"guest", "signup"} {
		for _, in := range []Input{{Name: "Cat", Avatar: all}, {Name: "Cat", Wardrobe: Wardrobe{&all}}} {
			if _, err := s.Authenticate(ctx, method, in, "", ""); err != ErrLocked {
				t.Fatalf("%s accepted unowned items: %v", method, err)
			}
		}
	}
	if err := s.SetOutfit(ctx, admin.Token, all, Wardrobe{&all}); err != nil {
		t.Fatal("admin preview should not require purchase", err)
	}
	if _, err := s.BuyItem(ctx, admin.Session, "head:orbit", nil); err != ErrShopOwned {
		t.Fatal("role-based access became a permanent purchase", err)
	}
	if err := s.SetOutfit(ctx, player.Token, Avatar{}, Wardrobe{&all}); err != ErrLocked {
		t.Fatal("saved unowned item in a preset", err)
	}
	if err := s.SendGift(ctx, admin.Token, user.Name, "left:phoenix"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BuyItem(ctx, player.Session, "hand:phoenix", nil); err != ErrShopOwned {
		t.Fatal("gift did not unlock the shop item", err)
	}
	if err := s.SetAvatar(ctx, player.Token, Avatar{Left: "phoenix", Right: "phoenix"}); err != nil {
		t.Fatal("paw gift cannot be worn on both paws", err)
	}
	receipt, err := s.BuyItem(ctx, player.Session, "neck:prism", new(20))
	if err != nil || receipt.Coins != 80 || len(receipt.Inventory) != 2 || receipt.Inventory["hand:phoenix"].Gift == "" {
		t.Fatal("gift and purchase did not share inventory", receipt, err)
	}
	if err := s.SendGift(ctx, admin.Token, user.Name, "neck:prism"); err != ErrGiftOwned {
		t.Fatal("gift overwrote purchase", err)
	}
	if err := s.SendGift(ctx, admin.Token, user.Name, "palette:sunset"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BuyItem(ctx, player.Session, "palette:sunset", nil); err != ErrShopOwned {
		t.Fatal("gifted palette did not block a duplicate purchase", err)
	}
	look := Avatar{Neck: "prism", Right: "phoenix", Hat: "sunset", Frame: "sunset", Accent: "sunset"}
	if err := s.SetAvatar(ctx, player.Token, look); err != nil {
		t.Fatal("palette gift did not unlock every color slot", err)
	}
	look.Frame = "berry"
	if err := s.SetAvatar(ctx, player.Token, look); err != ErrLocked {
		t.Fatal("palette unlocked an unrelated frame color", err)
	}
	for _, offer := range []ShopItem{{"palette:berry", 20}, {"fur:galaxy", 30}, {"mark:paw", 10}, {"mood:smug", 15}} {
		receipt, err = s.BuyItem(ctx, player.Session, offer.Item, &offer.Price)
		if err != nil {
			t.Fatalf("purchase %s: %v", offer.Item, err)
		}
	}
	if receipt.Coins != 5 || receipt.Inventory["palette:sunset"].Gift != "palette:sunset" {
		t.Fatal("unexpected balance or missing palette gift", receipt)
	}
	look.Fur, look.Mark, look.Mood = "galaxy", "paw", "smug"
	if err := s.SetOutfit(ctx, player.Token, look, Wardrobe{&look}); err != nil {
		t.Fatal(err)
	}
	login, err := s.Authenticate(ctx, "login", user, "", "")
	if err != nil || login.Session.Avatar != look {
		t.Fatal("lost shop outfit after login", err)
	}
}

func TestPremiumShopOutfit(t *testing.T) {
	ctx := t.Context()
	s := googleService(openTest(t))
	admin, err := registerTest(ctx, s, Input{Name: "Admin", Password: "admin-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	user := Input{Name: "Buyer", Password: "member-password"}
	player, err := registerTest(ctx, s, user, "")
	if err != nil {
		t.Fatal(err)
	}
	look := Avatar{
		Glasses: "neon", Left: "wyvern", Right: "wyvern", Effect: "eclipse",
		Hat: "champagne", Frame: "champagne", Accent: "champagne", Lens: "champagne",
	}
	if err := s.SetAvatar(ctx, admin.Token, look); err != nil {
		t.Fatal(err)
	}
	if err := s.SendGift(ctx, admin.Token, user.Name, "hand:wyvern"); err != nil {
		t.Fatal(err)
	}
	const price = 70 + 125 + 400
	if err := s.SendCoins(ctx, admin.Token, user.Name, price-startingCoins, "premium-shop-outfit"); err != nil {
		t.Fatal(err)
	}
	for _, offer := range []ShopItem{{"palette:champagne", 70}, {"glasses:neon", 125}} {
		if _, err := s.BuyItem(ctx, player.Session, offer.Item, &offer.Price); err != nil {
			t.Fatalf("purchase %s: %v", offer.Item, err)
		}
	}
	if _, err := s.BuyItem(ctx, player.Session, "effect:eclipse", new(40)); err != ErrPriceChanged {
		t.Fatal("accepted a stale price", err)
	}
	if err := s.SetAvatar(ctx, player.Token, look); err != ErrLocked {
		t.Fatal("equipped the unpurchased effect", err)
	}
	receipt, err := s.BuyItem(ctx, player.Session, "effect:eclipse", new(400))
	if err != nil || receipt.Coins != 0 || len(receipt.Inventory) != 4 {
		t.Fatal("unexpected premium purchase receipt", receipt, err)
	}
	if err := s.SetOutfit(ctx, player.Token, look, Wardrobe{&look}); err != nil {
		t.Fatal("failed to equip both paws and all four color slots", err)
	}
	login, err := s.Authenticate(ctx, "login", user, "", "")
	if err != nil || login.Session.Avatar != look {
		t.Fatal("lost premium outfit after login", err)
	}
}

func TestConcurrentShopPurchases(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	user, err := registerTest(ctx, s, Input{Name: "Buyer", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	seedPreviousGrant(t, db, user.Session)
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.BuyItem(ctx, user.Session, "head:orbit", nil)
			results <- err
		}()
	}
	a, b := <-results, <-results
	if !(a == nil && b == ErrShopOwned || a == ErrShopOwned && b == nil) {
		t.Fatal("expected one successful purchase", a, b)
	}
	got, err := s.BuyItem(ctx, user.Session, "effect:aurora", new(50))
	if err != nil || got.Coins != 10 || len(got.Inventory) != 2 {
		t.Fatal("incorrect balance or missing item", got, err)
	}
	if _, err := s.BuyItem(ctx, user.Session, "neck:prism", nil); err != ErrInsufficientCoins {
		t.Fatal("overspent", err)
	}
	stats, err := s.Stats(ctx, user.Session)
	if err != nil || *stats.Coins != 10 || len(stats.Inventory) != 2 {
		t.Fatal("rejected purchase changed profile", stats, err)
	}
	for _, key := range []string{"head:orbit", "effect:aurora"} {
		if own := stats.Inventory[key]; own.GrantedAt == 0 || own.ExpiresAt != 0 || own.Gift != "" {
			t.Fatal("wrong permanent purchase record", key, own)
		}
	}
}

// Simulate an outfit save whose initial session read predates a mute.
// Transactions still see the current session.
type staleGuestDB struct {
	storage.DB
	stale Session
}

func (d staleGuestDB) Get(ctx context.Context, key string, dst any) (bool, error) {
	if session, ok := dst.(*Session); ok && key == d.stale.key {
		*session = d.stale
		return true, nil
	}
	return d.DB.Get(ctx, key, dst)
}

func TestGuestOutfitKeepsLatestMute(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	guest, err := s.Authenticate(ctx, "guest", Input{}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	current := guest.Session
	current.MuteUntil = time.Now().Add(time.Hour).UnixMilli()
	if err := db.Run(ctx, current.save); err != nil {
		t.Fatal(err)
	}
	stale := googleService(staleGuestDB{db, guest.Session})
	if err := stale.SetAvatar(ctx, guest.Token, Avatar{Fur: "tabby"}); err != nil {
		t.Fatal(err)
	}
	saved, err := s.Session(ctx, guest.Token)
	if err != nil || saved.MuteUntil != current.MuteUntil || saved.Avatar.Fur != "tabby" {
		t.Fatal("outfit update lost the newer guest mute", err)
	}
}
