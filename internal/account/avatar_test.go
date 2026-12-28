package account

import "testing"

func TestAvatarPreferences(t *testing.T) {
	ctx := t.Context()
	s := googleService(openTest(t))
	first := Avatar{Hat: "mint", Glasses: "round"}
	next := Avatar{Hat: "rose", Glasses: "round", Frame: "gold", Lens: "mint"}
	guest, err := s.Authenticate(ctx, "guest", Input{Avatar: first}, "", "")
	if err != nil || guest.Session.Avatar != first {
		t.Fatal("guest appearance", err)
	}
	if err := s.SetAvatar(ctx, guest.Token, next); err != nil {
		t.Fatal(err)
	}
	updated, err := s.Session(ctx, guest.Token)
	if err != nil || updated.Avatar != next || !updated.ExpiresAt.Equal(guest.Session.ExpiresAt) {
		t.Fatal("guest update changed session lifetime or lost appearance", err)
	}
	if err := s.SetAvatar(ctx, guest.Token, Avatar{Lens: "sunset"}); err != ErrLocked {
		t.Fatal("guest could equip a paid eye color", err)
	}
	for _, bad := range []Avatar{{Hat: "url(unsafe)"}, {Glasses: "javascript:alert"}, {Hat: "red"}, {Glasses: "sunglasses"}, {Lens: "unknown"}} {
		if err := s.SetAvatar(ctx, guest.Token, bad); err != ErrAvatar {
			t.Fatal("accepted invalid style", bad, err)
		}
		if _, err := s.Authenticate(ctx, "guest", Input{Avatar: bad}, "", ""); err != ErrAvatar {
			t.Fatal("invalid guest style", bad, err)
		}
	}
	member, err := registerTest(ctx, s, Input{Name: "CatPlayer", Password: "test-password", Avatar: next, Language: "ko"}, guest.Token)
	if err != nil || member.Session.Avatar != next {
		t.Fatal("signup appearance", err)
	}
	if err := s.SetAvatar(ctx, guest.Token, first); err != ErrSession {
		t.Fatal("replaced session could edit settings", err)
	}
	another, err := s.Authenticate(ctx, "login", Input{Name: "CatPlayer", Password: "test-password", Avatar: first}, "", "")
	if err != nil || another.Session.Avatar != next {
		t.Fatal("login overwrote appearance", err)
	}
	for _, want := range []Avatar{first, {}} {
		if err := s.SetAvatar(ctx, member.Token, want); err != nil {
			t.Fatal(err)
		}
		actual, err := s.Session(ctx, another.Token)
		if err != nil || actual.Avatar != want || actual.Language != "ko" || !actual.Google || !actual.HasPassword {
			t.Fatal("saved appearance and profile did not reach the other session", err)
		}
	}
}
