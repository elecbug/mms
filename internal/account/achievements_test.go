package account

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestAchievementClaimsAcrossSessions(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	in := Input{Name: "Tiers", Password: "player-password"}
	player, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Authenticate(ctx, "login", in, "", "")
	if err != nil {
		t.Fatal(err)
	}
	key := "mms_stats/" + player.Session.ID
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(key, Stats{Coins: new(995)}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	play := func(m Match) error {
		return db.Run(ctx, func(tx storage.Tx) error {
			return Record(tx, map[string]Match{player.Session.ID: m})
		})
	}
	const wing = "decoration:robot"
	if err := play(Match{Score: 100_000, At: 1}); err != nil {
		t.Fatal(err)
	}
	if err := play(Match{Score: -1, At: 2}); err != nil {
		t.Fatal(err)
	}
	look := Avatar{Decoration: "robot"}
	if err := s.SetOutfit(ctx, player.Token, Avatar{}, Wardrobe{&look}); err != ErrLocked {
		t.Fatal("saved before claiming", err)
	}
	// Simultaneous claims on two sessions must be harmless retries, even
	// alongside a game settlement and a popup acknowledgement.
	results := make(chan error, 4)
	go func() { results <- s.ClaimPerk(ctx, player.Session, wing) }()
	go func() { results <- s.ClaimPerk(ctx, second.Session, wing) }()
	go func() { results <- play(Match{Score: -2, At: 3}) }()
	go func() { results <- s.AcknowledgePerks(ctx, player.Session, map[string]int64{wing: 1}) }()
	for range 4 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	stats, err := s.Stats(ctx, player.Session)
	if err != nil || *stats.Coins != 1000 || stats.Scores.TotalScore != 99_997 ||
		!slices.Equal(stats.Decorations(false), []string{"robot"}) || len(stats.Inventory) != 1 {
		t.Fatal("lost settlement or duplicate claim", stats, err)
	}
	claimed := stats.Achievements[wing]
	dollar := stats.Achievements["dollar"]
	if claimed.EarnedAt != 1 || claimed.ClaimedAt == 0 || claimed.Coins != 5 ||
		dollar != (Achievement{EarnedAt: claimed.ClaimedAt, Coins: 5}) ||
		len(stats.PendingPerks) != 1 || stats.PendingPerks["dollar"] != dollar.EarnedAt {
		t.Fatal("claim did not earn exactly one new milestone", stats.Achievements, stats.PendingPerks)
	}
	if err := s.SetAvatar(ctx, player.Token, look); err != nil {
		t.Fatal("score drop blocked permanent ownership", err)
	}
	if err := s.SetAvatar(ctx, player.Token, Avatar{Glasses: "dollar"}); err != ErrLocked {
		t.Fatal("milestone coin credit bypassed claim", err)
	}
	if _, err := s.BuyItem(ctx, player.Session, "head:orbit", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPerk(ctx, player.Session, "dollar"); err != nil {
		t.Fatal(err)
	}
	stats, err = s.Stats(ctx, player.Session)
	if err != nil || *stats.Coins != 965 || stats.Achievements[wing] != claimed ||
		stats.PendingPerks["dollar"] != dollar.EarnedAt || stats.Inventory["dollar"].GrantedAt == 0 {
		t.Fatal("purchase or claim erased the new milestone or its popup", stats, err)
	}
	if err := s.Logout(ctx, player.Token); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPerk(ctx, player.Session, wing); err != ErrSession {
		t.Fatal("accepted a revoked session", err)
	}
}

func TestAchievementMigrationBeforeAck(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	user, err := registerTest(ctx, s, Input{Name: "Founders", Password: "test-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	legacy := Stats{
		Coins: new(90), HighestWing: 500_000, BestQuickStreak: 10,
		ByRoomType:   breakdown{"quick": {Games: 100, Wins: 100}},
		PendingPerks: map[string]int64{"detector": 2, "decoration:demon": 3},
		Inventory:    Inventory{"ghost": {GrantedAt: 1}, "dollar": {GrantedAt: 2, Gift: "glasses:dollar"}},
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put("mms_stats/"+user.Session.ID, legacy, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.AcknowledgePerks(ctx, user.Session, legacy.PendingPerks); err != nil {
		t.Fatal(err)
	}
	first, err := s.Stats(ctx, user.Session)
	if err != nil || len(first.PendingPerks) != 0 || len(first.Achievements) != 6 || *first.Coins != 90 {
		t.Fatal("legacy popup migration", first, err)
	}
	if first.Achievements["ghost"].EarnedAt != 1 || first.Achievements["detector"].EarnedAt != 2 ||
		first.Achievements["decoration:demon"].EarnedAt != 3 || len(first.PerkConditions()) != 3 {
		t.Fatal("lost original grant, pending evidence or gifted condition", first)
	}
	for _, id := range []string{"ghost", "detector", "wins100", "quick10", "decoration:robot", "decoration:demon"} {
		a := first.Achievements[id]
		if a.EarnedAt <= 0 || a.ClaimedAt != a.EarnedAt || a.Coins != 0 || first.Inventory[id].GrantedAt == 0 {
			t.Fatal(id, a, first.Inventory)
		}
		if err := s.ClaimPerk(ctx, user.Session, id); err != nil {
			t.Fatal("legacy retry", id, err)
		}
	}
	if err := s.ClaimPerk(ctx, user.Session, "dollar"); err != ErrAchievementLocked {
		t.Fatal("gift alone gave an achievement", err)
	}
	second, err := s.Stats(ctx, user.Session)
	if err != nil || *second.Coins != 90 || !maps.Equal(first.Inventory, second.Inventory) ||
		!maps.Equal(first.Achievements, second.Achievements) {
		t.Fatal("legacy retry changed history or granted coins", err, second)
	}
}

func TestAchievementWalletLimitAndAdmin(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	if err := s.ClaimPerk(ctx, admin.Session, "quick10"); err != ErrAchievementLocked {
		t.Fatal("admin access alone completed an achievement", err)
	}
	const balance = int(maxCoinBalance) - 2
	key := "mms_stats/" + admin.Session.ID
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		stats := Stats{Coins: new(balance)}
		stats.earn("quick10", 1)
		stats.earn("wins100", 2)
		return tx.Put(key, stats, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"quick10", "wins100", "quick10"} {
		if err := s.ClaimPerk(ctx, admin.Session, id); err != nil {
			t.Fatal(err)
		}
	}
	profile, err := s.Stats(ctx, admin.Session)
	if err != nil || *profile.Coins != -1 || profile.Achievements["quick10"].Coins != 2 ||
		profile.Achievements["wins100"].Coins != 0 || len(profile.Inventory) != 2 {
		t.Fatal("full wallet blocked items or overstated credit", profile, err)
	}
	s.options.AdminID = ""
	profile, err = s.Stats(ctx, admin.Session)
	if err != nil || *profile.Coins != int(maxCoinBalance) {
		t.Fatal("wallet overflow", profile.Coins, err)
	}
}
