package account

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func reportFor(target Session, id uint64) ChatReport {
	return ChatReport{
		ReporterID: "other", ReporterName: "Other", RoomID: "ABC123", MessageID: id,
		TargetID: target.ID, TargetName: target.Name, TargetGuest: target.Guest,
		Messages: []ReportMessage{{ID: id, PlayerID: "p2", Name: target.Name, Text: "evidence", SentAt: int64(id)}},
		Reason:   "  욕설  ",
	}
}

func testModerator(t *testing.T) (*Service, Grant) {
	t.Helper()
	s := googleService(openTest(t))
	admin, err := registerTest(t.Context(), s, Input{Name: "Admin", Password: "admin-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	s.options.AdminID = admin.Session.ID
	return s, admin
}

func fileComplaint(t *testing.T, s *Service, admin, target Grant, id uint64) ChatReport {
	t.Helper()
	ctx := t.Context()
	if err := s.db.Run(ctx, func(tx storage.Tx) error { return FileReport(tx, reportFor(target.Session, id)) }); err != nil {
		t.Fatal(err)
	}
	all, err := s.Reports(ctx, admin.Token)
	if err != nil {
		t.Fatal(err)
	}
	for _, report := range all {
		if report.MessageID == id {
			if report.Reason != "욕설" || report.TargetID != target.Session.ID || report.Messages[0].Text != "evidence" {
				t.Fatal("report lost evidence", report)
			}
			return report
		}
	}
	t.Fatal("new report missing")
	return ChatReport{}
}

func TestChatReportEnforcement(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	secret, proof, err := receipt(ctx, s, "signup", "subject", "")
	if err != nil {
		t.Fatal(err)
	}
	user := Input{Name: "Player", Password: "game-password", Proof: proof}
	player, err := s.Authenticate(ctx, "signup", user, "", secret)
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Authenticate(ctx, "login", user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	check := func(session Session) error {
		return s.db.Run(ctx, func(tx storage.Tx) error { return CheckChat(tx, session) })
	}
	r := fileComplaint(t, s, admin, player, 7)
	if entries, err := s.Reports(ctx, player.Token); err != ErrAdmin || entries != nil {
		t.Fatal("non-admin read evidence", err)
	}
	if _, err := s.ReviewReport(ctx, player.Token, r.ID, 10, 20); err != ErrAdmin {
		t.Fatal("non-admin decided report", err)
	}
	if _, err := s.ReviewReport(ctx, admin.Token, "unknown", 10, 20); err != ErrReportMissing {
		t.Fatal("unknown report", err)
	}
	for _, bound := range []int{-1, maxMinutes + 1} {
		if _, err := s.ReviewReport(ctx, admin.Token, r.ID, bound, 10); err != ErrReportInvalid {
			t.Fatal("invalid mute duration", err)
		}
		if _, err := s.ReviewReport(ctx, admin.Token, r.ID, 10, bound); err != ErrReportInvalid {
			t.Fatal("invalid suspension duration", err)
		}
	}
	if err := check(other.Session); err != nil {
		t.Fatal("filing alone restricted chat", err)
	}
	muted, err := s.ReviewReport(ctx, admin.Token, r.ID, 60, 0)
	if err != nil || muted.MuteUntil-muted.ReviewedAt != 3600000 || muted.SuspendUntil != 0 {
		t.Fatal("wrong mute", muted, err)
	}
	if _, err := s.ReviewReport(ctx, admin.Token, r.ID, 0, 10); err != ErrReportReviewed {
		t.Fatal("duplicate action", err)
	}
	for _, device := range []Grant{player, other} {
		if _, err := s.Session(ctx, device.Token); err != nil || check(device.Session) != ErrChatMuted {
			t.Fatal("mute should affect only chat, on every device", err)
		}
	}
	second := fileComplaint(t, s, admin, player, 8)
	both, err := s.ReviewReport(ctx, admin.Token, second.ID, 5, 2)
	if err != nil || both.MuteUntil != muted.MuteUntil || both.SuspendUntil-both.ReviewedAt != 120000 {
		t.Fatal("combined action shortened mute", both, err)
	}
	for _, device := range []Grant{player, other} {
		if _, err := s.Session(ctx, device.Token); err != ErrSession {
			t.Fatal("suspension did not revoke all devices", err)
		}
		if err := s.db.Run(ctx, device.Session.Check); err != ErrSession {
			t.Fatal("old connection still authorized", err)
		}
		if err := check(device.Session); err != ErrSession {
			t.Fatal("revoked session could still chat", err)
		}
	}
	if _, err := s.Authenticate(ctx, "login", user, "", ""); err != ErrSuspended {
		t.Fatal("suspension bypassed by password", err)
	}
	secret, proof, err = receipt(ctx, s, "login", "subject", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, "google", Input{Proof: proof}, "", secret); err != ErrSuspended {
		t.Fatal("suspension bypassed by Google", err)
	}
	secret, proof, err = receipt(ctx, s, "recover", "subject", "")
	if err != nil {
		t.Fatal(err)
	}
	user.Password = "recovered-password"
	if err := s.Manage(ctx, "reset", Input{Proof: proof, NewPassword: user.Password}, "", secret); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, "login", user, "", ""); err != ErrSuspended {
		t.Fatal("password recovery lifted suspension", err)
	}

	// Expire deadlines independently without a multi-minute sleep.
	expire := func(mute bool) {
		t.Helper()
		if err := s.db.Run(ctx, func(tx storage.Tx) error {
			key := nameKey(user.Name)
			var c credential
			if _, err := tx.Get(key, &c); err != nil {
				return err
			}
			c.SuspendUntil = time.Now().Add(-time.Second).UnixMilli()
			if mute {
				c.MuteUntil = c.SuspendUntil
			}
			return tx.Put(key, c, time.Time{})
		}); err != nil {
			t.Fatal(err)
		}
	}
	expire(false)
	returning, err := s.Authenticate(ctx, "login", user, "", "")
	if err != nil || check(returning.Session) != ErrChatMuted {
		t.Fatal("mute did not survive shorter suspension", err)
	}
	secret, proof, err = receipt(ctx, s, "link", "replacement", returning.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Manage(ctx, "link", Input{Proof: proof, Password: user.Password}, returning.Token, secret); err != nil {
		t.Fatal(err)
	}
	secret, proof, err = receipt(ctx, s, "login", "replacement", "")
	if err != nil {
		t.Fatal(err)
	}
	linked, err := s.Authenticate(ctx, "google", Input{Proof: proof}, "", secret)
	if err != nil || check(linked.Session) != ErrChatMuted {
		t.Fatal("replacing the Google account lifted mute", err)
	}
	expire(true)
	if err := check(returning.Session); err != nil {
		t.Fatal("expired mute still enforced", err)
	}
}

func TestGuestReportScopeAndRevocation(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	guest := func() Grant {
		g, err := s.Authenticate(ctx, "guest", Input{Name: "SameName"}, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	a, b := guest(), guest()
	// A pre-moderation guest may reconnect before the original cookie expires.
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		if err := tx.Delete(guestIndexKey(a.Session.ID)); err != nil {
			return err
		}
		a.Session.GuestIndexed = false
		return tx.Put(a.Session.key, a.Session, a.Session.ExpiresAt)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, a.Token); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 1)
	go func() { errs <- a.Session.WatchRevocation(ctx, s.db) }()
	r := fileComplaint(t, s, admin, a, 1)
	if _, err := s.ReviewReport(ctx, admin.Token, r.ID, 10, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Run(ctx, func(tx storage.Tx) error { return CheckChat(tx, a.Session) }); err != ErrChatMuted {
		t.Fatal("guest mute ineffective", err)
	}
	r = fileComplaint(t, s, admin, a, 2)
	if _, err := s.ReviewReport(ctx, admin.Token, r.ID, 0, 10); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-errs:
		if err != ErrSession {
			t.Fatal("guest revocation watch", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("suspended guest socket not revoked")
	}
	if _, err := s.Session(ctx, a.Token); err != ErrSession {
		t.Fatal("suspended guest reconnected", err)
	}
	if err := s.db.Run(ctx, b.Session.Check); err != nil {
		t.Fatal("wrong guest suspended", err)
	}
	if err := s.db.Run(ctx, func(tx storage.Tx) error { return CheckChat(tx, b.Session) }); err != nil {
		t.Fatal("wrong guest muted", err)
	}
}

func TestReportCannotPunishNamesake(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	in := Input{Name: "Reuse", Password: "original-password"}
	original, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	r := fileComplaint(t, s, admin, original, 1)
	if err := s.Manage(ctx, "delete", in, original.Token, ""); err != nil {
		t.Fatal(err)
	}
	replacement, err := registerTest(ctx, s, in, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReviewReport(ctx, admin.Token, r.ID, 10, 10); err != ErrReportTarget {
		t.Fatal("punished namesake", err)
	}
	if _, err := s.Session(ctx, replacement.Token); err != nil {
		t.Fatal(err)
	}
	if r, err := s.ReviewReport(ctx, admin.Token, r.ID, 0, 0); err != nil || r.ReviewedAt == 0 || r.SuspendUntil != 0 || r.MuteUntil != 0 {
		t.Fatal("could not dismiss stale report", err)
	}
}

func TestReportValidationAndQueue(t *testing.T) {
	s, admin := testModerator(t)
	ctx := t.Context()
	file := func(r ChatReport) error {
		return s.db.Run(ctx, func(tx storage.Tx) error { return FileReport(tx, r) })
	}
	peer := Session{Identity: Identity{ID: "peer", Name: "Peer"}}
	for _, reason := range []string{"", "   ", "\u200b", "a\nb", "\u202eevil", strings.Repeat("가", 201)} {
		r := reportFor(peer, 1)
		r.Reason = reason
		if err := file(r); err != ErrReportInvalid {
			t.Fatalf("accepted %q: %v", reason, err)
		}
	}
	r := reportFor(peer, 1)
	r.ReporterID = r.TargetID
	if err := file(r); err != ErrReportInvalid {
		t.Fatal("self-report accepted", err)
	}
	first := fileComplaint(t, s, admin, Grant{Session: peer}, 1)
	if err := file(reportFor(peer, 1)); err != ErrReportDuplicate {
		t.Fatal("accepted duplicate", err)
	}
	for i := 2; i <= reportLimit; i++ {
		if err := file(reportFor(peer, uint64(i))); err != nil {
			t.Fatal(err)
		}
	}
	next := reportFor(peer, reportLimit+1)
	if err := file(next); err != ErrReportFull {
		t.Fatal("evicted unresolved report", err)
	}
	if _, err := s.ReviewReport(ctx, admin.Token, first.ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := file(next); err != nil {
		t.Fatal("reviewed reports blocked new reports", err)
	}
	all, err := s.Reports(ctx, admin.Token)
	if err != nil || len(all) != reportLimit || slices.ContainsFunc(all, func(r ChatReport) bool { return r.ID == first.ID }) {
		t.Fatal("queue did not evict the reviewed report", err)
	}
}
