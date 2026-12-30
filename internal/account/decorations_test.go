package account

import (
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestDecorationThresholds(t *testing.T) {
	for _, tc := range []struct {
		total float64
		want  []string
	}{
		{99_999.9, []string{}},
		{100_000, []string{"robot"}},
		{499_999.9, []string{"robot"}},
		{500_000, []string{"robot", "demon"}},
		{999_999.9, []string{"robot", "demon"}},
		{1_000_000, []string{"robot", "demon", "angel"}},
	} {
		stats := Stats{
			Scores: ScoreSummary{Games: 10_000, TotalScore: tc.total, AverageScore: tc.total / 10_000},
			AI:     &AIStats{Scores: ScoreSummary{TotalScore: 1_000_000}},
		}
		stats.backfill(time.Now().UnixMilli())
		if got := stats.Decorations(false); got == nil || !slices.Equal(got, tc.want) {
			t.Fatalf("total %v grants %v, want %v", tc.total, got, tc.want)
		}
		for _, id := range []string{"admin", "robot", "demon", "angel", "early"} {
			look := Avatar{Decoration: id}
			var want error = ErrLocked
			if slices.Contains(tc.want, id) {
				want = nil
			}
			if err := (Wardrobe{}).check(look, &stats, false); err != want {
				t.Fatalf("total %v, decoration %s: %v", tc.total, id, err)
			}
		}
	}
}

func TestDecorationGiftAccess(t *testing.T) {
	stats := Stats{
		Scores: ScoreSummary{Games: 1, TotalScore: 5000, AverageScore: 5000},
		Inventory: Inventory{
			"decoration:admin": {Gift: "decoration:admin", GrantedAt: 1},
			"decoration:robot": {Gift: "decoration:robot", GrantedAt: 1, ExpiresAt: 2},
			"decoration:demon": {Gift: "decoration:robot", GrantedAt: 1},
			"decoration:angel": {Gift: "decoration:angel", GrantedAt: 1},
			"decoration:early": {GrantedAt: 1},
		},
	}
	if got := stats.Decorations(false); !slices.Equal(got, []string{"angel"}) {
		t.Fatalf("only an active matching gift should apply, got %v", got)
	}
}

func TestDecorationTotalChanges(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	in := Input{Name: "WingCat", Password: "wing-cat-test"}
	user, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	// Legacy accounts only have recent scores. A high best score does not qualify.
	if err := db.Run(ctx, func(tx storage.Tx) error {
		legacy := Stats{Wins: 12, BestScore: 1_000_000, Recent: []Match{{Score: 200_000}, {Score: 300_000}}}
		return tx.Put("mms_stats/"+user.Session.ID, legacy, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	look := Avatar{Fur: "tabby", Decoration: "demon"}
	if err := s.SetAvatar(ctx, user.Token, look); err != nil {
		t.Fatal("legacy total ignored when equipping", err)
	}
	login, err := s.Authenticate(ctx, "login", in, "", "")
	if err != nil || login.Session.Avatar != look {
		t.Fatal("legacy total ignored on login", err)
	}
	if err := s.SetOutfit(ctx, user.Token, look, Wardrobe{&look, {Decoration: "angel"}}); err != ErrLocked {
		t.Fatal("saved an unearned decoration", err)
	}
	if err := s.SetOutfit(ctx, user.Token, look, Wardrobe{&look, {Decoration: "robot"}}); err != nil {
		t.Fatal(err)
	}
	// Migrated wings remain permanently available after a score drop.
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return Record(tx, map[string]Match{user.Session.ID: {Score: -0.1, Outcome: "loss"}})
	}); err != nil {
		t.Fatal(err)
	}
	session, err := s.Session(ctx, login.Token)
	if err != nil || session.Avatar != look {
		t.Fatal("lost decoration on reconnect", session.Avatar, err)
	}
	stats, err := s.Stats(ctx, session)
	if err != nil || stats.Scores.TotalScore != 499_999.9 || len(stats.Wardrobe) != 2 ||
		*stats.Wardrobe[0] != look || stats.Wardrobe[1].Decoration != "robot" || len(stats.Inventory) != 2 ||
		stats.Achievements["decoration:demon"].ClaimedAt == 0 || stats.Achievements["decoration:demon"].Coins != 0 {
		t.Fatal("incorrect saved outfits after score change", stats, err)
	}
	if err := s.SetAvatar(ctx, user.Token, look); err != nil {
		t.Fatal("lost migrated wings", err)
	}
	login, err = s.Authenticate(ctx, "login", in, "", "")
	if err != nil || login.Session.Avatar != look {
		t.Fatal("lost decoration on login", err)
	}
}

func TestScorePerkNotices(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	const key = "mms_stats/player"
	seed := Stats{Inventory: Inventory{"decoration:demon": {GrantedAt: 1, Gift: "decoration:demon"}}}
	if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(key, seed, time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	play := func(score float64, at int64) map[string]int64 {
		t.Helper()
		if err := db.Run(ctx, func(tx storage.Tx) error {
			return Record(tx, map[string]Match{"player": {RoomType: "quick", GameMode: "normal", Score: score, At: at}})
		}); err != nil {
			t.Fatal(err)
		}
		var saved Stats
		if _, err := db.Get(ctx, key, &saved); err != nil {
			t.Fatal(err)
		}
		return saved.PendingPerks
	}
	if got := play(1_000_000, 2); len(got) != 3 || got["decoration:robot"] != 2 || got["decoration:demon"] != 2 || got["decoration:angel"] != 2 {
		t.Fatal("each score achievement should be announced, including gifted wings", got)
	}
	if got := play(-0.1, 3); len(got) != 3 || got["decoration:angel"] != 2 {
		t.Fatal("lost a permanent achievement notice", got)
	}
	if got := play(0.1, 4); len(got) != 3 || got["decoration:angel"] != 2 {
		t.Fatal("repeated notice for the same tier", got)
	}
}

func TestDecorationRoleAndGiftRestrictions(t *testing.T) {
	ctx, s := t.Context(), googleService(openTest(t))
	admin, err := registerTest(ctx, s, Input{Name: "CatAdmin", Password: "cat-admin-test"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	guest, err := s.Authenticate(ctx, "guest", Input{Name: "CatAdmin"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetAvatar(ctx, admin.Token, Avatar{Decoration: "unknown"}); err != ErrAvatar {
		t.Fatal("admin bypassed the catalog", err)
	}
	var stats Stats
	if !slices.Equal(stats.Decorations(true), []string{"admin", "robot", "demon", "angel", "early"}) {
		t.Fatal("administrator missing decorations")
	}
	for _, id := range stats.Decorations(true) {
		look := Avatar{Decoration: id}
		if err := s.SetAvatar(ctx, guest.Token, look); err != ErrLocked {
			t.Fatal("guest equipped decoration", id, err)
		}
		if _, err := s.Authenticate(ctx, "signup", Input{Name: "Other", Wardrobe: Wardrobe{&look}}, "", ""); err != ErrLocked {
			t.Fatal("signup smuggled decoration", id, err)
		}
		if id == "admin" {
			if err := s.SendGift(ctx, admin.Token, "Other", "decoration:"+id); err != ErrAvatar {
				t.Fatal("accepted a restricted decoration as a gift", id, err)
			}
		}
		if err := s.SetOutfit(ctx, admin.Token, look, Wardrobe{&look}); err != nil {
			t.Fatal(err)
		}
		session, err := s.Session(ctx, admin.Token)
		if err != nil || session.Avatar != look {
			t.Fatal("admin cannot wear decoration", id, err)
		}
		s.options.AdminID = ""
		session, err = s.Session(ctx, admin.Token)
		if err != nil || session.Avatar.Decoration != "" {
			t.Fatal("decoration retained after demotion", id, err)
		}
		profile, err := s.Stats(ctx, session)
		if err != nil || len(profile.Wardrobe) != 1 || profile.Wardrobe[0].Decoration != "" {
			t.Fatal("decoration retained in saved outfit after demotion", id, err)
		}
		s.options.AdminID = admin.Session.ID
	}
}

func TestEarlyAdopterWingsGift(t *testing.T) {
	const earlyWingsGift = "decoration:early"
	ctx, s := t.Context(), googleService(openTest(t))
	admin, err := registerTest(ctx, s, Input{Name: "WingAdmin", Password: "wing-admin-test"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	in := Input{Name: "EarlyCat", Password: "early-cat-test"}
	user, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	look := Avatar{Decoration: "early"}
	if err := s.SetAvatar(ctx, user.Token, look); err != ErrLocked {
		t.Fatal("equipped before receiving gift", err)
	}
	if err := s.SetOutfit(ctx, user.Token, Avatar{}, Wardrobe{&look}); err != ErrLocked {
		t.Fatal("saved a locked decoration", err)
	}
	if err := s.SendGift(ctx, user.Token, admin.Session.Name, earlyWingsGift); err != ErrAdmin {
		t.Fatal("non-admin sent wings", err)
	}
	if err := s.SendGift(ctx, admin.Token, in.Name, earlyWingsGift); err != nil {
		t.Fatal(err)
	}
	if err := s.SendGift(ctx, admin.Token, in.Name, earlyWingsGift); err != ErrGiftOwned {
		t.Fatal("duplicate gift", err)
	}
	if err := s.SetOutfit(ctx, user.Token, look, Wardrobe{&look}); err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = ""
	login, err := s.Authenticate(ctx, "login", in, "", "")
	if err != nil || login.Session.Avatar != look {
		t.Fatal("lost wings after sign-in", err)
	}
	stats, err := s.Stats(ctx, login.Session)
	if err != nil || !slices.Equal(stats.Decorations(false), []string{"early"}) ||
		len(stats.Wardrobe) != 1 || *stats.Wardrobe[0] != look {
		t.Fatal("wrong gift access", stats, err)
	}
	item := stats.Inventory[earlyWingsGift]
	if item.Gift != earlyWingsGift || item.GrantedAt == 0 || item.ExpiresAt != 0 {
		t.Fatal("missing permanent grant", item)
	}
}
