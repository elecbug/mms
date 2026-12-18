package account

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestScoreBreakdowns(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	const key = "mms_stats/player"
	if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(key, Stats{}, time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	records := []Match{
		{GameMode: "normal", Capacity: 2, Level: "normal", RoomType: "create", Outcome: "loss", Score: -30, Play: &Play{MineHits: 1, DurationMs: 2000}},
		{GameMode: "normal", Capacity: 2, Level: "giant", RoomType: "quick", Outcome: "loss", Score: -10.1, Play: &Play{OpenedSafe: 5, MineHits: 1, DurationMs: 3100}},
		{GameMode: "hardcore", Capacity: 3, Level: "normal", RoomType: "quick", Outcome: "win", Score: 40.2, Play: &Play{OpenedSafe: 10, DurationMs: 5000}},
		{GameMode: "hardcore", Capacity: 4, Level: "mega", RoomType: "quick", Outcome: "draw", Score: 0, Play: &Play{DurationMs: 2500}},
	}
	for i, match := range records {
		match.At = int64(i + 1)
		if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, map[string]Match{"player": match}) }); err != nil {
			t.Fatal(err)
		}
	}
	out, err := New(db, Options{}).Stats(ctx, Session{Identity: Identity{ID: "player"}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Scores != (ScoreSummary{Games: 4, Wins: 1, Losses: 2, Draws: 1, BestScore: 40.2, LowestScore: -30, TotalScore: 0.1, AverageScore: 0}) {
		t.Fatalf("whole score record: %+v", out.Scores)
	}
	if out.ByGameMode["normal"] != (ScoreSummary{Games: 2, Losses: 2, BestScore: -10.1, LowestScore: -30, TotalScore: -40.1, AverageScore: -20.1}) {
		t.Fatalf("negative games: %+v", out.ByGameMode)
	}
	if out.ByLevel["normal"].AverageScore != 5.1 || out.ByRoomType["quick"].AverageScore != 10 ||
		out.BySetup["normal/2/giant"].AverageScore != -10.1 || out.BySetup["hardcore/3/normal"].Wins != 1 ||
		out.ByCapacity["3"].Wins != 1 || out.ByOutcome["draw"].Games != 1 || out.ByOutcome["loss"].Games != 2 {
		t.Fatalf("wrong category: %+v", out)
	}
	if out.PlayGames != 4 || out.PlayTotals != (Play{OpenedSafe: 15, MineHits: 2, DurationMs: 12600}) || out.Recent[0].At != 4 {
		t.Fatalf("wrong play statistics: %+v", out)
	}
}

func TestStatsBackfillAndRetention(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			var db storage.DB
			if backend == "file" {
				db = openTest(t)
			} else {
				if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
					t.Skip("requires Firestore emulator")
				}
				var err error
				db, err = storage.OpenFirestore(ctx, "demo-mms-"+digest(randomID())[:10], "mms-game")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { db.Close() })
			}
			svc := New(db, Options{})
			player := Session{Identity: Identity{ID: "player"}}
			// An old record with a high score predating its retained match list.
			old := Stats{Wins: 16, Losses: 5, Draws: 2, BestScore: 200}
			for i := 0; i < 10; i++ {
				old.Recent = append(old.Recent, Match{At: int64(10 - i), Score: float64(i), Outcome: "win"})
			}
			if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put("mms_stats/player", old, time.Time{}) }); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				stats, err := svc.Stats(ctx, player)
				if err != nil || stats.Scores.Games != 10 || stats.Scores.AverageScore != 4.5 ||
					stats.Wins != 16 || stats.BestScore != 200 || stats.ByLevel["unknown"].Games != 10 || stats.BySetup["unknown"].Games != 10 ||
					stats.ByGameMode["hardcore"].Wins != 10 || stats.ByCapacity["2"].Games != 10 || stats.PlayGames != 0 {
					t.Fatalf("legacy read: %+v %v", stats, err)
				}
			}
			for i := 0; i < 12; i++ {
				m := Match{GameMode: "normal", Capacity: 4, Level: "easy", RoomType: "quick", Score: 1.1, Outcome: "loss", At: int64(11 + i), Play: &Play{OpenedSafe: 1}}
				if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, map[string]Match{"player": m}) }); err != nil {
					t.Fatal(err)
				}
			}
			result, err := svc.Stats(ctx, player)
			if err != nil || result.Scores.Games != 22 || result.Scores.TotalScore != 58.2 || result.Scores.AverageScore != 2.6 ||
				result.Wins != 16 || result.Losses != 17 || result.Draws != 2 || result.BestScore != 200 ||
				result.BySetup["normal/4/easy"].Games != 12 || len(result.Recent) != 10 || result.Recent[9].At != 13 ||
				result.PlayGames != 12 || result.PlayTotals.OpenedSafe != 12 {
				t.Fatalf("retention: %+v %v", result, err)
			}
			for _, groups := range []breakdown{result.ByGameMode, result.ByCapacity, result.ByLevel, result.ByRoomType, result.ByOutcome, result.BySetup} {
				sum := 0
				for _, group := range groups {
					sum += group.Games
				}
				if sum != 22 {
					t.Fatalf("lost or double counted games: %+v", groups)
				}
			}
		})
	}
}
