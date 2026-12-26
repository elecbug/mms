package account

import (
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestDecorationThresholds(t *testing.T) {
	for _, tc := range []struct {
		average float64
		want    []string
	}{
		{999.9, []string{}},
		{1000, []string{"robot"}},
		{1999.9, []string{"robot"}},
		{2000, []string{"robot", "demon"}},
		{4999.9, []string{"robot", "demon"}},
		{5000, []string{"robot", "demon", "angel"}},
	} {
		stats := Stats{Scores: ScoreSummary{Games: 1, AverageScore: tc.average}}
		if got := stats.Decorations(false); got == nil || !slices.Equal(got, tc.want) {
			t.Fatalf("average %v grants %v, want %v", tc.average, got, tc.want)
		}
		for _, id := range []string{"admin", "robot", "demon", "angel", "early"} {
			look := Avatar{Decoration: id}
			var want error = ErrLocked
			if slices.Contains(tc.want, id) {
				want = nil
			}
			if err := (Wardrobe{}).check(look, &stats, false); err != want {
				t.Fatalf("average %v, decoration %s: %v", tc.average, id, err)
			}
		}
	}
}

func TestDecorationAverageChanges(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	in := Input{Name: "WingCat", Password: "wing-cat-test"}
	user, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	// Legacy accounts only have recent scores. A high best score does not qualify.
	if err := db.Run(ctx, func(tx storage.Tx) error {
		legacy := Stats{Wins: 12, BestScore: 7000, Recent: []Match{{Score: 2000}}}
		return tx.Put("mms_stats/"+user.Session.ID, legacy, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	look := Avatar{Fur: "tabby", Decoration: "demon"}
	if err := s.SetAvatar(ctx, user.Token, look); err != nil {
		t.Fatal("legacy average ignored when equipping", err)
	}
	login, err := s.Authenticate(ctx, "login", in, "", "")
	if err != nil || login.Session.Avatar != look {
		t.Fatal("legacy average ignored on login", err)
	}
	if err := s.SetOutfit(ctx, user.Token, look, Wardrobe{&look, {Decoration: "angel"}}); err != ErrLocked {
		t.Fatal("saved an unearned decoration", err)
	}
	if err := s.SetOutfit(ctx, user.Token, look, Wardrobe{&look, {Decoration: "robot"}}); err != nil {
		t.Fatal(err)
	}
	// A small drop below 2,000 removes only the demon wings.
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return Record(tx, map[string]Match{user.Session.ID: {Score: 1999.8, Outcome: "win"}})
	}); err != nil {
		t.Fatal(err)
	}
	basic := Avatar{Fur: "tabby"}
	session, err := s.Session(ctx, login.Token)
	if err != nil || session.Avatar != basic {
		t.Fatal("stale decoration on reconnect", session.Avatar, err)
	}
	stats, err := s.Stats(ctx, session)
	if err != nil || stats.Scores.AverageScore != 1999.9 || len(stats.Wardrobe) != 2 ||
		*stats.Wardrobe[0] != basic || stats.Wardrobe[1].Decoration != "robot" || len(stats.Inventory) != 0 {
		t.Fatal("incorrect saved outfits after score change", stats, err)
	}
	if err := s.SetAvatar(ctx, user.Token, look); err != ErrLocked {
		t.Fatal("equipped after losing access", err)
	}
	login, err = s.Authenticate(ctx, "login", in, "", "")
	if err != nil || login.Session.Avatar != basic {
		t.Fatal("stale decoration on login", err)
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
		if id != "early" {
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
