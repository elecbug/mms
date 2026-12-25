package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
	"golang.org/x/crypto/argon2"
)

// Compiled only into the Playwright test binary. Never use a real database,
// a public listener or production OAuth credentials with the fixture.
func TestBrowserServer(t *testing.T) {
	if os.Getenv("MMS_BROWSER_FIXTURE") != "1" {
		t.Skip("run via tests/browser.cjs")
	}
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cfg.addr, "127.0.0.1:") || cfg.server.CloudRun ||
		!strings.HasPrefix(cfg.project, "demo-mms-") ||
		(cfg.backend == "firestore" && os.Getenv("FIRESTORE_EMULATOR_HOST") == "") ||
		(cfg.backend == "file" && !strings.HasPrefix(cfg.path, os.TempDir()+"/mms-browser-")) {
		t.Fatal("browser fixture restricted to disposable local storage")
	}
	if cfg.server.Account.GoogleClientID != "" {
		cfg.server.Account.VerifyGoogle = identity.Verify
	}
	if os.Getenv("MMS_BROWSER_LEGACY") == "1" {
		seedLegacyPlayers(t, cfg)
	}
	if err := serve(cfg); err != nil {
		t.Fatal(err)
	}
}

// Exercise real password-only records from the pre-Google schema without
// exposing a registration bypass or a test-only HTTP endpoint.
func seedLegacyPlayers(t *testing.T, cfg config) {
	t.Helper()
	ctx := t.Context()
	var db storage.DB
	var err error
	if cfg.backend == "file" {
		db, err = storage.OpenFile(cfg.path)
	} else {
		db, err = storage.OpenFirestore(ctx, cfg.project, cfg.database)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, name := range []string{"LegacyCat", "OldPlayer", "QuickCat"} {
		id := rand.Text()
		salt := make([]byte, 16)
		rand.Read(salt)
		user := struct {
			ID, Name           string
			Salt, PasswordHash []byte
		}{id, name, salt, argon2.IDKey([]byte("legacy-cat-secret"), salt, 2, 19*1024, 1, 32)}
		key := fmt.Sprintf("mms_names/%x", sha256.Sum256([]byte(strings.ToLower(name))))
		stats := account.Stats{Wins: 12, Losses: 3, BestScore: 35145.6, Recent: []account.Match{
			{At: time.Now().UnixMilli(), Opponent: "Tiger", Outcome: "win", Score: 26780.6, OtherScore: 33, Reason: "score"},
			{At: time.Now().Add(-time.Hour).UnixMilli(), Opponent: "Blue", GameMode: "normal", Capacity: 2, Outcome: "loss", Score: -30, OtherScore: 17, Reason: "score"},
		}}
		if name == "QuickCat" {
			// Private wins put the lifetime total above 1,000. The tenth live
			// quick win should earn both the final win reward and the trophy.
			stats = account.Stats{
				Wins: 1090, Losses: 1,
				Scores: account.ScoreSummary{Games: 1091, Wins: 1090, Losses: 1},
				ByRoomType: map[string]account.ScoreSummary{
					"quick":  {Games: 991, Wins: 990, Losses: 1},
					"create": {Games: 100, Wins: 100},
				},
			}
		}
		if err := db.Run(ctx, func(tx storage.Tx) error {
			var existing struct{ ID string }
			if found, err := tx.Get(key, &existing); err != nil || found {
				return err
			}
			if err := tx.Put(key, user, time.Time{}); err != nil {
				return err
			}
			return tx.Put("mms_stats/"+id, stats, time.Time{})
		}); err != nil {
			t.Fatal(err)
		}
	}
}
