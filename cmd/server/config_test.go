package main

import "testing"

func cleanEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"K_SERVICE", "PORT", "ADDR", "MMS_DB_BACKEND", "MMS_DB_PATH",
		"GOOGLE_CLOUD_PROJECT", "MMS_FIRESTORE_DATABASE", "FIRESTORE_EMULATOR_HOST",
		"MMS_SECURE_COOKIES", "MMS_SIGNUP_MODE", "MMS_INVITE_CODE", "MMS_GOOGLE_CLIENT_ID", "MMS_ADMIN_ID",
		"BOARD_WIDTH", "BOARD_HEIGHT", "MINE_COUNT", "SCORE_RATE", "CELL_BONUS", "IDLE_AFTER", "DISCONNECT_GRACE",
	} {
		t.Setenv(name, "")
	}
}

func TestConfig(t *testing.T) {
	cleanEnvironment(t)
	c, err := loadConfig()
	if err != nil || c.addr != ":8080" || c.backend != "file" || c.path != "var/mms.db" ||
		c.server.Game.CellBonus != 1 || c.server.Account.AdminID != "" {
		t.Fatalf("%+v: %v", c, err)
	}
	t.Setenv("CELL_BONUS", "0")
	t.Setenv("ADDR", "127.0.0.1:9000")
	t.Setenv("PORT", "8888")
	c, err = loadConfig()
	if err != nil || c.addr != ":8888" || c.server.Game.CellBonus != 0 {
		t.Fatalf("%+v: %v", c, err)
	}
	t.Setenv("K_SERVICE", "multiminesweeper")
	if _, err := loadConfig(); err == nil {
		t.Fatal("ephemeral production data accepted")
	}
	t.Setenv("MMS_DB_BACKEND", "firestore")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "demo-mms")
	const adminID = "AbC-deF_01234567"
	t.Setenv("MMS_ADMIN_ID", adminID)
	c, err = loadConfig()
	if err != nil || !c.server.SecureCookies || c.database != "mms-game" || c.server.Account.AdminID != adminID {
		t.Fatalf("%+v: %v", c, err)
	}
	t.Setenv("MMS_FIRESTORE_DATABASE", "mms")
	if _, err := loadConfig(); err == nil {
		t.Fatal("short database ID accepted")
	}
	t.Setenv("MMS_FIRESTORE_DATABASE", "mms-game")
	t.Setenv("MMS_SECURE_COOKIES", "false")
	if _, err := loadConfig(); err == nil {
		t.Fatal("insecure cookies on Cloud Run")
	}
}

func TestInvalidConfig(t *testing.T) {
	for key, value := range map[string]string{
		"PORT": "0", "MMS_DB_BACKEND": "mysql", "BOARD_WIDTH": "9999", "BOARD_HEIGHT": "3", "MINE_COUNT": "135", "SCORE_RATE": "NaN", "CELL_BONUS": "-1",
		"IDLE_AFTER": "8s", "DISCONNECT_GRACE": "+Inf", "MMS_SECURE_COOKIES": "maybe", "MMS_SIGNUP_MODE": "invite", "MMS_GOOGLE_CLIENT_ID": "broken",
		"MMS_ADMIN_ID": "admin",
	} {
		t.Run(key, func(t *testing.T) {
			cleanEnvironment(t)
			t.Setenv(key, value)
			if _, err := loadConfig(); err == nil {
				t.Errorf("%s=%s accepted", key, value)
			}
		})
	}
}
