package account

import (
	"context"
	"strings"
	"testing"

	"github.com/elecbug/mms/internal/storage"
	"google.golang.org/api/idtoken"
)

func googleAuth(t *testing.T, s *Service, intent, subject, token string) Grant {
	t.Helper()
	ctx := t.Context()
	secret, nonce, err := s.BeginGoogle(ctx, intent, token)
	if err != nil {
		t.Fatal(err)
	}
	check, err := s.VerifyGoogle(ctx, Input{Intent: intent, Credential: subject + "|" + nonce}, token, secret)
	if err != nil || (check.Name == "") != (intent == "signup") {
		t.Fatalf("Google %s: %+v %v", intent, check, err)
	}
	in := Input{Proof: check.Proof}
	method := "google"
	if intent == "signup" {
		method = "signup"
		in.Language, in.Avatar.Hat = "en", "mint"
		in.Wardrobe = Wardrobe{nil, {Glasses: "round"}}
	}
	g, err := s.Authenticate(ctx, method, in, token, secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, method, in, token, secret); err != ErrGoogleExpired {
		t.Fatal("reused Google receipt", err)
	}
	return g
}

func TestGoogleFirstAccount(t *testing.T) {
	ctx, db := t.Context(), openTest(t)
	s := googleService(db)
	guest, err := s.Authenticate(ctx, "guest", Input{Name: "Temporary"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	first := googleAuth(t, s, "signup", "firstplayer", guest.Token)
	member := first.Session
	if !member.Google || member.HasPassword || member.Guest || member.ID == guest.Session.ID ||
		!validName.MatchString(member.Name) || strings.Contains(member.Name, "firstplayer") || member.Name == guest.Session.Name {
		t.Fatalf("unexpected Google-only profile: %+v", member)
	}
	stats, err := s.Stats(ctx, member)
	if err != nil || len(stats.Wardrobe) != 2 || stats.Wardrobe[0] != nil || stats.Wardrobe[1] == nil || stats.Wardrobe[1].Glasses != "round" {
		t.Fatal("lost wardrobe during signup", err)
	}
	if _, err := s.Session(ctx, guest.Token); err != ErrSession {
		t.Fatal("guest session survived signup", err)
	}
	if _, err := s.Authenticate(ctx, "login", Input{Name: member.Name}, "", ""); err != ErrLogin {
		t.Fatal("empty password login", err)
	}
	if _, _, err := receipt(ctx, s, "recover", "firstplayer", ""); err != ErrSetupRequired {
		t.Fatal("password recovery bypassed initial ID setup", err)
	}
	if _, _, err := s.BeginGoogle(ctx, "setup", ""); err != ErrSession {
		t.Fatal("setup without a member session", err)
	}
	other := googleAuth(t, s, "signup", "otherplayer", "")
	if _, _, err := receipt(ctx, s, "setup", "otherplayer", first.Token); err != ErrGoogleUnknown {
		t.Fatal("verified the wrong Google owner", err)
	}
	second := googleAuth(t, s, "login", "firstplayer", "")
	if second.Session.Identity != member.Identity || second.Session.Language != "en" {
		t.Fatal("Google login lost the original member or preferences")
	}
	secret, proof, err := receipt(ctx, s, "setup", "firstplayer", first.Token)
	if err != nil {
		t.Fatal(err)
	}
	in := Input{Proof: proof, Name: "FirstCat", NewPassword: "my-new-password"}
	if _, err := s.Authenticate(ctx, "setup", in, second.Token, secret); err != ErrGoogleExpired {
		t.Fatal("setup receipt worked in a different session", err)
	}
	if err := s.Manage(ctx, "reset", in, first.Token, secret); err != ErrGoogleExpired {
		t.Fatal("setup receipt used for password reset", err)
	}
	for _, test := range []struct {
		name, password string
		want           error
	}{
		{"A", in.NewPassword, ErrName},
		{in.Name, "short", ErrPassword},
		{strings.ToLower(other.Session.Name), in.NewPassword, ErrTaken},
	} {
		try := in
		try.Name, try.NewPassword = test.name, test.password
		if _, err := s.Authenticate(ctx, "setup", try, first.Token, secret); err != test.want {
			t.Fatalf("expected %v, got %v", test.want, err)
		}
	}
	updated, err := s.Authenticate(ctx, "setup", in, first.Token, secret)
	if err != nil || updated.Session.Name != in.Name || !updated.Session.Google || !updated.Session.HasPassword ||
		updated.Session.ID != member.ID || updated.Session.Avatar.Hat != "mint" || updated.Session.Language != "en" {
		t.Fatal("failed to add a sign-in method", err)
	}
	for _, old := range []Grant{first, second} {
		if _, err := s.Session(ctx, old.Token); err != ErrSession {
			t.Fatal("stale session after setup", err)
		}
	}
	if _, _, err := s.BeginGoogle(ctx, "setup", updated.Token); err != ErrGoogle {
		t.Fatal("setup allowed a second rename", err)
	}
	byID, err := s.Authenticate(ctx, "login", Input{Name: "firstcat", Password: in.NewPassword}, "", "")
	if err != nil || byID.Session.Identity != updated.Session.Identity {
		t.Fatal("password login did not restore the member", err)
	}
	byGoogle := googleAuth(t, s, "login", "firstplayer", "")
	if byGoogle.Session.Identity != updated.Session.Identity {
		t.Fatal("Google login no longer matches the password login")
	}
	if _, _, err := receipt(ctx, s, "recover", "firstplayer", ""); err != nil {
		t.Fatal("password recovery unavailable after setup", err)
	}

	// A report under the old name still belongs to the same account, even
	// when somebody else registers the released name.
	namesake, err := registerTest(ctx, s, Input{Name: member.Name, Password: "different-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	report := ChatReport{TargetID: member.ID, TargetName: member.Name}
	report.MuteUntil = member.ExpiresAt.UnixMilli()
	if err := db.Run(ctx, report.enforce); err != nil {
		t.Fatal(err)
	}
	if err := db.Run(ctx, func(tx storage.Tx) error {
		if err := CheckChat(tx, byID.Session); err != ErrChatMuted {
			t.Fatalf("report missed the renamed player: %v", err)
		}
		return CheckChat(tx, namesake.Session)
	}); err != nil {
		t.Fatal("unrelated namesake muted", err)
	}
	pending, pendingProof, err := receipt(ctx, s, "login", "firstplayer", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Manage(ctx, "delete", Input{Password: in.NewPassword}, updated.Token, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, "google", Input{Proof: pendingProof}, "", pending); err != ErrGoogleUnknown {
		t.Fatal("old login receipt recreated a deleted account", err)
	}
	if found, err := db.Get(ctx, memberIndexKey(member.ID), new(string)); err != nil || found {
		t.Fatal("left a name pointer after deletion", err)
	}
}

func TestGoogleSignupRules(t *testing.T) {
	ctx := t.Context()
	s := googleService(openTest(t))
	in := Input{}
	if _, err := s.Authenticate(ctx, "signup", in, "", ""); err != ErrGoogle {
		t.Fatal("unverified registration", err)
	}
	if _, err := s.Authenticate(ctx, "setup", Input{Name: "Player"}, "", ""); err != ErrGoogle {
		t.Fatal("unverified setup", err)
	}
	// Resolve two simultaneous signups before either one finishes.
	a, firstProof, err := receipt(ctx, s, "signup", "invited", "")
	if err != nil {
		t.Fatal(err)
	}
	b, secondProof, err := receipt(ctx, s, "signup", "invited", "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.SignupMode, s.options.InviteCode = "invite", "MMS12345"
	in.Proof = firstProof
	if _, err := s.Authenticate(ctx, "signup", in, "", a); err != ErrInvite {
		t.Fatal("missing invitation accepted", err)
	}
	in.Invite = s.options.InviteCode
	if _, err := s.Authenticate(ctx, "signup", Input{Proof: firstProof, Invite: in.Invite, Name: "Player"}, "", a); err != ErrPassword {
		t.Fatal("accepted a login ID without a password", err)
	}
	if _, err := s.Authenticate(ctx, "signup", Input{Proof: firstProof, Invite: in.Invite, Password: "my-new-password"}, "", a); err != ErrName {
		t.Fatal("accepted a password without a login ID", err)
	}
	first, err := s.Authenticate(ctx, "signup", in, "", a)
	if err != nil || first.Session.HasPassword || !strings.HasPrefix(first.Session.Name, "Cat-") {
		t.Fatal("expected a Google-only account", err)
	}
	in.Proof = secondProof
	if _, err := s.Authenticate(ctx, "signup", in, "", b); err != ErrGoogleTaken {
		t.Fatal("duplicate signup", err)
	}
	c, pending, err := receipt(ctx, s, "signup", "newplayer", "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.SignupMode = "closed"
	if _, err := s.Authenticate(ctx, "signup", Input{Proof: pending}, "", c); err != ErrClosed {
		t.Fatal("accepted signup after closure", err)
	}
	if _, _, err := receipt(ctx, s, "signup", "newplayer", ""); err != ErrClosed {
		t.Fatal("offered signup after closure", err)
	}
	if got := googleAuth(t, s, "login", "invited", ""); got.Session.ID != first.Session.ID {
		t.Fatal("existing Google-only account changed when signups closed")
	}
	s.options.SignupMode = "open"
	verify := s.verify
	s.verify = func(ctx context.Context, token, audience string) (*idtoken.Payload, error) {
		p, err := verify(ctx, token, audience)
		p.Claims["email"] = "player@example.org"
		return p, err
	}
	if _, _, err := receipt(ctx, s, "signup", "external", ""); err != ErrGoogleEmail {
		t.Fatal("unmanaged address accepted", err)
	}
}
