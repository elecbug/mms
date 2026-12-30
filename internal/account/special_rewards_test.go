package account

import (
	"bytes"
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestSpecialRewardsFromMatches(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	first := Achievement{EarnedAt: 1000, Coins: 5}
	both := map[string]Achievement{"dollar": first, "detector": first}
	glasses := map[string]Achievement{"dollar": first}
	for _, tc := range []struct {
		name, room, mode, result string
		bots, hits, earned       int
		most                     bool
		want                     map[string]Achievement
	}{
		{"both", "quick", "normal", "win", 0, 2, 6, true, both},
		{"private", "create", "normal", "win", 0, 1, 0, true, nil},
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
			m := Match{RoomType: tc.room, GameMode: tc.mode, Outcome: tc.result, Capacity: 2, BotCount: tc.bots,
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
				if !maps.Equal(saved.Achievements, tc.want) || len(saved.Inventory) != 0 {
					t.Fatalf("at %d: achievements = %+v, want %+v", at, saved.Achievements, tc.want)
				}
			}
		})
	}
}

func TestRoundPerks(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	for _, tc := range []struct {
		name, room, mode, result string
		seats, bots              int
		facts                    Match
		want                     []string
	}{
		{"comeback", "quick", "normal", "win", 4, 0, Match{LastAtHalf: true, WaitBonus: true, PerfectFlags: true}, []string{"comeback", "hourglass", "scope"}},
		{"mega", "quick", "normal", "win", 2, 0, Match{Level: "mega"}, []string{"battlefield"}},
		{"private mega", "create", "normal", "win", 4, 0, Match{Level: "mega", LastAtHalf: true, PerfectFlags: true, WaitBonus: true}, nil},
		{"private ghost", "create", "hardcore", "win", 4, 0, Match{AllRivalsMined: true, NoBoardActions: true}, nil},
		{"mega hardcore", "quick", "hardcore", "win", 4, 0, Match{Level: "mega"}, nil},
		{"mega AI", "quick", "normal", "win", 4, 1, Match{Level: "mega"}, nil},
		{"mega practice", "practice", "normal", "win", 1, 0, Match{Level: "mega"}, nil},
		{"mega draw", "quick", "normal", "draw", 3, 0, Match{Level: "mega"}, nil},
		{"mega loss", "quick", "normal", "loss", 2, 0, Match{Level: "mega"}, nil},
		{"giant", "quick", "normal", "win", 4, 0, Match{Level: "giant"}, nil},
		{"flags", "quick", "hardcore", "win", 2, 0, Match{PerfectFlags: true, WaitBonus: true}, []string{"scope"}},
		{"ghost", "quick", "hardcore", "win", 4, 0, Match{AllRivalsMined: true}, []string{"ghost"}},
		{"untouched", "quick", "hardcore", "win", 4, 0, Match{AllRivalsMined: true, NoBoardActions: true}, []string{"ghost", "superghost"}},
		{"not all mines", "quick", "hardcore", "win", 4, 0, Match{NoBoardActions: true}, nil},
		{"three seats", "quick", "hardcore", "win", 3, 0, Match{LastAtHalf: true, AllRivalsMined: true, NoBoardActions: true}, nil},
		{"wrong mode", "quick", "normal", "win", 4, 0, Match{AllRivalsMined: true, NoBoardActions: true}, nil},
		{"with bots", "quick", "hardcore", "win", 4, 1, Match{AllRivalsMined: true, NoBoardActions: true}, nil},
		{"practice", "practice", "normal", "win", 1, 0, Match{PerfectFlags: true, WaitBonus: true}, nil},
		{"loss", "quick", "normal", "loss", 4, 0, Match{LastAtHalf: true, PerfectFlags: true, WaitBonus: true}, nil},
		{"draw", "quick", "normal", "draw", 4, 0, Match{LastAtHalf: true, PerfectFlags: true, WaitBonus: true}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const key = "mms_stats/player"
			if err := db.Run(ctx, func(tx storage.Tx) error {
				return tx.Put(key, Stats{}, time.Time{})
			}); err != nil {
				t.Fatal(err)
			}
			m := tc.facts
			m.RoomType, m.GameMode, m.Outcome = tc.room, tc.mode, tc.result
			m.Capacity, m.BotCount = tc.seats, tc.bots
			for _, at := range []int64{100, 200} {
				m.At = at
				if err := db.Run(ctx, func(tx storage.Tx) error {
					return Record(tx, map[string]Match{"player": m})
				}); err != nil {
					t.Fatal(err)
				}
			}
			var saved Stats
			if found, err := db.Get(ctx, key, &saved); err != nil || !found {
				t.Fatal("missing results", err)
			}
			want := map[string]Achievement{}
			for _, item := range tc.want {
				want[item] = Achievement{EarnedAt: 100, Coins: 5}
			}
			if !maps.Equal(saved.Achievements, want) || len(saved.Inventory) != 0 {
				t.Fatalf("achievements = %+v, want %+v", saved.Achievements, want)
			}
			if len(saved.PendingPerks) != len(want) {
				t.Fatal("wrong number of notices", saved.PendingPerks)
			}
			for id, perk := range want {
				if saved.PendingPerks[id] != perk.EarnedAt {
					t.Fatal("missing or repeated notice", id, saved.PendingPerks)
				}
			}
			if _, known := saved.PerkConditions()["battlefield"]; known != (want["battlefield"].EarnedAt != 0) {
				t.Fatal("incorrect disclosure of Battlefield condition")
			}
			for _, match := range saved.Recent {
				if match.LastAtHalf || match.WaitBonus || match.PerfectFlags || match.AllRivalsMined || match.NoBoardActions || match.Board100x100 {
					t.Fatal("private perk data in match history", match)
				}
			}
		})
	}
}

func TestBattlefieldHistoricalWins(t *testing.T) {
	mega := Match{RoomType: "quick", GameMode: "normal", Level: "mega", Capacity: 2, Outcome: "win"}
	private, other, ai, friend := mega, mega, mega, mega
	private.RoomType, other.Level, ai.BotCount = "create", "normal", 1
	friend.RoomType, friend.Level = "create", "giant"
	for _, tc := range []struct {
		name     string
		history  []Match
		recent   []Match
		eligible bool
	}{
		{"private only", []Match{private}, []Match{private}, false},
		{"ambiguous", []Match{other, private}, nil, false},
		{"all quick", []Match{mega, other}, nil, true},
		{"more Mega wins than private wins", []Match{mega, private}, nil, true},
		{"recent evidence", []Match{mega, friend}, []Match{mega}, true},
		{"retained only", nil, []Match{mega}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stats := Stats{Recent: tc.recent, AI: &AIStats{}}
			stats.AI.add(ai)
			for _, m := range tc.history {
				stats.addScore(m)
			}
			stats.backfill(200)
			stats.backfill(300)
			var want Ownership
			if tc.eligible {
				want = Ownership{GrantedAt: 200}
			}
			if stats.Inventory["battlefield"] != want || len(stats.PendingPerks) != 0 {
				t.Fatal("unexpected historical reward or notice", stats.Inventory, stats.PendingPerks)
			}
			look := Avatar{Effect: "battlefield"}
			if (look.available(&stats, 300) == look) != tc.eligible {
				t.Fatal("wrong equipment access")
			}
		})
	}
}

func TestCosmosSetupWins(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	player, err := registerTest(ctx, s, Input{Name: "Cosmos", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	key := "mms_stats/" + player.Session.ID
	// Mix capacities. Extra victories cannot replace a missing Hardcore Mega win.
	history := Stats{Coins: new(10)}
	for _, mode := range []string{"normal", "hardcore"} {
		for i, level := range []string{"easy", "normal", "hard", "expert", "giant", "mega"} {
			m := Match{RoomType: "quick", GameMode: mode, Level: level, Capacity: 2 + i%3, Outcome: "win"}
			if mode == "hardcore" && level == "mega" {
				m.Outcome = "loss"
			}
			history.addScore(m)
		}
	}
	last := Match{RoomType: "quick", GameMode: "hardcore", Level: "mega", Capacity: 3, Outcome: "win", At: 300}
	seed := func() {
		t.Helper()
		if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(key, history, time.Time{}) }); err != nil {
			t.Fatal(err)
		}
	}
	record := func(m Match) {
		t.Helper()
		if err := db.Run(ctx, func(tx storage.Tx) error {
			return Record(tx, map[string]Match{player.Session.ID: m})
		}); err != nil {
			t.Fatal(err)
		}
	}
	seed()
	ai, practice, private, duplicate := last, last, last, last
	ai.BotCount, practice.RoomType, private.RoomType, duplicate.GameMode = 1, "practice", "create", "normal"
	record(ai)
	record(practice)
	// Private wins can fill the combined setup summary and all of Recent.
	// They must neither count nor invalidate older verified quick wins.
	for range 12 {
		record(private)
	}
	record(duplicate)
	look := Avatar{Effect: "cosmos"}
	if err := s.SetAvatar(ctx, player.Token, look); err != ErrLocked {
		t.Fatal("unverified win completed the set", err)
	}
	record(last)
	last.At = 400
	record(last)
	var saved Stats
	if _, err := db.Get(ctx, key, &saved); err != nil || saved.Achievements["cosmos"] != (Achievement{EarnedAt: 300, Coins: 5}) ||
		saved.PendingPerks["cosmos"] != 300 || saved.Inventory["cosmos"].GrantedAt != 0 {
		t.Fatal("expected unclaimed achievement on final victory", saved.Achievements, err)
	}
	if err := s.SetAvatar(ctx, player.Token, look); err != ErrLocked {
		t.Fatal("backfill bypassed claim", err)
	}
	// A complete historical set is sufficient if all wins were in quick matches.
	history.addScore(last)
	seed()
	profile, err := s.Stats(ctx, player.Session)
	if err != nil || profile.Inventory["cosmos"].GrantedAt == 0 || len(profile.Decorations(false)) != 0 {
		t.Fatal("legacy setup wins did not unlock just the Cosmos effect", profile.Inventory, err)
	}
	if len(profile.PendingPerks) != 0 || profile.QuickBoards != nil {
		t.Fatal("backfill announced a historical win or exposed progress", profile.PendingPerks)
	}
	if err := s.SetAvatar(ctx, player.Token, look); err != nil {
		t.Fatal("cannot equip Cosmos effect", err)
	}
	if session, err := s.Session(ctx, player.Token); err != nil || session.Avatar != look {
		t.Fatal("Cosmos effect lost on reload", err)
	}
	// A private win in an older mixed summary cannot grant Cosmos. A grant
	// already earned under the previous rules must remain usable.
	history.addScore(private)
	seed()
	if err := s.SetAvatar(ctx, player.Token, look); err != ErrLocked {
		t.Fatal("mixed history silently qualified for Cosmos", err)
	}
	history.Inventory = Inventory{"cosmos": {GrantedAt: 123}}
	seed()
	if err := s.SetAvatar(ctx, player.Token, look); err != nil {
		t.Fatal("existing Cosmos ownership revoked", err)
	}
}

func TestLegacyCosmosOutfits(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	input := Input{Name: "Orbit", Password: "member-password"}
	player, err := registerTest(ctx, s, input, "")
	if err != nil {
		t.Fatal(err)
	}
	old := Avatar{Fur: "tabby", Decoration: "cosmos", Effect: "stars"}
	want := Avatar{Fur: "tabby", Effect: "cosmos"}
	fallback := Avatar{Fur: "tabby", Effect: "stars"}
	seed := func(inventory Inventory) {
		t.Helper()
		if err := db.Run(ctx, func(tx storage.Tx) error {
			c, err := player.Session.account(tx)
			if err != nil {
				return err
			}
			c.Avatar = old
			if err := tx.Put(nameKey(c.Name), c, time.Time{}); err != nil {
				return err
			}
			stats := Stats{Coins: new(10), Inventory: inventory, Wardrobe: Wardrobe{nil, &old}}
			return tx.Put("mms_stats/"+c.ID, stats, time.Time{})
		}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(expected Avatar) Stats {
		t.Helper()
		session, err := s.Session(ctx, player.Token)
		if err != nil || session.Avatar != expected {
			t.Fatalf("restored equipped avatar = %+v, want %+v (%v)", session.Avatar, expected, err)
		}
		stats, err := s.Stats(ctx, session)
		if err != nil || len(stats.Wardrobe) != 2 || stats.Wardrobe[0] != nil ||
			stats.Wardrobe[1] == nil || *stats.Wardrobe[1] != expected {
			t.Fatal("incorrect restored wardrobe", stats.Wardrobe, err)
		}
		return stats
	}
	seed(nil)
	check(fallback)
	s.options.AdminID = player.Session.ID
	if profile := check(want); len(profile.Inventory) > 0 {
		t.Fatal("administrator acquired permanent ownership", profile.Inventory)
	}
	s.options.AdminID = ""
	seed(Inventory{"cosmos": {GrantedAt: 1, ExpiresAt: 2}})
	check(fallback)
	seed(Inventory{"cosmos": {GrantedAt: 1, Gift: "decoration:cosmos"}})
	profile := check(want)
	if len(profile.Inventory) != 1 || profile.Inventory["cosmos"] != (Ownership{GrantedAt: 1, Gift: "effect:cosmos"}) {
		t.Fatal("wrong migrated grant", profile.Inventory)
	}
	if login, err := s.Authenticate(ctx, "login", input, "", ""); err != nil || login.Session.Avatar != want {
		t.Fatal("lost old equipment on sign-in", login.Session.Avatar, err)
	}
	if err := s.SetOutfit(ctx, player.Token, want, profile.Wardrobe); err != nil {
		t.Fatal("restored wardrobe could not be saved", err)
	}
	check(want)
}

func TestLegacyCosmosInbox(t *testing.T) {
	ctx, s := t.Context(), googleService(openTest(t))
	player, err := registerTest(ctx, s, Input{Name: "Orbit", Password: "member-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var box mailbox
	if err := box.add(InboxEntry{Item: "decoration:cosmos"}, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(inboxKey(player.Session.ID), box, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	history, err := s.Inbox(ctx, player.Session)
	if err != nil || len(history.Entries) != 1 || history.Entries[0].Item != "effect:cosmos" {
		t.Fatal("legacy gift history", history, err)
	}
	if notice, err := s.ClaimNotice(ctx, player.Session); err != nil || notice.Entry == nil || *notice.Entry != history.Entries[0] {
		t.Fatal("notice does not match history", notice, err)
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
	// The first purchase must preserve the glasses even when the balance
	// drops below 1,000.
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
	ghost := Avatar{Fur: "ghost", Head: "comeback", Glasses: "scope", Effect: "cosmos", Left: "hourglass", Right: "hourglass"}
	super := Avatar{Fur: "superghost", Effect: "battlefield"}
	looks := Wardrobe{&look, &laser, &ghost, &super}
	for _, outfit := range looks {
		if outfit.available(nil, 1) != (Avatar{}) {
			t.Fatal("guest equipped special items", outfit)
		}
		if err := s.SetOutfit(ctx, player.Token, Avatar{}, Wardrobe{outfit}); err != ErrLocked {
			t.Fatal("saved unearned special items", outfit, err)
		}
	}
	if err := s.SetOutfit(ctx, admin.Token, super, looks); err != nil {
		t.Fatal("admin could not wear special items", err)
	}
	if profile, err := s.Stats(ctx, admin.Session); err != nil || len(profile.Inventory) != 0 {
		t.Fatal("admin access became permanent ownership", err, profile.Inventory)
	}
	items := []string{"hand:detector", "glasses:dollar", "glasses:laser", "head:comeback", "fur:ghost",
		"fur:superghost", "glasses:scope", "effect:cosmos", "hand:hourglass", "effect:battlefield"}
	for _, item := range items {
		if err := s.SendGift(ctx, admin.Token, player.Session.ID, item); err != nil {
			t.Fatal(item, err)
		}
	}
	for _, item := range append(items, "left:detector", "right:detector", "left:hourglass", "right:hourglass", "decoration:cosmos") {
		if err := s.SendGift(ctx, admin.Token, player.Session.ID, item); err != ErrGiftOwned {
			t.Fatal("duplicate gift", item, err)
		}
	}
	if err := s.SetOutfit(ctx, player.Token, ghost, looks); err != nil {
		t.Fatal("could not wear gifted perks", err)
	}
	// Later qualification independently earns an achievement and preserves
	// the gift. Gifted items alone do not earn any achievements.
	before, err := s.Stats(ctx, player.Session)
	if err != nil || len(before.Achievements) != 0 || len(before.PendingPerks) != 0 || len(before.PerkConditions()) != len(items) {
		t.Fatal("gifts changed achievement progress or hid conditions", before.Achievements, err)
	}
	win := Match{RoomType: "quick", GameMode: "normal", Level: "mega", Capacity: 2, Outcome: "win", At: time.Now().UnixMilli()}
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		return Record(tx, map[string]Match{player.Session.ID: win})
	}); err != nil {
		t.Fatal(err)
	}
	profile, err := s.Stats(ctx, player.Session)
	if err != nil || len(profile.Inventory) != len(items) || len(profile.Decorations(false)) != 0 {
		t.Fatal("missing gifted perks", err, profile.Inventory)
	}
	if len(profile.PendingPerks) != 1 || profile.PendingPerks["battlefield"] != win.At {
		t.Fatal("missing achievement for a gifted item", profile.PendingPerks)
	}
	if err := s.ClaimPerk(ctx, player.Session, "battlefield"); err != nil {
		t.Fatal(err)
	}
	profile, err = s.Stats(ctx, player.Session)
	if err != nil || *profile.Coins != *before.Coins+5 || !maps.Equal(profile.Inventory, before.Inventory) {
		t.Fatal("claim replaced a gift or lost its coin reward", err, profile.Inventory)
	}
	conditions := profile.PerkConditions()
	for _, item := range items {
		_, value, _ := strings.Cut(item, ":")
		if got := profile.Inventory[value]; got.Gift != item || got.ExpiresAt != 0 {
			t.Fatal("gift keys differ from earned items", item, got)
		}
		if conditions[value]["ko"] == "" || conditions[value]["en"] == "" {
			t.Fatal("gift recipient cannot see both conditions", item)
		}
	}
}

func TestLaserWinEligibility(t *testing.T) {
	win := Match{RoomType: "quick", GameMode: "normal", Outcome: "win", Capacity: 4, BotCount: 3, BotLevel: 6}
	for level := 1; level <= 10; level++ {
		m := win
		m.BotLevel = level
		if m.isSoloWin() != (level >= 6) {
			t.Fatalf("incorrect solo eligibility at level %d", level)
		}
	}
	for name, change := range map[string]func(*Match){
		"loss":             func(m *Match) { m.Outcome = "loss" },
		"draw":             func(m *Match) { m.Outcome = "draw" },
		"unknown level":    func(m *Match) { m.BotLevel = 0 },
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

func TestLaserKeepsLevelFiveProgressAndClaims(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	claimed := Achievement{EarnedAt: 20, ClaimedAt: 30, Coins: 5}
	owned := Ownership{GrantedAt: 30}
	// Use the original stored key. The five wins have already left recent history.
	if err := db.Run(ctx, func(tx storage.Tx) error {
		if err := tx.Put("mms_stats/partial", map[string]any{
			"coins": 21, "ai": map[string]int{"soloWins": 5}, "achievements": map[string]Achievement{},
		}, time.Time{}); err != nil {
			return err
		}
		return tx.Put("mms_stats/claimed", Stats{
			Coins: new(21), AI: &AIStats{SoloWins: new(10)},
			Achievements: map[string]Achievement{"laser": claimed}, Inventory: Inventory{"laser": owned},
		}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	for level := 5; level <= 10; level++ {
		m := Match{RoomType: "quick", GameMode: "normal", Outcome: "win", Capacity: 4,
			BotCount: 3, BotLevel: level, At: int64(100 + level)}
		if err := db.Run(ctx, func(tx storage.Tx) error {
			return Record(tx, map[string]Match{"partial": m, "claimed": m})
		}); err != nil {
			t.Fatal(err)
		}
		var partial, existing Stats
		if _, err := db.Get(ctx, "mms_stats/partial", &partial); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Get(ctx, "mms_stats/claimed", &existing); err != nil {
			t.Fatal(err)
		}
		if partial.AI.SoloWins == nil || *partial.AI.SoloWins != level {
			t.Fatalf("after level %d, want %d cumulative wins, got %+v", level, level, partial.AI)
		}
		var want Achievement
		if level == 10 {
			want = Achievement{EarnedAt: m.At, Coins: 5}
		}
		if partial.Achievements["laser"] != want || partial.PendingPerks["laser"] != want.EarnedAt {
			t.Fatalf("after level %d, unexpected award: %+v", level, partial.Achievements)
		}
		if existing.Achievements["laser"] != claimed || existing.Inventory["laser"] != owned ||
			existing.PendingPerks["laser"] != 0 || *existing.Coins != 21 {
			t.Fatalf("previous claim changed after level %d: %+v", level, existing)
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
	win.BotLevel = 6
	for i := range 18 {
		m := win
		m.At = int64(11 + i)
		if i%2 == 0 {
			m.Outcome = "loss"
		} else if i%4 == 1 {
			m.RoomType, m.GameMode, m.BotLevel = "create", "hardcore", 10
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
		var want Achievement
		if i >= 15 {
			want = Achievement{EarnedAt: 26, Coins: 5}
		}
		if got := saved.Achievements["laser"]; got != want || saved.PendingPerks["laser"] != want.EarnedAt || saved.Inventory["laser"].GrantedAt != 0 {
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
	if err := s.SetAvatar(ctx, player.Token, laser); err != ErrLocked {
		t.Fatal("earned glasses available before claiming", err)
	}
	if err := s.ClaimPerk(ctx, player.Session, "laser"); err != nil {
		t.Fatal(err)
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
