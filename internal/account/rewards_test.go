package account

import (
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestQuickStreakAndWardrobe(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	look := Avatar{Fur: "tortie", Head: "wizard", Hat: "violet", Glasses: "heart", Frame: "mint", Mood: "wink", Mark: "freckle", Neck: "gem", Accent: "gold", Left: "wand", Right: "fish", Effect: "stars"}
	trophy := look
	trophy.Head = "trophy"
	guest, err := s.Authenticate(ctx, "guest", Input{Avatar: look}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []Input{{Avatar: trophy}, {Wardrobe: Wardrobe{&trophy}}} {
		if _, err := s.Authenticate(ctx, "guest", in, "", ""); err != ErrLocked {
			t.Fatal("guest created with locked item", err)
		}
		if _, err := s.Authenticate(ctx, "signup", Input{Name: "Signup", Avatar: in.Avatar, Wardrobe: in.Wardrobe}, "", ""); err != ErrLocked {
			t.Fatal("signup accepted unearned item", err)
		}
	}
	if err := s.SetAvatar(ctx, guest.Token, trophy); err != ErrLocked {
		t.Fatal("guest equipped trophy", err)
	}
	user, err := registerTest(ctx, s, Input{Name: "FastCat", Password: "winner-secret", Avatar: look, Wardrobe: Wardrobe{nil, &look}}, guest.Token)
	if err != nil {
		t.Fatal(err)
	}
	get := func() Stats {
		t.Helper()
		stats, err := s.Stats(ctx, user.Session)
		if err != nil {
			t.Fatal(err)
		}
		return stats
	}
	for _, bad := range []Avatar{{Fur: "url(...) "}, {Head: "unsupported"}, {Mood: "?"}, {Frame: "javascript:"}, {Left: "other"}, {Right: "??"}, {Mark: "x"}, {Effect: "x"}, {Accent: "x"}, {Neck: "x"}} {
		if err := s.SetOutfit(ctx, user.Token, look, Wardrobe{&bad}); err != ErrAvatar {
			t.Fatal("unsafe preset", bad, err)
		}
	}
	if err := s.SetOutfit(ctx, user.Token, look, make(Wardrobe, 5)); err != ErrAvatar {
		t.Fatal("unlimited wardrobe", err)
	}
	at := time.Now().Add(-time.Hour)
	play := func(room, outcome string) {
		t.Helper()
		at = at.Add(time.Second)
		mode := "normal"
		if at.Unix()%2 == 0 {
			mode = "hardcore"
		}
		m := Match{At: at.UnixMilli(), RoomType: room, GameMode: mode, Capacity: 2, Outcome: outcome, Level: "normal"}
		if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, map[string]Match{user.Session.ID: m}) }); err != nil {
			t.Fatal(err)
		}
	}
	play("quick", "win")
	play("quick", "draw")
	for range 9 {
		play("quick", "win")
	}
	play("create", "win")
	play("create", "loss")
	if got := get(); got.QuickStreak != 9 || got.BestQuickStreak != 9 || len(got.Inventory) != 0 || len(got.Wardrobe) != 2 || *got.Wardrobe[1] != look {
		t.Fatal("quick streak granted too early or wardrobe lost", got)
	}
	if err := s.SetAvatar(ctx, user.Token, trophy); err != ErrLocked {
		t.Fatal("equipped before tenth win", err)
	}
	if err := s.SetOutfit(ctx, user.Token, look, Wardrobe{&trophy}); err != ErrLocked {
		t.Fatal("hid locked trophy in wardrobe", err)
	}
	play("quick", "win")
	awarded := at.UnixMilli()
	if got := get(); got.QuickStreak != 10 || got.Achievements["quick10"] != (Achievement{EarnedAt: awarded, Coins: 5}) || len(got.Inventory) != 0 {
		t.Fatal("achievement not earned", got)
	}
	if err := s.SetAvatar(ctx, user.Token, trophy); err != ErrLocked {
		t.Fatal("equipped before claiming", err)
	}
	if err := s.ClaimPerk(ctx, user.Session, "quick10"); err != nil {
		t.Fatal(err)
	}
	claimed := get().Achievements["quick10"].ClaimedAt
	if claimed == 0 {
		t.Fatal("claim missing")
	}
	if err := s.SetOutfit(ctx, user.Token, trophy, Wardrobe{&look, nil, nil, &trophy}); err != nil {
		t.Fatal(err)
	}
	play("quick", "win")
	play("quick", "loss")
	if got := get(); got.QuickStreak != 0 || got.BestQuickStreak != 11 || got.Inventory["quick10"].GrantedAt != claimed ||
		len(got.Wardrobe) != 4 || *got.Wardrobe[3] != trophy {
		t.Fatal("permanent prize or high streak lost", got)
	}
	other, err := s.Authenticate(ctx, "login", Input{Name: "FastCat", Password: "winner-secret"}, "", "")
	if err != nil || other.Session.Avatar != trophy {
		t.Fatal("prize missing on sign-in", err)
	}
	if err := s.SetOutfit(ctx, other.Token, look, Wardrobe{}); err != nil || len(get().Wardrobe) != 0 {
		t.Fatal("could not clear wardrobe", err)
	}
}

func TestDelayedWinKeepsTrophyGift(t *testing.T) {
	s := Stats{QuickStreak: 9}
	if err := rewards[0].grant(&s, 1001, "head:trophy"); err != nil {
		t.Fatal(err)
	}
	gift := s.Inventory["quick10"]
	s.recordStreak(Match{RoomType: "quick", Outcome: "win", At: 1000})
	if s.QuickStreak != 10 || s.Inventory["quick10"] != gift {
		t.Fatal("late match result replaced an existing gift", s.Inventory)
	}
}

func TestCumulativeQuickWinRewards(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	for i, tc := range []struct {
		wins int
		id   string
		look Avatar
	}{
		{100, "wins100", Avatar{Neck: "medal"}},
		{200, "wins200", Avatar{Glasses: "comet"}},
		{500, "wins500", Avatar{Effect: "fireworks"}},
		{1000, "wins1000", Avatar{Head: "laurel"}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			key := "mms_stats/" + tc.id
			// Older, unclassified wins must not make the player eligible.
			quick := ScoreSummary{Games: tc.wins - 1, Wins: tc.wins - 1}
			stats := Stats{Wins: 2000, Scores: quick, ByRoomType: breakdown{"quick": quick}}
			if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(key, stats, time.Time{}) }); err != nil {
				t.Fatal(err)
			}
			play := func(room, outcome string, at int64) Stats {
				t.Helper()
				match := Match{RoomType: room, Outcome: outcome, At: at}
				if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, map[string]Match{tc.id: match}) }); err != nil {
					t.Fatal(err)
				}
				var got Stats
				if found, err := db.Get(ctx, key, &got); err != nil || !found {
					t.Fatal("missing stored result", err)
				}
				return got
			}
			play("create", "win", 500)
			play("quick", "loss", 1000)
			before := play("quick", "draw", 2000)
			if before.ByRoomType["quick"].Wins != tc.wins-1 || len(before.Inventory) != i {
				t.Fatal("private win, loss, draw or unclassified record counted", before.Inventory)
			}
			if err := (Wardrobe{&tc.look}).check(Avatar{}, &before, false); err != ErrLocked {
				t.Fatal("saved a locked reward", err)
			}
			if err := (Wardrobe{}).check(tc.look, nil, false); err != ErrLocked {
				t.Fatal("guest equipped a locked reward", err)
			}
			after := play("quick", "win", 3000)
			if after.ByRoomType["quick"].Wins != tc.wins || after.QuickStreak != 1 ||
				len(after.Inventory) != i || after.Achievements[tc.id] != (Achievement{EarnedAt: 3000, Coins: 5}) {
				t.Fatal("unexpected achievement on winning match", after.Achievements)
			}
			if err := (Wardrobe{&tc.look}).check(tc.look, &after, false); err != ErrLocked {
				t.Fatal("equipped an unclaimed reward", err)
			}
			play("quick", "win", 4000)
			if got := play("quick", "loss", 5000); got.Achievements[tc.id] != after.Achievements[tc.id] || got.Inventory[tc.id].GrantedAt != 0 {
				t.Fatal("later results changed unclaimed achievement", got.Achievements)
			}
		})
	}
}

func TestQuickWinBackfill(t *testing.T) {
	legacy := Stats{Wins: 2000, Recent: []Match{{Outcome: "win"}, {RoomType: "create", Outcome: "win"}}}
	legacy.backfill(3000)
	if len(legacy.Inventory) != 0 {
		t.Fatal("unclassified or private win counted as a quick win", legacy.Inventory)
	}
	legacy.ByRoomType["quick"] = ScoreSummary{Games: 100, Wins: 100}
	expired := Ownership{GrantedAt: 1000, ExpiresAt: 2000}
	legacy.Inventory = Inventory{"wins100": expired}
	legacy.backfill(3000)
	if legacy.Inventory["wins100"] != expired {
		t.Fatal("read renewed an expired grant", legacy.Inventory)
	}
}

func TestLegacyWinRewardsAndGifts(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	admin, err := registerTest(ctx, s, Input{Name: "Sender", Password: "admin-secret"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	in := Input{Name: "Champion", Password: "winner-secret"}
	user, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	look := Avatar{Neck: "medal", Glasses: "comet", Effect: "fireworks", Head: "laurel"}
	if err := s.SetAvatar(ctx, admin.Token, look); err != nil {
		t.Fatal("admin cannot wear rewards", err)
	}
	key := "mms_stats/" + user.Session.ID
	if err := db.Run(ctx, func(tx storage.Tx) error {
		quick := ScoreSummary{Games: 999, Wins: 999}
		stats := Stats{Wins: 999, QuickStreak: 9, Scores: quick, ByRoomType: breakdown{"quick": quick}}
		return tx.Put(key, stats, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	before, err := s.Stats(ctx, user.Session)
	if err != nil || len(before.Inventory) != 3 || before.Inventory["wins500"].GrantedAt == 0 {
		t.Fatal("legacy wins ignored on profile read", before.Inventory, err)
	}
	if err := s.SetAvatar(ctx, user.Token, look); err != ErrLocked {
		t.Fatal("equipped all four awards before 1,000 wins", err)
	}
	earned := look
	earned.Head = ""
	if err := s.SetAvatar(ctx, user.Token, earned); err != nil {
		t.Fatal("legacy wins ignored on equip", err)
	}
	if session, err := s.Session(ctx, user.Token); err != nil || session.Avatar != earned {
		t.Fatal("legacy wins ignored on reconnect", err)
	}
	if err := s.SendGift(ctx, admin.Token, in.Name, "effect:fireworks"); err != ErrGiftOwned {
		t.Fatal("accepted gift for previously earned item", err)
	}
	if err := s.SendGift(ctx, admin.Token, in.Name, "head:laurel"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetOutfit(ctx, user.Token, look, Wardrobe{&look}); err != nil {
		t.Fatal("could not combine earned and gifted items", err)
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		win := Match{RoomType: "quick", Outcome: "win", At: time.Now().UnixMilli()}
		return Record(tx, map[string]Match{user.Session.ID: win})
	}); err != nil {
		t.Fatal(err)
	}
	after, err := s.Stats(ctx, user.Session)
	if err != nil || after.Wins != 1000 || after.Inventory["wins1000"].Gift != "head:laurel" ||
		after.Achievements["quick10"].EarnedAt == 0 || after.Achievements["wins1000"].EarnedAt == 0 ||
		after.Inventory["quick10"].GrantedAt != 0 || len(after.Wardrobe) != 1 || *after.Wardrobe[0] != look {
		t.Fatal("lost gift, streak prize or saved look at 1,000 wins", after.Inventory, err)
	}
	if login, err := s.Authenticate(ctx, "login", in, "", ""); err != nil || login.Session.Avatar != look {
		t.Fatal("combined rewards missing on login", err)
	}
}

func TestTimedReward(t *testing.T) {
	r := rewards[0]
	r.startsAt, r.endsAt, r.lifetime = 2000, 3000, time.Second
	var stats Stats
	r.grant(&stats, 1999, "")
	r.grant(&stats, 3000, "")
	if len(stats.Inventory) > 0 {
		t.Fatal("outside offer window")
	}
	r.grant(&stats, 2500, "")
	look := Avatar{Fur: "tabby", Head: "trophy"}
	if look.available(&stats, 3499) != look || look.available(&stats, 3500) != (Avatar{Fur: "tabby"}) {
		t.Fatal("ownership expiration must be independent of the offer window")
	}

	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	user, err := registerTest(ctx, s, Input{Name: "TimedCat", Password: "timed-cat-secret"}, "")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate equipment that expired after it was validly saved.
	if err := db.Run(ctx, func(tx storage.Tx) error {
		c, err := user.Session.account(tx)
		if err != nil {
			return err
		}
		c.Avatar = look
		stats.Wardrobe = Wardrobe{&look}
		if err := tx.Put(nameKey(c.Name), c, time.Time{}); err != nil {
			return err
		}
		return tx.Put("mms_stats/"+c.ID, stats, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	profile, err := s.Stats(ctx, user.Session)
	if err != nil || profile.Wardrobe[0].Head != "" {
		t.Fatal("expired item in preset", err)
	}
	current, err := s.Session(ctx, user.Token)
	if err != nil || current.Avatar != (Avatar{Fur: "tabby"}) {
		t.Fatal("expired item during session", err)
	}
	if err := s.SetAvatar(ctx, user.Token, look); err != ErrLocked {
		t.Fatal("equipped expired item", err)
	}
	login, err := s.Authenticate(ctx, "login", Input{Name: "TimedCat", Password: "timed-cat-secret"}, "", "")
	if err != nil || login.Session.Avatar != current.Avatar {
		t.Fatal("expired item on login", err)
	}
}

func TestGiftCatalogAndValidity(t *testing.T) {
	for _, item := range []string{"", "head:", "head:bare", "head:trophy:xxx", "fur:trophy", "frame:fish", "unknown:cap", "decoration:admin", "decoration:default", "hand:default"} {
		if _, err := giftItem(item); err != ErrAvatar {
			t.Errorf("accepted invalid item %q", item)
		}
	}
	for _, part := range []string{"head", "fur", "mark", "mood"} {
		item := part + ":default"
		if gift, err := giftItem(item); err != nil || gift.id != item || gift.slot != part || gift.value != "" {
			t.Errorf("missing default cosmetic %q: %+v %v", item, gift, err)
		}
	}
	for _, r := range rewards {
		gift, err := giftItem(r.slot + ":" + r.value)
		if err != nil || gift != r {
			t.Fatalf("gift must use original reward rules: %+v %v", r, err)
		}
	}
	r := rewards[0]
	r.startsAt, r.endsAt, r.lifetime = 1000, 5000, time.Second
	var stats Stats
	const item = "head:trophy"
	if err := r.grant(&stats, 999, item); err != ErrGiftUnavailable {
		t.Fatal("gift before start", err)
	}
	if err := r.grant(&stats, 1000, item); err != nil {
		t.Fatal(err)
	}
	if err := r.grant(&stats, 1500, item); err != ErrGiftOwned || stats.Inventory[r.id].ExpiresAt != 2000 {
		t.Fatal("duplicate gift extended the lifetime", err)
	}
	if err := r.grant(&stats, 2000, item); err != nil || stats.Inventory[r.id].ExpiresAt != 3000 {
		t.Fatal("unable to replace expired gift", err)
	}
	if err := r.grant(&stats, 5000, item); err != ErrGiftUnavailable {
		t.Fatal("gift at end", err)
	}
}

func TestAdminIDCannotBeReclaimedByName(t *testing.T) {
	ctx, s := t.Context(), googleService(openTest(t))
	input := Input{Name: "AdminCat", Password: "long-password"}
	original, err := registerTest(ctx, s, input, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = original.Session.ID
	if err := s.Manage(ctx, "delete", input, original.Token, ""); err != nil {
		t.Fatal(err)
	}
	replacement, err := registerTest(ctx, s, input, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SendGift(ctx, original.Token, "Friend", "head:trophy"); err != ErrSession {
		t.Fatal("deleted session retained access", err)
	}
	if err := s.SendGift(ctx, replacement.Token, "Friend", "head:trophy"); err != ErrAdmin {
		t.Fatal("reused name inherited access", err)
	}
	if err := s.SetAvatar(ctx, replacement.Token, Avatar{Head: "trophy"}); err != ErrLocked {
		t.Fatal("reused name inherited items", err)
	}
}
