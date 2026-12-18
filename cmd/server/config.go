package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/transport"
)

type config struct {
	addr     string
	backend  string
	path     string
	project  string
	database string
	server   transport.Options
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func loadConfig() (config, error) {
	cloud := os.Getenv("K_SERVICE") != ""
	c := config{
		addr:     env("ADDR", ":8080"),
		backend:  env("MMS_DB_BACKEND", "file"),
		path:     env("MMS_DB_PATH", "var/mms.db"),
		project:  os.Getenv("GOOGLE_CLOUD_PROJECT"),
		database: env("MMS_FIRESTORE_DATABASE", "mms-game"),
		server: transport.Options{
			CloudRun: cloud, Game: game.DefaultConfig(),
			Account: account.Options{
				SignupMode:     env("MMS_SIGNUP_MODE", "open"),
				InviteCode:     os.Getenv("MMS_INVITE_CODE"),
				GoogleClientID: os.Getenv("MMS_GOOGLE_CLIENT_ID"),
				AdminID:        os.Getenv("MMS_ADMIN_ID"),
			},
		},
	}
	if port := os.Getenv("PORT"); port != "" || cloud {
		n, err := strconv.ParseUint(env("PORT", "8080"), 10, 16)
		if err != nil || n == 0 {
			return c, errors.New("PORT must be between 1 and 65535")
		}
		c.addr = fmt.Sprintf(":%d", n)
	}
	secure, err := strconv.ParseBool(env("MMS_SECURE_COOKIES", strconv.FormatBool(cloud)))
	if err != nil {
		return c, errors.New("invalid MMS_SECURE_COOKIES")
	}
	c.server.SecureCookies = secure
	if cloud && (!secure || c.backend != "firestore" || os.Getenv("FIRESTORE_EMULATOR_HOST") != "") {
		return c, errors.New("Cloud Run requires Firestore and secure cookies without an emulator")
	}
	switch c.backend {
	case "file":
	case "firestore":
		if c.project == "" {
			return c, errors.New("GOOGLE_CLOUD_PROJECT is required for Firestore")
		}
		if c.database != "(default)" && (!regexp.MustCompile(`^[a-z][a-z0-9-]{2,61}[a-z0-9]$`).MatchString(c.database) ||
			regexp.MustCompile(`^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$`).MatchString(c.database)) {
			return c, errors.New("invalid MMS_FIRESTORE_DATABASE")
		}
	default:
		return c, errors.New("MMS_DB_BACKEND must be file or firestore")
	}
	if err := c.server.Account.Validate(); err != nil {
		return c, err
	}
	g := &c.server.Game
	for key, target := range map[string]*int{"BOARD_WIDTH": &g.Width, "BOARD_HEIGHT": &g.Height, "MINE_COUNT": &g.MineCount} {
		v, err := strconv.Atoi(env(key, strconv.Itoa(*target)))
		if err != nil {
			return c, fmt.Errorf("invalid %s", key)
		}
		*target = v
	}
	for key, target := range map[string]*float64{"SCORE_RATE": &g.ScoreRate, "CELL_BONUS": &g.CellBonus} {
		v, err := strconv.ParseFloat(env(key, fmt.Sprint(*target)), 64)
		if err != nil {
			return c, fmt.Errorf("invalid %s", key)
		}
		*target = v
	}
	for key, target := range map[string]*time.Duration{"IDLE_AFTER": &g.IdleAfter, "DISCONNECT_GRACE": &g.DisconnectGrace} {
		v, err := strconv.ParseFloat(env(key, fmt.Sprint(target.Seconds())), 64)
		if err != nil || math.IsNaN(v) || v < 1 || v > 3600 {
			return c, fmt.Errorf("invalid %s", key)
		}
		*target = time.Duration(v * float64(time.Second))
	}
	return c, g.Validate()
}
