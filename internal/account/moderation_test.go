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

func TestReportEvidenceOnlyFromTarget(t *testing.T) {
	s, admin := testModerator(t)
	ctx := t.Context()
	r := reportFor(Session{Identity: Identity{ID: "peer", Name: "Peer"}}, 4)
	r.Messages = []ReportMessage{
		{ID: 1, PlayerID: "p2", Name: "Peer", Text: "before"},
		{ID: 2, PlayerID: "p1", Name: "Other", Text: "reporter's reply"},
		{ID: 3, PlayerID: "p3", Name: "Peer", Text: "same name"},
		r.Messages[0],
		{ID: 5, PlayerID: "p2", Name: "Someone", Text: "different name"},
		{ID: 6, PlayerID: "p2", Name: "Peer", Text: "after"},
	}
	want := []ReportMessage{r.Messages[0], r.Messages[3], r.Messages[5]}
	if err := s.db.Run(ctx, func(tx storage.Tx) error { return FileReport(tx, r) }); err != nil {
		t.Fatal(err)
	}
	list := func() ChatReport {
		t.Helper()
		all, err := s.Reports(ctx, admin.Token)
		if err != nil || len(all) != 1 || !slices.Equal(all[0].Messages, want) {
			t.Fatal("incorrect admin evidence", all, err)
		}
		return all[0]
	}
	report := list()
	key := "mms_reports/" + report.ID
	stored := func() ChatReport {
		t.Helper()
		var saved ChatReport
		if found, err := s.db.Get(ctx, key, &saved); err != nil || !found {
			t.Fatal("missing report", err)
		}
		return saved
	}
	if !slices.Equal(stored().Messages, want) {
		t.Fatal("stored other players' messages")
	}
	// Simulate a pre-filter report. Listing keeps the pending record intact.
	// Closing it without action must remove the whole transcript.
	report.Messages = r.Messages
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(key, report, time.UnixMilli(report.CreatedAt).Add(reportTTL))
	}); err != nil {
		t.Fatal(err)
	}
	list()
	if !slices.Equal(stored().Messages, r.Messages) {
		t.Fatal("listing rewrote pending evidence")
	}
	review, err := s.ReviewReport(ctx, admin.Token, report.ID, ReportAction{})
	if err != nil || len(review.Messages) != 0 || review.Reason != "" {
		t.Fatal("returned dismissed evidence", review, err)
	}
	if saved := stored(); len(saved.Messages) != 0 || saved.Reason != "" {
		t.Fatal("retained dismissed evidence", saved)
	}
	// A report already closed on the old server is cleaned on admin read.
	report.ReviewedAt = review.ReviewedAt
	if err := s.db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put(key, report, time.UnixMilli(report.CreatedAt).Add(reportTTL))
	}); err != nil {
		t.Fatal(err)
	}
	if all, err := s.Reports(ctx, admin.Token); err != nil || len(all) != 1 ||
		len(all[0].Messages) != 0 || len(stored().Messages) != 0 {
		t.Fatal("retained legacy evidence", all, err)
	}
}

func TestReportDeletionAndNotices(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	player, err := registerTest(ctx, s, Input{Name: "Target", Password: "player-password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	pending := fileComplaint(t, s, admin, player, 1)
	if err := s.DeleteReport(ctx, player.Token, pending.ID); err != ErrAdmin {
		t.Fatal("non-admin deleted report", err)
	}
	remove := func(id string) {
		t.Helper()
		if err := s.DeleteReport(ctx, admin.Token, id); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"mms_reports/" + id, reportIndexKey} {
			if found, err := s.db.Get(ctx, key, new(any)); err != nil || found {
				t.Fatal("retained deleted report", key, err)
			}
		}
		if err := s.DeleteReport(ctx, admin.Token, id); err != ErrReportMissing {
			t.Fatal("deleted missing report", err)
		}
	}
	remove(pending.ID)

	original := reportFor(player.Session, 3)
	selected := original.Messages[0]
	original.Messages = []ReportMessage{
		reportFor(player.Session, 2).Messages[0], selected, reportFor(player.Session, 4).Messages[0],
	}
	if err := s.db.Run(ctx, func(tx storage.Tx) error { return FileReport(tx, original) }); err != nil {
		t.Fatal(err)
	}
	reports, err := s.Reports(ctx, admin.Token)
	if err != nil || len(reports) != 1 || len(reports[0].Messages) != 3 {
		t.Fatal("missing pending context", reports, err)
	}
	id := reports[0].ID
	for _, invalid := range []string{"line\nbreak", "a\u2028b", "\u200b", strings.Repeat("가", 201)} {
		if _, err := s.ReviewReport(ctx, admin.Token, id, ReportAction{MuteMinutes: 1, SuspendMinutes: 1, Reason: invalid}); err != ErrReportInvalid {
			t.Fatal("accepted invalid admin reason", invalid, err)
		}
	}
	decision, err := s.ReviewReport(ctx, admin.Token, id, ReportAction{MuteMinutes: 90, SuspendMinutes: 15, Reason: "  abusive language  "})
	if err != nil || decision.ActionReason != "abusive language" || decision.Reason != "" || decision.ExpiresAt != decision.MuteUntil ||
		!slices.Equal(decision.Messages, []ReportMessage{selected}) {
		t.Fatal("incorrect review response", decision, err)
	}
	var saved ChatReport
	if _, err := s.db.Get(ctx, "mms_reports/"+id, &saved); err != nil || !slices.Equal(saved.Messages, decision.Messages) ||
		saved.ActionReason != decision.ActionReason || saved.Reason != "" {
		t.Fatal("unexpected retained context", saved, err)
	}
	remove(id)
	lobby, err := s.LobbyAccess(ctx, player.Token)
	if err != nil || lobby.restrictions != decision.restrictions {
		t.Fatal("deletion modified restrictions", err)
	}
	want := RestrictionNotice{ReviewedAt: decision.ReviewedAt, MuteUntil: decision.MuteUntil, SuspendUntil: decision.SuspendUntil,
		Reason: decision.ActionReason, Message: selected.Text, SentAt: selected.SentAt}
	notices, err := s.RestrictionNotices(ctx, lobby)
	if err != nil || !slices.Equal(notices, []RestrictionNotice{want}) {
		t.Fatal("missing or duplicated notice after deletion", notices, err)
	}
	lobby.SuspendUntil = time.Now().Add(-time.Second).UnixMilli()
	want.SuspendUntil = 0
	notices, err = s.RestrictionNotices(ctx, lobby)
	if err != nil || !slices.Equal(notices, []RestrictionNotice{want}) {
		t.Fatal("expired suspension shown with mute", notices, err)
	}
	lobby.MuteUntil = lobby.SuspendUntil
	if notices, err := s.RestrictionNotices(ctx, lobby); err != nil || len(notices) != 0 {
		t.Fatal("returned expired notices", notices, err)
	}
}

func TestPermanentReportSuspension(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	input := Input{Name: "Target", Password: "player-password"}
	player, err := registerTest(ctx, s, input, "")
	if err != nil {
		t.Fatal(err)
	}
	complaint := fileComplaint(t, s, admin, player, 1)
	result, err := s.ReviewReport(ctx, admin.Token, complaint.ID, ReportAction{Permanent: true, Reason: "repeated abuse"})
	if err != nil || result.SuspendUntil != PermanentSuspension || result.ExpiresAt != complaint.ExpiresAt {
		t.Fatal("permanent suspension failed", result, err)
	}
	if err := s.DeleteReport(ctx, admin.Token, result.ID); err != nil {
		t.Fatal(err)
	}
	again, err := s.Authenticate(ctx, "login", input, "", "")
	if err != nil || again.Session.SuspendUntil != PermanentSuspension {
		t.Fatal("permanent restriction not shown on new login", err)
	}
	for _, grant := range []Grant{player, again} {
		if _, err := s.Session(ctx, grant.Token); err != ErrSession {
			t.Fatal("permanent suspension allowed play", err)
		}
		if _, err := s.LobbyAccess(ctx, grant.Token); err != ErrSuspended {
			t.Fatal("permanent suspension allowed lobby actions", err)
		}
		lobby, err := s.SessionStatus(ctx, grant.Token)
		if err != nil || lobby.SuspendUntil != PermanentSuspension {
			t.Fatal("missing permanent restriction", err)
		}
		notices, err := s.RestrictionNotices(ctx, lobby)
		if err != nil || len(notices) != 1 || notices[0].SuspendUntil != PermanentSuspension || notices[0].Reason != result.ActionReason {
			t.Fatal("missing permanent notice", notices, err)
		}
	}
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
	if _, err := s.ReviewReport(ctx, player.Token, r.ID, ReportAction{MuteMinutes: 10, SuspendMinutes: 20}); err != ErrAdmin {
		t.Fatal("non-admin decided report", err)
	}
	if _, err := s.ReviewReport(ctx, admin.Token, "unknown", ReportAction{MuteMinutes: 10, SuspendMinutes: 20}); err != ErrReportMissing {
		t.Fatal("unknown report", err)
	}
	for _, bound := range []int{-1, MaxRestrictionMinutes + 1} {
		if _, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{MuteMinutes: bound, SuspendMinutes: 10}); err != ErrReportInvalid {
			t.Fatal("invalid mute duration", err)
		}
		if _, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{MuteMinutes: 10, SuspendMinutes: bound}); err != ErrReportInvalid {
			t.Fatal("invalid suspension duration", err)
		}
	}
	if err := check(other.Session); err != nil {
		t.Fatal("filing alone restricted chat", err)
	}
	muted, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{MuteMinutes: 60, Reason: "first"})
	if err != nil || muted.MuteUntil-muted.ReviewedAt != 3600000 || muted.SuspendUntil != 0 {
		t.Fatal("wrong mute", muted, err)
	}
	if _, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{SuspendMinutes: 10}); err != ErrReportReviewed {
		t.Fatal("duplicate action", err)
	}
	for _, device := range []Grant{player, other} {
		if current, err := s.Session(ctx, device.Token); err != nil || current.MuteUntil != muted.MuteUntil || check(device.Session) != ErrChatMuted {
			t.Fatal("mute should affect only chat, on every device", err)
		}
	}
	second := fileComplaint(t, s, admin, player, 8)
	both, err := s.ReviewReport(ctx, admin.Token, second.ID, ReportAction{MuteMinutes: 5, SuspendMinutes: 2, Reason: "second"})
	if err != nil || both.MuteUntil != muted.MuteUntil || both.SuspendUntil-both.ReviewedAt != 120000 || both.ExpiresAt != both.ReviewedAt+5*60000 {
		t.Fatal("combined action shortened mute", both, err)
	}
	lobby, err := s.LobbyAccess(ctx, player.Token)
	if err != nil {
		t.Fatal(err)
	}
	notices, err := s.RestrictionNotices(ctx, lobby)
	if err != nil || len(notices) != 2 || notices[0].Reason != "first" || notices[0].SentAt != 7 ||
		notices[0].SuspendUntil != 0 || notices[1].Reason != "second" || notices[1].SentAt != 8 || notices[1].MuteUntil != 0 {
		t.Fatal("shorter action replaced longer notice", notices, err)
	}
	var index []reportRef
	if _, err := s.db.Get(ctx, reportIndexKey, &index); err != nil || len(index) != 2 ||
		index[0].ExpiresAt != muted.MuteUntil || index[1].ExpiresAt != both.ReviewedAt+5*60000 {
		t.Fatal("overlap extended evidence", index, err)
	}
	for _, device := range []Grant{player, other} {
		if _, err := s.Session(ctx, device.Token); err != ErrSession {
			t.Fatal("suspended device entered play", err)
		}
		if lobby, err := s.LobbyAccess(ctx, device.Token); err != nil || lobby.restrictions != both.restrictions {
			t.Fatal("suspension lost lobby access", err)
		}
		if err := s.db.Run(ctx, device.Session.Check); err != ErrSession {
			t.Fatal("old connection still authorized", err)
		}
		if err := check(device.Session); err != ErrSession {
			t.Fatal("suspended session could still chat", err)
		}
	}
	restrictedLogin := func(method string, input Input, secret string) Grant {
		t.Helper()
		grant, err := s.Authenticate(ctx, method, input, "", secret)
		if err != nil || grant.Session.restrictions != both.restrictions {
			t.Fatal("missing restrictions after login", method, err)
		}
		if err := s.db.Run(ctx, grant.Session.Check); err != ErrSession {
			t.Fatal("suspension bypassed by login", method, err)
		}
		return grant
	}
	restrictedLogin("login", user, "")
	secret, proof, err = receipt(ctx, s, "login", "subject", "")
	if err != nil {
		t.Fatal(err)
	}
	restrictedLogin("google", Input{Proof: proof}, secret)
	secret, proof, err = receipt(ctx, s, "recover", "subject", "")
	if err != nil {
		t.Fatal(err)
	}
	user.Password = "recovered-password"
	if err := s.Manage(ctx, "reset", Input{Proof: proof, NewPassword: user.Password}, "", secret); err != nil {
		t.Fatal(err)
	}
	returning := restrictedLogin("login", user, "")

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
			returning.Session.restrictions = c.restrictions
			if err := returning.Session.save(tx); err != nil {
				return err
			}
			return tx.Put(key, c, time.Time{})
		}); err != nil {
			t.Fatal(err)
		}
	}
	expire(false)
	if _, err := s.Session(ctx, returning.Token); err != nil || check(returning.Session) != ErrChatMuted {
		t.Fatal("device did not regain play while still muted", err)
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
	if _, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{MuteMinutes: 10}); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Run(ctx, func(tx storage.Tx) error { return CheckChat(tx, a.Session) }); err != ErrChatMuted {
		t.Fatal("guest mute ineffective", err)
	}
	r = fileComplaint(t, s, admin, a, 2)
	if _, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{Permanent: true}); err != ErrReportInvalid {
		t.Fatal("accepted permanent guest suspension", err)
	}
	if decision, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{MuteMinutes: MaxRestrictionMinutes, SuspendMinutes: MaxRestrictionMinutes}); err != nil ||
		decision.MuteUntil != a.Session.ExpiresAt.UnixMilli() || decision.SuspendUntil != a.Session.ExpiresAt.UnixMilli() {
		t.Fatal("guest penalty outlived session", decision, err)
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
	if _, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{MuteMinutes: 10, SuspendMinutes: 10}); err != ErrReportTarget {
		t.Fatal("punished namesake", err)
	}
	if _, err := s.Session(ctx, replacement.Token); err != nil {
		t.Fatal(err)
	}
	if r, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{}); err != nil || r.ReviewedAt == 0 || r.SuspendUntil != 0 || r.MuteUntil != 0 {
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
	r = reportFor(peer, 1)
	r.Messages[0].PlayerID = ""
	if err := file(r); err != ErrReportInvalid {
		t.Fatal("accepted message without a seat", err)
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
	if _, err := s.ReviewReport(ctx, admin.Token, first.ID, ReportAction{}); err != nil {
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
