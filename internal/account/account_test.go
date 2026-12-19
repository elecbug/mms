package account

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func openTest(t *testing.T) storage.DB {
	t.Helper()
	db, err := storage.OpenFile(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func TestPasswordLoginAndRotation(t *testing.T) {
	ctx := t.Context()
	db := openTest(t)
	s := googleService(db)
	guest, err := s.Authenticate(ctx, "guest", Input{}, "", "")
	if err != nil || !guest.Session.Guest {
		t.Fatalf("guest: %v", err)
	}
	input := Input{Name: " Alice ", Password: "a long password"}
	grant, err := registerTest(ctx, s, input, guest.Token)
	if err != nil || grant.Token == guest.Token || grant.Session.ID == guest.Session.ID || grant.Session.Guest {
		t.Fatalf("signup: %v", err)
	}
	if _, err = s.Session(ctx, guest.Token); err != ErrSession {
		t.Fatal("rotated session is still valid")
	}
	var stored credential
	if ok, err := db.Get(ctx, nameKey("ALICE"), &stored); err != nil || !ok || len(stored.PasswordHash) != 32 || len(stored.Salt) != 16 {
		t.Fatal("credential is missing or not hashed")
	}
	input.Name = "aLiCe"
	if _, err = registerTest(ctx, s, input, ""); err != ErrTaken {
		t.Fatalf("duplicate account: %v", err)
	}
	closed := New(db, Options{SignupMode: "closed"})
	if _, err = closed.Authenticate(ctx, "signup", input, "", ""); err != ErrClosed {
		t.Fatal(err)
	}
	login, err := closed.Authenticate(ctx, "login", input, grant.Token, "")
	if err != nil || login.Session.Name != "Alice" || login.Session.ID != grant.Session.ID {
		t.Fatalf("login: %v", err)
	}
	input.Password = "wrong"
	if _, err = s.Authenticate(ctx, "login", input, login.Token, ""); err != ErrLogin {
		t.Fatal("wrong password accepted")
	}
	if _, err = s.Session(ctx, login.Token); err != nil {
		t.Fatal("failed login destroyed existing session")
	}
	if err = s.Logout(ctx, login.Token); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Session(ctx, login.Token); err != ErrSession {
		t.Fatal("logged out session was accepted")
	}
}

func TestSignupAndAttemptLimits(t *testing.T) {
	ctx := t.Context()
	s := googleService(openTest(t))
	s.options.SignupMode, s.options.InviteCode = "invite", "abCd1234"
	input := Input{Name: "지뢰고양이", Password: "가나다라마바사아자차", Invite: "abcd1234"}
	if _, err := registerTest(ctx, s, input, ""); err != ErrInvite {
		t.Fatalf("wrong invite code: %v", err)
	}
	input.Invite = "abCd1234"
	if _, err := registerTest(ctx, s, input, ""); err != nil {
		t.Fatal(err)
	}
	input.Password = "가나다라마"
	if _, err := registerTest(ctx, s, input, ""); err != ErrPassword {
		t.Fatal("password length must count runes")
	}
	for _, name := range []string{"/etc", "1", "<tag>", "Alice\nBob", "abc def"} {
		if _, err := s.Authenticate(ctx, "guest", Input{Name: name}, "", ""); err != ErrName {
			t.Fatalf("accepted %q", name)
		}
	}
	for i := 0; i < 3; i++ {
		err := s.Limit(ctx, "test", 2, time.Minute)
		if (i < 2 && err != nil) || (i == 2 && err != ErrLimit) {
			t.Fatalf("limit %d: %v", i, err)
		}
	}
}

func TestOnlyOneAccountCanClaimName(t *testing.T) {
	ctx := t.Context()
	s := googleService(openTest(t))
	ch := make(chan error, 2)
	for _, name := range []string{"ABC", "abc"} {
		go func() {
			_, err := registerTest(ctx, s, Input{Name: name, Password: "long-enough"}, "")
			ch <- err
		}()
	}
	a, b := <-ch, <-ch
	if !(a == nil && b == ErrTaken || b == nil && a == ErrTaken) {
		t.Fatalf("%v %v", a, b)
	}
}

func TestChangePasswordAndDelete(t *testing.T) {
	ctx := t.Context()
	db := openTest(t)
	s := googleService(db)
	in := Input{Name: "테스터", Password: "old password"}
	a, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Authenticate(ctx, "login", in, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Manage(ctx, "delete", Input{Password: "wrong"}, a.Token, ""); err != ErrLogin {
		t.Fatalf("wrong password allowed deletion: %v", err)
	}
	in.NewPassword = "new password"
	if err := s.Manage(ctx, "password", in, a.Token, ""); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{a.Token, b.Token} {
		if _, err := s.Session(ctx, token); err != ErrSession {
			t.Fatal("device stayed logged in")
		}
	}
	if _, err := s.Authenticate(ctx, "login", in, "", ""); err != ErrLogin {
		t.Fatal("old password still valid")
	}
	in.Password = in.NewPassword
	c, err := s.Authenticate(ctx, "login", in, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Manage(ctx, "delete", in, c.Token, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, c.Token); err != ErrSession {
		t.Fatal("deleted account session still valid")
	}
	results := map[string]Match{c.Session.ID: {Outcome: "win"}}
	if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, results) }); err != nil {
		t.Fatal(err)
	}
	var stats Stats
	if ok, err := db.Get(ctx, "mms_stats/"+a.Session.ID, &stats); err != nil || ok {
		t.Fatal("resurrected deleted user stats")
	}
	d, err := registerTest(ctx, s, in, "")
	if err != nil || d.Session.ID == a.Session.ID {
		t.Fatalf("new identity: %v", err)
	}
}

func TestNegativeBestScore(t *testing.T) {
	db, ctx := openTest(t), t.Context()
	const key = "mms_stats/test"
	if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(key, Stats{}, time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ score, best float64 }{{-30, -30}, {-60, -30}, {-2.5, -2.5}, {7, 7}} {
		record := Match{GameMode: "normal", Capacity: 4, Score: test.score, Outcome: "loss"}
		if err := db.Run(ctx, func(tx storage.Tx) error { return Record(tx, map[string]Match{"test": record}) }); err != nil {
			t.Fatal(err)
		}
		var stats Stats
		if ok, err := db.Get(ctx, key, &stats); err != nil || !ok || stats.BestScore != test.best {
			t.Fatalf("expected %.1f as best score, got %+v (%v)", test.best, stats, err)
		}
	}
}

func TestExpiredSession(t *testing.T) {
	ctx := t.Context()
	db := openTest(t)
	s := googleService(db)
	a, err := s.Authenticate(ctx, "guest", Input{}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	a.Session.ExpiresAt = time.Now().Add(-time.Second)
	// Keep the document physically present to simulate delayed TTL cleanup.
	if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(tokenKey(a.Token), a.Session, time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, a.Token); err != ErrSession {
		t.Fatal("expired session read")
	}
	if err := db.Run(ctx, a.Session.Check); err != ErrSession {
		t.Fatal("expired websocket session")
	}
}

func TestSessionLimitCountsOnlyLiveDevices(t *testing.T) {
	ctx, s := t.Context(), googleService(openTest(t))
	in := Input{Name: "Devices", Password: "several-devices"}
	secret, proof, err := receipt(ctx, s, "signup", "devices", "")
	if err != nil {
		t.Fatal(err)
	}
	in.Proof = proof
	first, err := s.Authenticate(ctx, "signup", in, "", secret)
	if err != nil {
		t.Fatal(err)
	}
	login := func() Grant {
		t.Helper()
		secret, proof, err := receipt(ctx, s, "login", "devices", "")
		if err != nil {
			t.Fatal(err)
		}
		device, err := s.Authenticate(ctx, "google", Input{Proof: proof}, "", secret)
		if err != nil {
			t.Fatal(err)
		}
		return device
	}
	loggedOut := login()
	if err := s.Logout(ctx, loggedOut.Token); err != nil {
		t.Fatal(err)
	}
	replaced := login()
	if _, err := s.Authenticate(ctx, "guest", Input{}, replaced.Token, ""); err != nil {
		t.Fatal(err)
	}
	devices := []Grant{first}
	for len(devices) < 10 {
		devices = append(devices, login())
	}
	for _, device := range devices {
		if _, err := s.Session(ctx, device.Token); err != nil {
			t.Fatal("retired sessions displaced an active device", err)
		}
	}
	if _, err := s.Authenticate(ctx, "login", in, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, first.Token); err != ErrSession {
		t.Fatal("the eleventh active device must replace the oldest session", err)
	}
	for _, device := range devices[1:] {
		if _, err := s.Session(ctx, device.Token); err != nil {
			t.Fatal("more than one session evicted", err)
		}
	}
}

func TestPasswordChangeClearsLoginWindow(t *testing.T) {
	ctx, s := t.Context(), googleService(openTest(t))
	in := Input{Name: "ChangeMe", Password: "original password", NewPassword: "changed password"}
	user, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	for range 11 {
		if err := s.Limit(ctx, "login:changeme", 12, 5*time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Manage(ctx, "password", in, user.Token, ""); err != nil {
		t.Fatal(err)
	}
	in.Password = in.NewPassword
	if _, err := s.Authenticate(ctx, "login", in, "", ""); err != nil {
		t.Fatal("could not sign in with a freshly changed password", err)
	}
}

func TestSessionMustBelongToCurrentCredential(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	in := Input{Name: "Refresh", Password: "original password", NewPassword: "changed password"}
	user, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Manage(ctx, "password", in, user.Token, ""); err != nil {
		t.Fatal(err)
	}
	// Model a request reading its session just before revocation and
	// the credential just after. The persistent account ID is unchanged.
	if err := db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(tokenKey(user.Token), user.Session, user.Session.ExpiresAt)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, user.Token); err != ErrSession {
		t.Fatal("stale session returned updated account information", err)
	}
}
