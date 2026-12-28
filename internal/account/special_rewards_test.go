package account

import (
	"bytes"
	"encoding/json"
	"maps"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestSpecialRewardsFromMatches(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	first := Ownership{GrantedAt: 1000}
	both := Inventory{"dollar": first, "detector": first}
	glasses := Inventory{"dollar": first}
	for _, tc := range []struct {
		name, room, mode, result string
		bots, hits, earned       int
		most                     bool
		want                     Inventory
	}{
		{"both", "quick", "normal", "win", 0, 2, 6, true, both},
		{"private", "create", "normal", "win", 0, 1, 0, true, Inventory{"detector": first}},
		{"with AI", "quick", "normal", "win", 1, 2, 3, true, glasses},
		{"second place", "quick", "normal", "loss", 0, 2, 3, true, glasses},
		{"draw", "quick", "normal", "draw", 0, 2, 0, true, nil},
		{"no hits", "quick", "normal", "win", 0, 0, 0, true, nil},
		{"shared highest", "quick", "normal", "win", 0, 1, 0, false, nil},
		{"hardcore", "quick", "hardcore", "win", 0, 1, 0, true, nil},
		{"practice", "practice", "normal", "win", 0, 1, 0, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const key = "mms_stats/player"
			if err := db.Run(ctx, func(tx storage.Tx) error {
				return tx.Put(key, Stats{Coins: new(997)}, time.Time{})
			}); err != nil {
				t.Fatal(err)
			}
			m := Match{RoomType: tc.room, GameMode: tc.mode, Outcome: tc.result, BotCount: tc.bots,
				Play: &Play{MineHits: tc.hits}, MostMineHits: tc.most, CoinsEarned: tc.earned}
			for _, at := range []int64{1000, 2000} {
				m.At = at
				if err := db.Run(ctx, func(tx storage.Tx) error {
					return Record(tx, map[string]Match{"player": m})
				}); err != nil {
					t.Fatal(err)
				}
				var saved Stats
				if found, err := db.Get(ctx, key, &saved); err != nil || !found {
					t.Fatal("missing results", err)
				}
				if !maps.Equal(saved.Inventory, tc.want) {
					t.Fatalf("at %d: inventory = %+v, want %+v", at, saved.Inventory, tc.want)
				}
			}
		})
	}
}

func TestLegacyCoinGlassesSurviveSpending(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	player, err := registerTest(ctx, s, Input{Name: "Saver", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	key := "mms_stats/" + player.Session.ID
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(key, Stats{Coins: new(1000)}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	profile, err := s.Stats(ctx, player.Session)
	if err != nil || profile.Inventory["dollar"].GrantedAt == 0 {
		t.Fatal("existing balance did not unlock glasses", err, profile.Inventory)
	}
	// Reading a legacy profile does not persist grants. The first purchase
	// must preserve the glasses even when it drops the balance below 1,000.
	receipt, err := s.BuyItem(ctx, player.Session, "head:orbit", nil)
	if err != nil || receipt.Coins != 960 || receipt.Inventory["dollar"].GrantedAt == 0 {
		t.Fatal("purchase lost glasses", err, receipt)
	}
	if err := s.SetAvatar(ctx, player.Token, Avatar{Glasses: "dollar"}); err != nil {
		t.Fatal("spent balance blocked glasses", err)
	}
}

func TestSpecialGiftsAndWardrobe(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	player, err := registerTest(ctx, s, Input{Name: "Finder", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	look := Avatar{Glasses: "dollar", Left: "detector", Right: "detector"}
	laser := Avatar{Glasses: "laser"}
	if look.available(nil, 1) != (Avatar{}) || laser.available(nil, 1) != (Avatar{}) {
		t.Fatal("guest equipped special items")
	}
	if err := s.SetOutfit(ctx, player.Token, Avatar{}, Wardrobe{&look}); err != ErrLocked {
		t.Fatal("saved unearned special items", err)
	}
	if err := s.SetOutfit(ctx, admin.Token, look, Wardrobe{&laser}); err != nil {
		t.Fatal("admin could not wear special items", err)
	}
	if profile, err := s.Stats(ctx, admin.Session); err != nil || len(profile.Inventory) != 0 {
		t.Fatal("admin access became permanent ownership", err, profile.Inventory)
	}
	for _, item := range []string{"hand:detector", "glasses:dollar", "glasses:laser"} {
		if err := s.SendGift(ctx, admin.Token, player.Session.ID, item); err != nil {
			t.Fatal(item, err)
		}
	}
	for _, item := range []string{"left:detector", "right:detector", "hand:detector", "glasses:dollar", "glasses:laser"} {
		if err := s.SendGift(ctx, admin.Token, player.Session.ID, item); err != ErrGiftOwned {
			t.Fatal("duplicate gift", item, err)
		}
	}
	if err := s.SetOutfit(ctx, player.Token, look, Wardrobe{&look, &laser}); err != nil {
		t.Fatal("cannot equip both paws and glasses", err)
	}
	profile, err := s.Stats(ctx, player.Session)
	if err != nil || profile.Inventory["dollar"].Gift != "glasses:dollar" || profile.Inventory["detector"].Gift != "hand:detector" ||
		profile.Inventory["laser"].Gift != "glasses:laser" {
		t.Fatal("gift keys differ from earned items", err, profile.Inventory)
	}
}

func TestLaserWinEligibility(t *testing.T) {
	win := Match{RoomType: "quick", GameMode: "normal", Outcome: "win", Capacity: 4, BotCount: 3, BotLevel: 5}
	for name, change := range map[string]func(*Match){
		"loss":             func(m *Match) { m.Outcome = "loss" },
		"draw":             func(m *Match) { m.Outcome = "draw" },
		"level four":       func(m *Match) { m.BotLevel = 4 },
		"second human":     func(m *Match) { m.BotCount = 2 },
		"unknown capacity": func(m *Match) { m.Capacity = 0 },
		"unknown mode":     func(m *Match) { m.GameMode = "" },
		"practice":         func(m *Match) { m.RoomType = "practice" },
	} {
		m := win
		change(&m)
		if m.isSoloWin() {
			t.Errorf("counted %s as a solo win", name)
		}
	}
}

func TestLaserWinsSurviveHistoryRotation(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	player, err := registerTest(ctx, s, Input{Name: "SoloCat", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	key := "mms_stats/" + player.Session.ID
	win := Match{RoomType: "quick", GameMode: "normal", Outcome: "win", Capacity: 4, BotCount: 3, BotLevel: 5}
	other := win
	other.BotCount = 2
	legacy := AIStats{ByBotLevel: breakdown{"5": {Games: 40, Wins: 40}}}
	for i := range 10 {
		m := other
		if i >= 8 {
			m = win
		}
		m.At = int64(10 - i)
		legacy.Recent = append(legacy.Recent, m)
	}
	seed := func() {
		t.Helper()
		if err := db.Run(ctx, func(tx storage.Tx) error {
			return tx.Put(key, Stats{Coins: new(10), AI: &legacy}, time.Time{})
		}); err != nil {
			t.Fatal(err)
		}
	}
	seed()
	laser := Avatar{Glasses: "laser"}
	if err := s.SetAvatar(ctx, player.Token, laser); err != ErrLocked {
		t.Fatal("unverified historical wins counted", err)
	}
	// A non-qualifying game evicts an old win immediately. Subsequent
	// losses test that this is a cumulative achievement across both modes.
	for i := range 18 {
		m := win
		m.At = int64(11 + i)
		if i%2 == 0 {
			m.Outcome = "loss"
		} else if i%4 == 1 {
			m.RoomType, m.GameMode = "create", "hardcore"
		}
		if err := db.Run(ctx, func(tx storage.Tx) error {
			return Record(tx, map[string]Match{player.Session.ID: m})
		}); err != nil {
			t.Fatal(err)
		}
		var saved Stats
		if _, err := db.Get(ctx, key, &saved); err != nil || saved.AI.SoloWins == nil || *saved.AI.SoloWins != 2+(i+1)/2 {
			t.Fatalf("match %d changed the counter incorrectly: %+v, %v", i, saved.AI, err)
		}
		var want Ownership
		if i >= 15 {
			want.GrantedAt = 26
		}
		if got := saved.Inventory["laser"]; got != want {
			t.Fatalf("match %d: laser = %+v, want %+v", i, got, want)
		}
	}
	profile, err := s.Stats(ctx, player.Session)
	if err != nil || len(profile.AI.Recent) != 10 || profile.AI.SoloWins != nil {
		t.Fatal("profile should only expose the standard AI history", profile.AI, err)
	}
	raw, err := json.Marshal(profile)
	if err != nil || bytes.Contains(raw, []byte("soloWins")) {
		t.Fatal("private counter in profile", err)
	}
	if err := s.SetAvatar(ctx, player.Token, laser); err != nil {
		t.Fatal("cannot equip earned glasses", err)
	}

	// An existing full set of ten verifiable wins works without playing
	// a new match or first saving the migrated counter.
	for i := range legacy.Recent {
		legacy.Recent[i].BotCount = 3
	}
	seed()
	if err := s.SetAvatar(ctx, player.Token, laser); err != nil {
		t.Fatal("legacy player cannot equip earned glasses", err)
	}
	if session, err := s.Session(ctx, player.Token); err != nil || session.Avatar != laser {
		t.Fatal("legacy laser glasses missing after reload", err)
	}
}
