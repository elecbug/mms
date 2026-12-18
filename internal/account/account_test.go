package account

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
	"google.golang.org/api/idtoken"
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
	s := New(db, Options{SignupMode: "open"})
	guest, err := s.Authenticate(ctx, "guest", Input{}, "", "")
	if err != nil || !guest.Session.Guest {
		t.Fatalf("guest: %v", err)
	}
	input := Input{Name: " Alice ", Password: "a long password"}
	grant, err := s.Authenticate(ctx, "signup", input, guest.Token, "")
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
	if _, err = s.Authenticate(ctx, "signup", input, "", ""); err != ErrTaken {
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
	s := New(openTest(t), Options{SignupMode: "invite", InviteCode: "abCd1234"})
	input := Input{Name: "지뢰고양이", Password: "가나다라마바사아자차", Invite: "abcd1234"}
	if _, err := s.Authenticate(ctx, "signup", input, "", ""); err != ErrInvite {
		t.Fatalf("wrong invite code: %v", err)
	}
	input.Invite = "abCd1234"
	if _, err := s.Authenticate(ctx, "signup", input, "", ""); err != nil {
		t.Fatal(err)
	}
	input.Password = "가나다라마"
	if _, err := s.Authenticate(ctx, "signup", input, "", ""); err != ErrPassword {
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

func TestGoogleIdentityAndNonce(t *testing.T) {
	ctx := t.Context()
	s := New(openTest(t), Options{SignupMode: "open", GoogleClientID: "123-test.apps.googleusercontent.com"})
	nonce := GoogleNonce()
	payload := &idtoken.Payload{Subject: "google-subject", Issuer: "https://accounts.google.com", Audience: s.options.GoogleClientID,
		IssuedAt: time.Now().Unix(), Expires: time.Now().Add(time.Hour).Unix(), Claims: map[string]any{"nonce": nonce}}
	s.verify = func(_ context.Context, credential, audience string) (*idtoken.Payload, error) {
		if credential != "valid" || audience != s.options.GoogleClientID {
			return nil, errors.New("rejected signature")
		}
		return payload, nil
	}
	input := Input{Credential: "bad"}
	google := func() (Grant, error) { return s.Authenticate(ctx, "google", input, "", nonce) }
	if _, err := google(); err != ErrGoogle {
		t.Fatal("accepted invalid signature")
	}
	input.Credential = "valid"
	payload.Issuer = "bad"
	if _, err := google(); err != ErrGoogle {
		t.Fatal("accepted untrusted issuer")
	}
	payload.Issuer = "accounts.google.com"
	payload.Audience = "other-client"
	if _, err := google(); err != ErrGoogle {
		t.Fatal("accepted token for another application")
	}
	payload.Audience = s.options.GoogleClientID
	payload.IssuedAt = time.Now().Add(-11 * time.Minute).Unix()
	if _, err := google(); err != ErrGoogle {
		t.Fatal("accepted old proof of identity")
	}
	payload.IssuedAt = time.Now().Unix()
	payload.Claims["nonce"] = "bad"
	if _, err := google(); err != ErrGoogle {
		t.Fatal("accepted invalid nonce")
	}
	payload.Claims["nonce"] = nonce
	if _, err := google(); err != ErrGoogleName {
		t.Fatalf("nickname prompt: %v", err)
	}
	input.Name = "Gamer"
	grant, err := google()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := google(); err != ErrGoogle {
		t.Fatal("nonce was reused")
	}
	nonce = GoogleNonce()
	payload.Claims["nonce"] = nonce
	s.options.SignupMode = "closed"
	input.Name = ""
	login, err := google()
	if err != nil || grant.Session.ID != login.Session.ID || login.Session.Name != "Gamer" {
		t.Fatalf("returning subject: %v", err)
	}
	if _, err := s.Authenticate(ctx, "login", Input{Name: "Gamer"}, "", ""); err != ErrLogin {
		t.Fatal("empty password authenticated a Google account")
	}
	remove := func() error { return s.Manage(ctx, "delete", input, login.Token, nonce) }
	if err := remove(); err != ErrGoogle {
		t.Fatalf("reused login token for deletion: %v", err)
	}
	nonce = GoogleNonce()
	payload.Claims["nonce"] = nonce
	payload.Subject = "other-google-user"
	if err := remove(); err != ErrGoogle {
		t.Fatalf("another subject authorized deletion: %v", err)
	}
	payload.Subject = "google-subject"
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{grant.Token, login.Token} {
		if _, err := s.Session(ctx, token); err != ErrSession {
			t.Fatal("Google session survived deletion")
		}
	}
	if _, err := google(); err != ErrGoogle {
		t.Fatal("nonce used for deletion was accepted again")
	}
	nonce = GoogleNonce()
	payload.Claims["nonce"] = nonce
	if _, err := google(); err != ErrClosed {
		t.Fatalf("deleted Google identity was still linked: %v", err)
	}
	s.options.SignupMode = "open"
	input.Name = "Gamer"
	fresh, err := google()
	if err != nil || fresh.Session.ID == grant.Session.ID {
		t.Fatalf("failed to register a new identity: %v", err)
	}
}

func TestOnlyOneAccountCanClaimName(t *testing.T) {
	ctx := t.Context()
	s := New(openTest(t), Options{SignupMode: "open"})
	ch := make(chan error, 2)
	for _, name := range []string{"ABC", "abc"} {
		go func() {
			_, err := s.Authenticate(ctx, "signup", Input{Name: name, Password: "long-enough"}, "", "")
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
	s := New(db, Options{SignupMode: "open"})
	in := Input{Name: "테스터", Password: "old password"}
	a, err := s.Authenticate(ctx, "signup", in, "", "")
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
	d, err := s.Authenticate(ctx, "signup", in, "", "")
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
	s := New(db, Options{SignupMode: "open"})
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
