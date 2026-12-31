//go:build mmsdocs

package account

import (
	"os"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

// Follow the same member through the example in docs/architecture/progress.md.
// Input rows are completed results at the game/account boundary, never HTTP requests.
func TestDocumentedProgress(t *testing.T) {
	t.Run("file", func(t *testing.T) { checkDocumentedProgress(t, openTest(t)) })
	t.Run("firestore", func(t *testing.T) {
		if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
			t.Skip("requires Firestore emulator")
		}
		db, err := storage.OpenFirestore(t.Context(), "demo-mms-"+digest(randomID())[:10], "mms-game")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := db.Close(); err != nil {
				t.Error(err)
			}
		})
		checkDocumentedProgress(t, db)
	})
}

func checkDocumentedProgress(t *testing.T, db storage.DB) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	svc := googleService(db)
	first := googleAuth(t, svc, "signup", "docs-player", "")
	second := googleAuth(t, svc, "login", "docs-player", "")
	admin := googleAuth(t, svc, "signup", "docs-sender", "")
	svc.options.AdminID = admin.Session.ID
	id := first.Session.ID
	read := func() Stats {
		t.Helper()
		s, err := svc.Stats(ctx, first.Session)
		must(err)
		return s
	}

	// A retained score can outlive the details of the moves that earned it.
	const base int64 = 1_700_000_000_000
	prior := Stats{
		Wins: 12, Losses: 3, BestScore: 412.2, QuickStreak: 9, BestQuickStreak: 9,
		Recent: []Match{
			{
				At: base + 100_000, GameMode: "normal", Capacity: 2, RoomType: "quick", Level: "hard",
				Outcome: "win", Score: 100.5, Play: &Play{OpenedSafe: 8, DurationMs: 12000},
			},
			{At: base, GameMode: "normal", Capacity: 2, RoomType: "create", Level: "hard", Outcome: "loss", Score: -30},
		},
	}
	must(db.Run(ctx, func(tx storage.Tx) error { return tx.Put("mms_stats/"+id, prior, time.Time{}) }))
	check := func(total, known, detailed int, points, avg float64, streak, balance int) Stats {
		t.Helper()
		s := read()
		if s.Wins+s.Losses+s.Draws != total || s.Scores.Games != known || s.PlayGames != detailed ||
			s.Scores.TotalScore != points || s.Scores.AverageScore != avg || s.BestScore != 412.2 ||
			s.QuickStreak != streak || s.Coins == nil || *s.Coins != balance {
			t.Fatalf("mismatched progress at %d human results: %+v", total, s)
		}
		t.Logf("human=%d scores=%d detailed=%d total=%.1f mean=%.1f streak=%d coins=%d", total, known, detailed, points, avg, streak, balance)
		return s
	}
	play := func(m Match) {
		t.Helper()
		must(db.Run(ctx, func(tx storage.Tx) error { return Record(tx, map[string]Match{id: m}) }))
	}

	// Lifetime results, scores, detailed games, total, average, streak and balance.
	check(15, 2, 1, 70.5, 35.3, 9, 10)
	play(Match{
		At: base + 200_000, GameMode: "normal", Capacity: 2, RoomType: "quick", Level: "easy", BotCount: 1, BotLevel: 3,
		Outcome: "win", Score: 16, CoinsEarned: 3,
		Play: &Play{OpenedSafe: 5, DurationMs: 2000},
	})
	withAI := check(15, 2, 1, 70.5, 35.3, 9, 13)
	if withAI.AI == nil || withAI.AI.ByBotLevel["3"].Wins != 1 || withAI.AI.Scores.AverageScore != 16 ||
		len(withAI.AI.Recent) != 1 {
		t.Fatal("missing AI score")
	}
	play(Match{
		At: base + 300_000, GameMode: "normal", Capacity: 4, RoomType: "create", Level: "expert",
		Outcome: "loss", Score: -15,
		Play: &Play{OpenedSafe: 1, MineHits: 1, DurationMs: 8000},
	})
	check(16, 3, 2, 55.5, 18.5, 9, 13)
	const earned = base + 400_000
	play(Match{
		At: earned, GameMode: "normal", Capacity: 2, RoomType: "quick", Level: "easy",
		Outcome: "win", Score: 31.5, CoinsEarned: 6,
		Play: &Play{OpenedSafe: 8, DurationMs: 6500},
	})
	s := check(17, 4, 3, 87, 21.8, 10, 19)
	if s.PlayTotals != (Play{OpenedSafe: 17, MineHits: 1, DurationMs: 26500}) ||
		s.Wins != 13 || s.ByRoomType["quick"].Wins != 2 || s.Scores.BestScore != 100.5 {
		t.Fatal("incorrect historical coverage")
	}

	// A gift permits wear but must not consume a pending achievement.
	const goal = "quick10"
	trophy := Avatar{Head: "trophy"}
	if err := svc.SetAvatar(ctx, first.Token, trophy); err != ErrLocked {
		t.Fatalf("unclaimed trophy: %v", err)
	}
	must(svc.AcknowledgePerks(ctx, first.Session, map[string]int64{goal: earned + 1}))
	must(svc.SendGift(ctx, admin.Token, id, "head:trophy"))
	gift := read()
	if gift.PendingPerks[goal] != earned || gift.Achievements[goal].ClaimedAt != 0 ||
		gift.Inventory[goal].Gift != "head:trophy" {
		t.Fatal("gift or stale acknowledgement consumed the reward")
	}
	must(svc.SetAvatar(ctx, first.Token, trophy))

	// Deliberately overlap two claims and the receipt for the original notice.
	done := make(chan error, 3)
	go func() { done <- svc.ClaimPerk(ctx, first.Session, goal) }()
	go func() { done <- svc.ClaimPerk(ctx, second.Session, goal) }()
	go func() { done <- svc.AcknowledgePerks(ctx, first.Session, map[string]int64{goal: earned}) }()
	for range 3 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	claimed := check(17, 4, 3, 87, 21.8, 10, 24)
	a := claimed.Achievements[goal]
	if a.EarnedAt != earned || a.ClaimedAt <= 0 || a.Coins != 5 ||
		claimed.PendingPerks[goal] != 0 || claimed.Inventory[goal] != gift.Inventory[goal] {
		t.Fatal("claim did not preserve gift and clear the acknowledged notice")
	}

	// The real price is checked before funds, and funds before the inventory grant.
	const item = "palette:sunset"
	if _, err := svc.BuyItem(ctx, first.Session, item, new(19)); err != ErrPriceChanged {
		t.Fatalf("stale price: %v", err)
	}
	purchase, err := svc.BuyItem(ctx, second.Session, item, new(20))
	must(err)
	if purchase.Coins != 4 || purchase.Inventory[item].GrantedAt <= 0 {
		t.Fatal("missing purchase")
	}
	if _, err := svc.BuyItem(ctx, first.Session, item, new(20)); err != ErrInsufficientCoins {
		t.Fatalf("duplicate purchase: %v", err)
	}
	must(svc.ClaimPerk(ctx, first.Session, goal))
	after := check(17, 4, 3, 87, 21.8, 10, 4)
	if after.Achievements[goal] != a || after.Inventory[item] != purchase.Inventory[item] {
		t.Fatal("retry changed stored grants")
	}
}
