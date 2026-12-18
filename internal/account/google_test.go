package account

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
	"google.golang.org/api/idtoken"
)

func googleService(db storage.DB) *Service {
	s := New(db, Options{SignupMode: "open", GoogleClientID: "123-test.apps.googleusercontent.com"})
	s.verify = func(_ context.Context, token, audience string) (*idtoken.Payload, error) {
		sub, nonce, valid := strings.Cut(token, "|")
		if !valid || audience != s.options.GoogleClientID {
			return nil, errors.New("invalid signature")
		}
		return &idtoken.Payload{Subject: sub, Issuer: "https://accounts.google.com", Audience: audience,
			IssuedAt: time.Now().Unix(), Expires: time.Now().Add(time.Hour).Unix(),
			Claims: map[string]any{"email": sub + "@gmail.com", "email_verified": true, "nonce": nonce}}, nil
	}
	return s
}
func receipt(ctx context.Context, s *Service, intent, sub, token string) (string, string, error) {
	secret, nonce, err := s.BeginGoogle(ctx, intent, token)
	if err != nil {
		return "", "", err
	}
	check, err := s.VerifyGoogle(ctx, Input{Intent: intent, Credential: sub + "|" + nonce}, token, secret)
	return secret, check.Proof, err
}
func registerTest(ctx context.Context, s *Service, in Input, token string) (Grant, error) {
	secret, proof, err := receipt(ctx, s, "signup", randomID(), token)
	if err != nil {
		return Grant{}, err
	}
	in.Proof = proof
	return s.Authenticate(ctx, "signup", in, token, secret)
}

func TestGoogleRequiredAndClaims(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	in := Input{Name: "Alice", Password: "long-password"}
	if _, err := New(db, Options{SignupMode: "open"}).Authenticate(ctx, "signup", in, "", ""); err != ErrGoogleDisabled {
		t.Fatal(err)
	}
	s := googleService(db)
	if _, err := s.Authenticate(ctx, "signup", in, "", ""); err != ErrGoogle {
		t.Fatal("password-only signup", err)
	}
	if _, _, err := receipt(ctx, s, "login", "unknown", ""); err != ErrGoogleUnknown {
		t.Fatal("login created a new player", err)
	}
	secret, nonce, err := s.BeginGoogle(ctx, "signup", "")
	if err != nil {
		t.Fatal(err)
	}
	in.Intent, in.Credential = "signup", "bad"
	verify := func() error { _, err := s.VerifyGoogle(ctx, in, "", secret); return err }
	if err := verify(); err != ErrGoogle {
		t.Fatal("bad signature", err)
	}
	in.Credential = "valid|" + nonce
	validate := s.verify
	for name, change := range map[string]func(*idtoken.Payload){
		"issuer":      func(p *idtoken.Payload) { p.Issuer = "bad" },
		"audience":    func(p *idtoken.Payload) { p.Audience = "other-client" },
		"expired":     func(p *idtoken.Payload) { p.Expires = time.Now().Unix() - 1 },
		"old":         func(p *idtoken.Payload) { p.IssuedAt = time.Now().Add(-11 * time.Minute).Unix() },
		"future":      func(p *idtoken.Payload) { p.IssuedAt = time.Now().Add(2 * time.Minute).Unix() },
		"nonce":       func(p *idtoken.Payload) { p.Claims["nonce"] = "wrong" },
		"subject":     func(p *idtoken.Payload) { p.Subject = "" },
		"third-party": func(p *idtoken.Payload) { p.Claims["email"] = "example@example.org" },
		"unverified":  func(p *idtoken.Payload) { p.Claims["email_verified"] = false },
		"email":       func(p *idtoken.Payload) { p.Claims["email"] = "bad" },
	} {
		t.Run(name, func(t *testing.T) {
			s.verify = func(ctx context.Context, token, audience string) (*idtoken.Payload, error) {
				p, err := validate(ctx, token, audience)
				change(p)
				return p, err
			}
			if err := verify(); err != ErrGoogle && err != ErrGoogleEmail {
				t.Fatal("bad claim accepted", err)
			}
		})
	}
	s.verify = func(ctx context.Context, token, audience string) (*idtoken.Payload, error) {
		p, err := validate(ctx, token, audience)
		p.Claims["email"] = "Test@example.org"
		p.Claims["hd"] = "example.org"
		return p, err
	}
	result, err := s.VerifyGoogle(ctx, in, "", secret)
	if err != nil || result.Email != "test@example.org" {
		t.Fatalf("Workspace account: %v", err)
	}
	if err := verify(); err != ErrGoogleExpired {
		t.Fatal("verified a nonce twice", err)
	}
	in.Proof = result.Proof
	if _, err := s.Authenticate(ctx, "google", in, "", secret); err != ErrGoogleExpired {
		t.Fatal("changed intent", err)
	}
	if _, err := s.Authenticate(ctx, "signup", in, "another", secret); err != ErrGoogleExpired {
		t.Fatal("wrong browser", err)
	}
	if _, err := s.Authenticate(ctx, "signup", in, "", secret); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, "signup", in, "", secret); err != ErrGoogleExpired {
		t.Fatal("reused proof", err)
	}
	if _, _, err := receipt(ctx, s, "signup", "secondsubject", ""); err != ErrGoogleTaken {
		t.Fatal("duplicate verified email", err)
	}
}

func TestLegacyMembersAndRecovery(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	legacy := credential{Identity: Identity{ID: randomID(), Name: "OldUser"}}
	password := "previous password"
	if err := s.setPassword(ctx, &legacy, password); err != nil {
		t.Fatal(err)
	}
	if err := db.Run(ctx, func(tx storage.Tx) error { return tx.Put(nameKey(legacy.Name), legacy, time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	login := func() Grant {
		g, err := s.Authenticate(ctx, "login", Input{Name: legacy.Name, Password: password}, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	first, other := login(), login()
	if first.Session.Google || first.Session.Language != "auto" {
		t.Fatal("unexpected migration")
	}
	s.options.SignupMode = "closed"
	secret, proof, err := receipt(ctx, s, "link", "first", first.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Manage(ctx, "link", Input{Proof: proof, Password: "wrong"}, first.Token, secret); err != ErrLogin {
		t.Fatal(err)
	}
	if err = s.Manage(ctx, "link", Input{Proof: proof, Password: password}, first.Token, secret); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Session(ctx, other.Token); err != ErrSession {
		t.Fatal("other session survived")
	}
	session, err := s.Session(ctx, first.Token)
	if err != nil || !session.Google || !session.HasPassword {
		t.Fatal("link did not update credentials", err)
	}
	if err = s.SetLanguage(ctx, first.Token, "en"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = receipt(ctx, s, "recover", "unknown", first.Token); err != ErrGoogleUnknown {
		t.Fatal(err)
	}
	oldSecret, oldProof, err := receipt(ctx, s, "recover", "first", "")
	if err != nil {
		t.Fatal(err)
	}
	secret, proof, err = receipt(ctx, s, "link", "second", first.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Manage(ctx, "link", Input{Proof: proof, Password: password}, first.Token, secret); err != nil {
		t.Fatal(err)
	}
	reset := Input{Proof: oldProof, NewPassword: "changed password"}
	if err = s.Manage(ctx, "reset", reset, "", oldSecret); err != ErrGoogleUnknown {
		t.Fatal("old subject reset", err)
	}
	if _, _, err = receipt(ctx, s, "login", "first", ""); err != ErrGoogleUnknown {
		t.Fatal("old subject logged in", err)
	}
	secret, proof, err = receipt(ctx, s, "login", "second", "")
	if err != nil {
		t.Fatal(err)
	}
	google, err := s.Authenticate(ctx, "google", Input{Proof: proof}, "", secret)
	if err != nil || google.Session.ID != legacy.ID || google.Session.Language != "en" {
		t.Fatal("Google login or language", err)
	}
	preSecret, preProof, err := receipt(ctx, s, "recover", "second", "")
	if err != nil {
		t.Fatal(err)
	}
	secret, reset.Proof, err = receipt(ctx, s, "recover", "second", "")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Manage(ctx, "reset", reset, "", secret); err != nil {
		t.Fatal(err)
	}
	if err = s.Manage(ctx, "reset", reset, "", secret); err != ErrGoogleExpired {
		t.Fatal("replayed reset", err)
	}
	reset.Proof = preProof
	if err = s.Manage(ctx, "reset", reset, "", preSecret); err != ErrGoogleExpired {
		t.Fatal("stale reset", err)
	}
	for _, token := range []string{first.Token, google.Token} {
		if _, err = s.Session(ctx, token); err != ErrSession {
			t.Fatal("did not revoke all devices")
		}
	}
	if _, err = s.Authenticate(ctx, "login", Input{Name: legacy.Name, Password: password}, "", ""); err != ErrLogin {
		t.Fatal("old password works")
	}
	password = reset.NewPassword
	member := login()
	if member.Session.Language != "en" {
		t.Fatal("reset lost language")
	}
	secret, proof, err = receipt(ctx, s, "delete", "second", member.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Manage(ctx, "delete", Input{Proof: proof}, member.Token, secret); err != nil {
		t.Fatal(err)
	}
	if _, _, err = receipt(ctx, s, "login", "second", ""); err != ErrGoogleUnknown {
		t.Fatal("binding survived deletion", err)
	}
	s.options.SignupMode = "open"
	if _, _, err = receipt(ctx, s, "signup", "second", ""); err != nil {
		t.Fatal("identity cannot be reused", err)
	}
}

func TestGoogleOnlyPasswordSetup(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	c := credential{Identity: Identity{ID: randomID(), Name: "NoPassword"}, GoogleKey: "mms_google/" + digest("previous")}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		if err := tx.Put(c.GoogleKey, c.Identity, time.Time{}); err != nil {
			return err
		}
		return tx.Put(nameKey(c.Name), c, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	secret, proof, err := receipt(ctx, s, "login", "previous", "")
	if err != nil {
		t.Fatal(err)
	}
	grant, err := s.Authenticate(ctx, "google", Input{Proof: proof}, "", secret)
	if err != nil || !grant.Session.Google || grant.Session.HasPassword {
		t.Fatal("legacy login", err)
	}
	secret, proof, err = receipt(ctx, s, "recover", "previous", grant.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Manage(ctx, "reset", Input{Proof: proof, NewPassword: "new-password"}, grant.Token, secret); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Authenticate(ctx, "login", Input{Name: c.Name, Password: "new-password"}, "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentGoogleBindingAndReset(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			var a, b storage.DB
			if backend == "file" {
				a = openTest(t)
				b = a
			} else {
				if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
					t.Skip("requires a Firestore emulator")
				}
				project := "demo-mms-" + digest(randomID())[:10]
				connect := func() storage.DB {
					db, err := storage.OpenFirestore(ctx, project, "mms-game")
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { db.Close() })
					return db
				}
				a, b = connect(), connect()
			}
			first, second := googleService(a), googleService(b)
			type outcome struct {
				grant Grant
				err   error
			}
			results := make(chan outcome, 2)
			start := make(chan struct{})
			for i, svc := range []*Service{first, second} {
				secret, proof, err := receipt(ctx, svc, "signup", "shared", "")
				if err != nil {
					t.Fatal(err)
				}
				go func() {
					<-start
					g, e := svc.Authenticate(ctx, "signup", Input{Name: []string{"Alice", "Bob"}[i], Password: "old-password", Proof: proof}, "", secret)
					results <- outcome{g, e}
				}()
			}
			close(start)
			x, y := <-results, <-results
			if x.err != nil {
				x, y = y, x
			}
			if x.err != nil || y.err != ErrGoogleTaken {
				t.Fatalf("duplicate link: %v, %v", x.err, y.err)
			}
			if err := second.SetLanguage(ctx, x.grant.Token, "ko"); err != nil {
				t.Fatal(err)
			}
			reloaded, err := first.Session(ctx, x.grant.Token)
			if err != nil || reloaded.Language != "ko" {
				t.Fatal("language not shared", err)
			}
			secret, proof, err := receipt(ctx, first, "recover", "shared", "")
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 2)
			for _, svc := range []*Service{first, second} {
				go func() { done <- svc.Manage(ctx, "reset", Input{Proof: proof, NewPassword: "new-password"}, "", secret) }()
			}
			err1, err2 := <-done, <-done
			if err1 != nil {
				err1, err2 = err2, err1
			}
			if err1 != nil || err2 != ErrGoogleExpired {
				t.Fatalf("duplicate reset: %v, %v", err1, err2)
			}
			if _, err := second.Session(ctx, x.grant.Token); err != ErrSession {
				t.Fatal("remote session still valid")
			}
			testCompetingFirstLink(t, ctx, first, second)
		})
	}
}

// Both tabs verify an unclaimed account before either commits the link.
// Only one existing identity may acquire the Google subject and email.
func testCompetingFirstLink(t *testing.T, ctx context.Context, first, second *Service) {
	t.Helper()
	const password = "old-user-password"
	names := []string{"FirstCat", "SecondCat"}
	var attempts []func() error
	for i, s := range []*Service{first, second} {
		c := credential{Identity: Identity{ID: randomID(), Name: names[i]}}
		if err := s.setPassword(ctx, &c, password); err != nil {
			t.Fatal(err)
		}
		if err := s.db.Run(ctx, func(tx storage.Tx) error {
			if err := tx.Put(nameKey(c.Name), c, time.Time{}); err != nil {
				return err
			}
			return tx.Put("mms_stats/"+c.ID, Stats{}, time.Time{})
		}); err != nil {
			t.Fatal(err)
		}
		secret, nonce, err := s.BeginGoogle(ctx, "login", "")
		if err != nil {
			t.Fatal(err)
		}
		check, err := s.VerifyGoogle(ctx, Input{Intent: "login", OfferLink: true, Credential: "contested|" + nonce}, "", secret)
		if err != nil || !check.Unlinked {
			t.Fatal("expected a first-link offer", err)
		}
		attempts = append(attempts, func() error {
			_, err := s.Authenticate(ctx, "link-login", Input{Name: c.Name, Password: password, Proof: check.Proof}, "", secret)
			return err
		})
	}
	results := make(chan error, 2)
	for _, attempt := range attempts {
		go func() { results <- attempt() }()
	}
	x, y := <-results, <-results
	if x != nil {
		x, y = y, x
	}
	if x != nil || y != ErrGoogleTaken {
		t.Fatalf("first links returned %v, %v", x, y)
	}
	owned := 0
	for _, name := range names {
		account, err := first.Authenticate(ctx, "login", Input{Name: name, Password: password}, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if account.Session.Google {
			owned++
		}
	}
	if owned != 1 {
		t.Fatalf("got %d owners for a single Google identity", owned)
	}
}

func TestLinkOnSignIn(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	s.options.SignupMode = "closed"
	const password = "legacy-password"
	legacy := credential{Identity: Identity{ID: randomID(), Name: "Unlinked", Avatar: Avatar{Hat: "mint"}}, Language: "en"}
	if err := s.setPassword(ctx, &legacy, password); err != nil {
		t.Fatal(err)
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		if err := tx.Put(nameKey(legacy.Name), legacy, time.Time{}); err != nil {
			return err
		}
		return tx.Put("mms_stats/"+legacy.ID, Stats{Wins: 5, BestScore: 97.5}, time.Time{})
	}); err != nil {
		t.Fatal(err)
	}
	old, err := s.Authenticate(ctx, "login", Input{Name: legacy.Name, Password: password}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	guest, err := s.Authenticate(ctx, "guest", Input{}, "", "")
	if err != nil {
		t.Fatal(err)
	}

	verify := func(sub, token string) (string, GoogleCheck) {
		t.Helper()
		secret, nonce, err := s.BeginGoogle(ctx, "login", token)
		if err != nil {
			t.Fatal(err)
		}
		check, err := s.VerifyGoogle(ctx, Input{Intent: "login", OfferLink: true, Credential: sub + "|" + nonce}, token, secret)
		if err != nil {
			t.Fatal(err)
		}
		return secret, check
	}
	secret, check := verify("pending", guest.Token)
	if !check.Unlinked || check.Name != "" || check.Email != "pending@gmail.com" || check.Proof == "" {
		t.Fatal("missing link offer")
	}
	if _, err := s.Session(ctx, old.Token); err != nil {
		t.Fatal("offer changed session", err)
	}
	input := Input{Name: legacy.Name, Password: password, Proof: check.Proof}
	if _, err := s.Authenticate(ctx, "google", input, guest.Token, secret); err != ErrGoogleExpired {
		t.Fatal("linked without consent", err)
	}
	if err := s.Manage(ctx, "reset", Input{Proof: check.Proof, NewPassword: "other-passwd"}, guest.Token, secret); err != ErrGoogleExpired {
		t.Fatal("reset using link offer", err)
	}
	if _, err := s.Authenticate(ctx, "link-login", input, "", secret); err != ErrGoogleExpired {
		t.Fatal("wrong cookie session", err)
	}
	input.Password = "incorrect"
	if _, err := s.Authenticate(ctx, "link-login", input, guest.Token, secret); err != ErrLogin {
		t.Fatal("wrong password", err)
	}
	if _, _, err := receipt(ctx, s, "recover", "pending", ""); err != ErrGoogleUnknown {
		t.Fatal("bound before consent", err)
	}
	input.Password = password
	linked, err := s.Authenticate(ctx, "link-login", input, guest.Token, secret)
	if err != nil || !linked.Session.Google || linked.Session.ID != legacy.ID || linked.Session.Language != "en" || linked.Session.Avatar != legacy.Avatar {
		t.Fatal("link failed or replaced existing identity", err)
	}
	stats, err := s.Stats(ctx, linked.Session)
	if err != nil || stats.Wins != 5 || stats.BestScore != 97.5 {
		t.Fatal("lost stats", err)
	}
	for _, token := range []string{old.Token, guest.Token} {
		if _, err := s.Session(ctx, token); err != ErrSession {
			t.Fatal("old session not revoked", err)
		}
	}
	if _, err := s.Authenticate(ctx, "link-login", input, guest.Token, secret); err != ErrGoogleExpired {
		t.Fatal("replayed offer", err)
	}
	secret, check = verify("different", "")
	input.Proof = check.Proof
	if _, err := s.Authenticate(ctx, "link-login", input, "", secret); err != ErrGoogleLinked {
		t.Fatal("unexpected replacement", err)
	}
	secret, check = verify("pending", "")
	if check.Unlinked || check.Name != legacy.Name {
		t.Fatal("known subject not found")
	}
	if _, err := s.Authenticate(ctx, "link-login", Input{Name: legacy.Name, Password: password, Proof: check.Proof}, "", secret); err != ErrGoogleExpired {
		t.Fatal("login used as link", err)
	}
	actual, err := s.Authenticate(ctx, "google", Input{Proof: check.Proof}, "", secret)
	if err != nil || actual.Session.ID != legacy.ID {
		t.Fatal("linked sign-in failed", err)
	}
}
