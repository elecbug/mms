package account

import (
	"context"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func TestMemberProfilePaths(t *testing.T) {
	ctx := t.Context()
	s, admin, reader := announcementAccounts(t)
	seedPreviousGrant(t, s.db, reader.Session)
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		other := Stats{Coins: new(23), Wins: 81, Inventory: Inventory{"wins200": {GrantedAt: 1}}}
		return tx.Put("mms_stats/"+admin.Session.ID, other, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	for _, caller := range []Grant{reader, admin} {
		session, profile, err := s.MemberProfile(ctx, caller.Token)
		want, readErr := s.Stats(ctx, caller.Session)
		if err != nil || readErr != nil || session.ID != caller.Session.ID || !reflect.DeepEqual(profile, want) {
			t.Fatal("batched and direct profile disagreed", err, readErr)
		}
	}
	wrong := reader.Session.sessionPaths()
	wrong.stats = admin.Session.sessionPaths().stats
	s.hints.remember(reader.Session.key, wrong)
	_, profile, err := s.MemberProfile(ctx, reader.Token)
	if err != nil || profile.Coins == nil || *profile.Coins != 100 || profile.Wins != 0 || len(profile.Inventory) != 0 {
		t.Fatal("retained part of a discarded profile", err)
	}
	guest, err := s.Authenticate(ctx, "guest", Input{Name: "Guest"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		return tx.Delete(reader.Session.sessionPaths().stats)
	}); err != nil {
		t.Fatal(err)
	}
	s.hints.remember(reader.Session.key, wrong)
	for _, token := range []string{reader.Token, guest.Token} {
		if session, stats, err := s.MemberProfile(ctx, token); err != ErrSession || session.ID != "" || stats.Coins != nil {
			t.Fatal("returned data for missing profile or guest", err)
		}
	}
}

func TestAIStatsSeparateFromPlayerResults(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	// One more quick win would otherwise unlock both a streak and a win reward.
	quick := ScoreSummary{Games: 99, Wins: 99, AverageScore: 10, BestScore: 10, LowestScore: 10, TotalScore: 990}
	before := Stats{Coins: new(37), Achievements: map[string]Achievement{}, Wins: 99, BestScore: 10, Scores: quick, ByRoomType: breakdown{"quick": quick},
		QuickStreak: 9, BestQuickStreak: 9, Recent: []Match{{At: 1, Score: 10, Outcome: "win"}},
		Wardrobe: Wardrobe{&Avatar{Hat: "blue"}}, Inventory: Inventory{"wins200": {GrantedAt: 1, Gift: "glasses:comet"}}}
	if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put("mms_stats/player", before, time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	svc := New(db, Options{})
	player := Session{Identity: Identity{ID: "player"}}
	play := func(m Match) {
		t.Helper()
		if err := db.Run(ctx, func(tx storage.Tx) error {
			return Record(tx, map[string]Match{"player": m, "deleted": m})
		}); err != nil {
			t.Fatal(err)
		}
	}
	win := Match{RoomType: "quick", GameMode: "hardcore", Capacity: 4, Level: "mega", BotCount: 2, BotLevel: 5,
		Outcome: "win", Score: 6000, Play: &Play{OpenedSafe: 40, DurationMs: 30000}}
	for i := range 10 {
		win.At = int64(i + 2)
		play(win)
	}
	play(Match{At: 12, RoomType: "quick", GameMode: "normal", Capacity: 2, Level: "easy", BotCount: 1,
		BotLevel: 1, Outcome: "loss", Score: -30, Play: &Play{MineHits: 1, DurationMs: 1000}})
	play(Match{At: 13, RoomType: "create", GameMode: "normal", Capacity: 2, Level: "easy", BotCount: 1,
		BotLevel: 1, Outcome: "draw", Score: -10.1, Play: &Play{MineHits: 1, DurationMs: 2000}})
	got, err := svc.Stats(ctx, player)
	if err != nil {
		t.Fatal(err)
	}
	ai := got.AI
	got.AI = nil
	if !reflect.DeepEqual(got, before) || len(got.Decorations(false)) != 0 {
		t.Fatalf("AI wins or losses affected human stats or rewards: %+v", got)
	}
	if ai == nil || ai.Scores != (ScoreSummary{Games: 12, Wins: 10, Losses: 1, Draws: 1, TotalScore: 59959.9,
		BestScore: 6000, LowestScore: -30, AverageScore: 4996.7}) {
		t.Fatalf("incorrect AI stats: %+v", ai)
	}
	if ai.ByBotLevel["1"] != (ScoreSummary{Games: 2, Draws: 1, Losses: 1, BestScore: -10.1, LowestScore: -30,
		TotalScore: -40.1, AverageScore: -20.1}) || ai.ByBotLevel["5"].Wins != 10 ||
		ai.ByRoomType["create"].Draws != 1 || ai.BySetup["hardcore/4/mega"].Games != 10 ||
		ai.ByLevel["easy"].Games != 2 || ai.ByOutcome["loss"].Games != 1 || ai.ByCapacity["4"].Wins != 10 ||
		ai.ByGameMode["normal"].Games != 2 || ai.PlayGames != 12 ||
		ai.PlayTotals != (Play{OpenedSafe: 400, MineHits: 2, DurationMs: 303000}) {
		t.Fatalf("wrong AI breakdown: %+v", ai)
	}
	if len(ai.Recent) != 10 || ai.Recent[0].At != 13 || ai.Recent[9].At != 4 ||
		ai.Recent[2].BotCount != 2 || ai.Recent[2].BotLevel != 5 {
		t.Fatalf("wrong AI history: %+v", ai.Recent)
	}
	play(Match{At: 14, RoomType: "quick", Outcome: "win", Score: 50})
	after, err := svc.Stats(ctx, player)
	if after.PendingPerks["quick10"] != 14 || after.PendingPerks["wins100"] != 14 {
		t.Fatal("missing simultaneous win and streak notices", after.PendingPerks)
	}
	if err != nil || !reflect.DeepEqual(after.AI, ai) || after.Wins != 100 || after.QuickStreak != 10 ||
		after.Achievements["quick10"].EarnedAt != 14 || after.Achievements["wins100"].EarnedAt != 14 ||
		after.Inventory["quick10"].GrantedAt != 0 || after.Inventory["wins100"].GrantedAt != 0 {
		t.Fatal("human match affected AI stats or lost rewards", err, after)
	}
	if found, err := db.Get(ctx, "mms_stats/deleted", &Stats{}); err != nil || found {
		t.Fatal("recording recreated a deleted profile", err)
	}
}

func TestAIStatsAcrossTenLevels(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	const key = "mms_stats/player"
	if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(key, Stats{}, time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	for level := 1; level <= 10; level++ {
		m := Match{RoomType: "quick", GameMode: "normal", Level: "normal", Capacity: 4, BotCount: 3,
			BotLevel: level, Outcome: "win", At: int64(level), Score: float64(level * 100)}
		if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, map[string]Match{"player": m}) }); err != nil {
			t.Fatal(err)
		}
	}
	var saved Stats
	if _, err := db.Get(ctx, key, &saved); err != nil {
		t.Fatal(err)
	}
	ai := saved.AI
	if ai == nil || ai.Scores.Wins != 10 || len(ai.ByBotLevel) != 10 || len(ai.Recent) != 10 {
		t.Fatalf("incomplete AI history: %+v", ai)
	}
	for i, m := range ai.Recent {
		level := 10 - i
		row := ai.ByBotLevel[strconv.Itoa(level)]
		if m.BotLevel != level || row.Wins != 1 || row.TotalScore != float64(level*100) {
			t.Fatalf("wrong level %d entry: %+v, %+v", level, m, row)
		}
	}
	if ai.soloWins() != 5 || saved.Achievements["laser"].EarnedAt != 0 {
		t.Fatal("only wins at levels 6 and above should count toward the laser glasses")
	}
}

func TestAIStatsDoNotSeedPlayerAverage(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	legacy := Stats{Wins: 5, BestScore: 200, Recent: []Match{{Score: 7, Outcome: "win"}}}
	for id, stats := range map[string]Stats{"legacy": legacy, "new": {}} {
		if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put("mms_stats/"+id, stats, time.Time{}) }); err != nil {
			t.Fatal(err)
		}
	}
	m := Match{BotCount: 1, BotLevel: 4, GameMode: "normal", Capacity: 3, Level: "hard", RoomType: "quick", Score: 9999, Outcome: "win"}
	if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, map[string]Match{"legacy": m, "new": m}) }); err != nil {
		t.Fatal(err)
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		for _, id := range []string{"legacy", "new"} {
			average, rated, err := PlayerAverage(tx, id)
			if err != nil {
				return err
			}
			if rated != (id == "legacy") || rated && average != 7 {
				t.Errorf("AI stats changed rating for %s: %v, %v", id, average, rated)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var saved Stats
	if _, err := db.Get(ctx, "mms_stats/legacy", &saved); err != nil || saved.AI == nil {
		t.Fatal("AI result missing on legacy profile", err)
	}
	saved.AI = nil
	if !reflect.DeepEqual(saved, legacy) {
		t.Fatalf("AI result rewrote old human history: %+v", saved)
	}
}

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
