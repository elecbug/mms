package account

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestMatchCoinBalances(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	const limit = int(maxCoinBalance)
	for _, tc := range []struct {
		name            string
		start           *int
		earned, balance int
	}{
		{"legacy", nil, 6, startingCoins + 6},
		{"previous grant", new(100), 6, 106},
		{"spent", new(0), 6, 6},
		{"near limit", new(limit - 2), 2, limit},
		{"full", new(limit), 0, limit},
		{"unlimited", new(-1), 0, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := "mms_stats/" + tc.name
			if err := db.Run(ctx, func(tx storage.Tx) error {
				return tx.Put(key, Stats{Coins: tc.start}, time.Time{})
			}); err != nil {
				t.Fatal(err)
			}
			award := Match{Outcome: "win", RoomType: "quick", Capacity: 2, CoinsEarned: 6}
			results := map[string]Match{tc.name: award, "deleted": award}
			if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, results) }); err != nil {
				t.Fatal(err)
			}
			var saved Stats
			if found, err := db.Get(ctx, key, &saved); err != nil || !found {
				t.Fatal("missing stats", err)
			}
			if len(results) != 1 || results[tc.name].CoinsEarned != tc.earned ||
				saved.Coins == nil || *saved.Coins != tc.balance || saved.Wins != 1 ||
				len(saved.Recent) != 1 || saved.Recent[0].CoinsEarned != tc.earned {
				t.Fatalf("balance and receipts disagree: %+v, %+v", saved, results)
			}
		})
	}
}

// Model a member who received the original grant and has not spent it yet.
func seedPreviousGrant(t *testing.T, db storage.DB, member Session) {
	t.Helper()
	if err := db.Run(t.Context(), func(tx storage.Tx) error {
		return tx.Put("mms_stats/"+member.ID, Stats{Coins: new(100)}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCoinsSignupAndAdminRole(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	user, err := registerTest(ctx, s, Input{Name: "CoinCat", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var saved Stats
	if ok, err := db.Get(ctx, "mms_stats/"+user.Session.ID, &saved); err != nil || !ok || saved.Coins == nil || *saved.Coins != 10 {
		t.Fatal("signup did not persist the starting balance", err, saved)
	}
	seedPreviousGrant(t, db, user.Session)
	if profile, err := s.Stats(ctx, user.Session); err != nil || profile.Coins == nil || *profile.Coins != 100 {
		t.Fatal("an existing grant changed on profile load", err, profile)
	}
	spend := func(session Session, price int) error {
		return db.Run(ctx, func(tx storage.Tx) error { return s.SpendCoins(tx, session, price, nil) })
	}
	for _, price := range []int{0, -1} {
		if err := spend(user.Session, price); err != ErrCoinPrice {
			t.Fatalf("accepted price %d: %v", price, err)
		}
	}
	buy := func(id string, price int) error {
		return db.Run(ctx, func(tx storage.Tx) error {
			return s.SpendCoins(tx, user.Session, price, func(stats *Stats) error {
				return (reward{id: id}).grant(stats, time.Now().UnixMilli(), "")
			})
		})
	}
	if err := buy("prop", 27); err != nil {
		t.Fatal(err)
	}
	if err := buy("prop", 27); err != ErrGiftOwned {
		t.Fatal("duplicate item should block the charge", err)
	}
	rejected := errors.New("item unavailable")
	if err := db.Run(ctx, func(tx storage.Tx) error {
		if err := s.SpendCoins(tx, user.Session, 10, nil); err != nil {
			return err
		}
		return rejected
	}); err != rejected {
		t.Fatal("unexpected purchase error", err)
	}
	s.options.AdminID = user.Session.ID
	profile, err := s.Stats(ctx, user.Session)
	if err != nil || profile.Coins == nil || *profile.Coins != -1 {
		t.Fatal("admin did not see unlimited coins", err, profile)
	}
	if err := buy("hat", 10000); err != nil {
		t.Fatal("limited admin spending", err)
	}
	s.options.AdminID = ""
	profile, err = s.Stats(ctx, user.Session)
	if err != nil || profile.Coins == nil || *profile.Coins != 73 {
		t.Fatal("rollback or admin operation changed the member balance", err, profile)
	}
	if profile.Inventory["hat"].GrantedAt == 0 || profile.Inventory["prop"].GrantedAt == 0 {
		t.Fatal("missing purchase", profile.Inventory)
	}
	if err := spend(user.Session, 74); err != ErrInsufficientCoins {
		t.Fatal("former admin exceeded balance", err)
	}
	guest, err := s.Authenticate(ctx, "guest", Input{}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := spend(guest.Session, 1); err != ErrSession {
		t.Fatal("guest spent coins", err)
	}
	s.options.AdminID = user.Session.ID
	if err := s.Logout(ctx, user.Token); err != nil {
		t.Fatal(err)
	}
	if err := spend(user.Session, 1); err != ErrSession {
		t.Fatal("revoked admin session spent coins", err)
	}
}

func TestLegacyCoinsInitializeOnce(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	user, err := registerTest(ctx, s, Input{Name: "LegacyCat", Password: "legacy-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	key := "mms_stats/" + user.Session.ID
	legacy := Stats{Wins: 5, Wardrobe: Wardrobe{&Avatar{Fur: "tabby"}}, Inventory: Inventory{"wins100": {GrantedAt: 9}}}
	if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(key, legacy, time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	if profile, err := s.Stats(ctx, user.Session); err != nil || profile.Coins == nil || *profile.Coins != 10 {
		t.Fatal("missing legacy grant", err, profile)
	}
	var saved Stats
	legacy.Coins = new(startingCoins)
	legacy.Achievements = map[string]Achievement{"wins100": {EarnedAt: 9, ClaimedAt: 9}}
	legacy.QuickBoards = map[string]bool{}
	if _, err := db.Get(ctx, key, &saved); err != nil || !reflect.DeepEqual(saved, legacy) {
		t.Fatal("migration must preserve existing grants and balance", err, saved)
	}
	// Exactly one of two simultaneous full-balance purchases can succeed.
	results := make(chan error, 2)
	for range 2 {
		go func() {
			results <- db.Run(ctx, func(tx storage.Tx) error { return s.SpendCoins(tx, user.Session, startingCoins, nil) })
		}()
	}
	a, b := <-results, <-results
	if !(a == nil && b == ErrInsufficientCoins || a == ErrInsufficientCoins && b == nil) {
		t.Fatal("concurrent purchases", a, b)
	}
	// A second device that saw the old record before migration must not refill it.
	if err := db.Run(ctx, func(tx storage.Tx) error {
		_, err := updateCoins(tx, key, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return Record(tx, map[string]Match{user.Session.ID: {At: 12, Outcome: "win"}})
	}); err != nil {
		t.Fatal(err)
	}
	profile, err := s.Stats(ctx, user.Session)
	if err != nil || profile.Coins == nil || *profile.Coins != 0 || profile.Wins != 6 {
		t.Fatal("zero was mistaken for an uninitialized balance", err, profile)
	}
}
