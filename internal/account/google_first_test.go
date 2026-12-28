package account

import (
	"context"
	"strings"
	"testing"

	"github.com/elecbug/mms/internal/storage"
	"google.golang.org/api/idtoken"
)

func googleContinue(t *testing.T, s *Service, subject, token string, isNew bool) Grant {
	t.Helper()
	ctx := t.Context()
	secret, nonce, err := s.BeginGoogle(ctx, "continue", token)
	if err != nil {
		t.Fatal(err)
	}
	check, err := s.VerifyGoogle(ctx, Input{Intent: "continue", Credential: subject + "|" + nonce}, token, secret)
	if err != nil || check.NewAccount != isNew || check.Unlinked || (check.Name == "") != isNew {
		t.Fatalf("Google continuation: %+v %v", check, err)
	}
	in := Input{Proof: check.Proof}
	if isNew {
		in.Language, in.Avatar.Hat = "en", "mint"
	}
	g, err := s.Authenticate(ctx, "continue", in, token, secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, "continue", in, token, secret); err != ErrGoogleExpired {
		t.Fatal("reused continuation receipt", err)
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
	first := googleContinue(t, s, "firstplayer", guest.Token, true)
	member := first.Session
	if !member.Google || member.HasPassword || member.Guest || member.ID == guest.Session.ID ||
		!validName.MatchString(member.Name) || strings.Contains(member.Name, "firstplayer") || member.Name == guest.Session.Name {
		t.Fatalf("unexpected Google-only profile: %+v", member)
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
	other := googleContinue(t, s, "otherplayer", "", true)
	if _, _, err := receipt(ctx, s, "setup", "otherplayer", first.Token); err != ErrGoogleUnknown {
		t.Fatal("verified the wrong Google owner", err)
	}
	second := googleContinue(t, s, "firstplayer", "", false)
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
	byGoogle := googleContinue(t, s, "firstplayer", "", false)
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
	pending, pendingProof, err := receipt(ctx, s, "continue", "firstplayer", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Manage(ctx, "delete", Input{Password: in.NewPassword}, updated.Token, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, "continue", Input{Proof: pendingProof}, "", pending); err != ErrGoogleUnknown {
		t.Fatal("old login receipt recreated a deleted account", err)
	}
	if found, err := db.Get(ctx, memberIndexKey(member.ID), new(string)); err != nil || found {
		t.Fatal("left a name pointer after deletion", err)
	}
}

func TestGoogleContinuationRules(t *testing.T) {
	ctx := t.Context()
	s := googleService(openTest(t))
	in := Input{Name: "Player", Password: "my-new-password"}
	if _, err := s.Authenticate(ctx, "continue", in, "", ""); err != ErrGoogle {
		t.Fatal("unverified registration", err)
	}
	if _, err := s.Authenticate(ctx, "setup", in, "", ""); err != ErrGoogle {
		t.Fatal("unverified setup", err)
	}
	// Resolve two simultaneous first visits before either one finishes.
	a, firstProof, err := receipt(ctx, s, "continue", "invited", "")
	if err != nil {
		t.Fatal(err)
	}
	b, secondProof, err := receipt(ctx, s, "continue", "invited", "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.SignupMode, s.options.InviteCode = "invite", "MMS12345"
	in.Proof = firstProof
	if _, err := s.Authenticate(ctx, "continue", in, "", a); err != ErrInvite {
		t.Fatal("missing invitation accepted", err)
	}
	in.Invite = s.options.InviteCode
	first, err := s.Authenticate(ctx, "continue", in, "", a)
	if err != nil || first.Session.HasPassword || first.Session.Name == in.Name {
		t.Fatal("Google continuation accepted unsolicited credentials", err)
	}
	in.Proof = secondProof
	if _, err := s.Authenticate(ctx, "continue", in, "", b); err != ErrGoogleTaken {
		t.Fatal("duplicate signup", err)
	}
	c, pending, err := receipt(ctx, s, "continue", "newplayer", "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.SignupMode = "closed"
	if _, err := s.Authenticate(ctx, "continue", Input{Proof: pending}, "", c); err != ErrClosed {
		t.Fatal("accepted signup after closure", err)
	}
	if _, _, err := receipt(ctx, s, "continue", "newplayer", ""); err != ErrClosed {
		t.Fatal("offered signup after closure", err)
	}
	if got := googleContinue(t, s, "invited", "", false); got.Session.ID != first.Session.ID {
		t.Fatal("existing Google-only account changed when signups closed")
	}
	s.options.SignupMode = "open"
	verify := s.verify
	s.verify = func(ctx context.Context, token, audience string) (*idtoken.Payload, error) {
		p, err := verify(ctx, token, audience)
		p.Claims["email"] = "player@example.org"
		return p, err
	}
	if _, _, err := receipt(ctx, s, "continue", "external", ""); err != ErrGoogleEmail {
		t.Fatal("unmanaged address accepted", err)
	}
}
