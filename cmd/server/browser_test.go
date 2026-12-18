package main

import (
	"os"
	"strings"
	"testing"

	"github.com/elecbug/mms/tests/identity"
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
	if err := serve(cfg); err != nil {
		t.Fatal(err)
	}
}
