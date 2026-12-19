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
	if got := get(); got.QuickStreak != 10 || got.Inventory["quick10"] != (Ownership{GrantedAt: awarded}) {
		t.Fatal("award not granted", got)
	}
	if err := s.SetOutfit(ctx, user.Token, trophy, Wardrobe{&look, nil, nil, &trophy}); err != nil {
		t.Fatal(err)
	}
	play("quick", "win")
	play("quick", "loss")
	if got := get(); got.QuickStreak != 0 || got.BestQuickStreak != 11 || got.Inventory["quick10"].GrantedAt != awarded ||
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
	for _, item := range []string{"", "head:", "head:bare", "head:trophy:xxx", "fur:trophy", "frame:fish", "unknown:cap"} {
		if _, err := giftItem(item); err != ErrAvatar {
			t.Errorf("accepted invalid item %q", item)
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
