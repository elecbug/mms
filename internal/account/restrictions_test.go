package account

import (
	"testing"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

func currentRestriction(t *testing.T, s *Service, admin Grant, id string) ActiveRestriction {
	t.Helper()
	rows, err := s.ActiveRestrictions(t.Context(), admin.Token)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.TargetID == id && row.Version != "" {
			return row
		}
	}
	t.Fatalf("restriction missing for %s: %+v", id, rows)
	return ActiveRestriction{}
}

func TestLiftIndependentRestrictions(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	user := Input{Name: "Player", Password: "player-password"}
	player, err := registerTest(ctx, s, user, "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Authenticate(ctx, "login", user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	report := fileComplaint(t, s, admin, player, 1)
	decision, err := s.ReviewReport(ctx, admin.Token, report.ID, ReportAction{MuteMinutes: 5, Permanent: true, Reason: "spam"})
	if err != nil {
		t.Fatal(err)
	}
	id := player.Session.ID
	row := currentRestriction(t, s, admin, id)
	if row.TargetName != user.Name || row.TargetGuest || row.SuspendUntil != PermanentSuspension || row.MuteUntil != decision.MuteUntil {
		t.Fatal(row)
	}
	lift := LiftRequest{TargetID: id, Version: row.Version, Suspend: true}
	if err := s.LiftRestrictions(ctx, admin.Token, lift); err != nil {
		t.Fatal(err)
	}
	if err := s.LiftRestrictions(ctx, admin.Token, lift); err != ErrRestrictionChanged {
		t.Fatal("stale request accepted", err)
	}
	for _, dev := range []Grant{player, other} {
		session, err := s.Session(ctx, dev.Token)
		if err != nil || session.SuspendUntil != 0 || session.MuteUntil != decision.MuteUntil {
			t.Fatal(session.restrictions, err)
		}
		if err := s.db.Run(ctx, func(tx storage.Tx) error { return CheckChat(tx, dev.Session) }); err != ErrChatMuted {
			t.Fatal("mute lost", err)
		}
		list, err := s.RestrictionNotices(ctx, session)
		if err != nil || len(list) != 1 || list[0].SuspendUntil != 0 || list[0].Reason != "spam" {
			t.Fatal("remaining notice", list, err)
		}
	}
	reports, err := s.Reports(ctx, admin.Token)
	if err != nil || len(reports) != 1 || reports[0].ExpiresAt != decision.MuteUntil || reports[0].SuspendLiftedAt == 0 || len(reports[0].Messages) != 1 {
		t.Fatal("remaining evidence TTL", reports, err)
	}
	row = currentRestriction(t, s, admin, id)
	if row.Version == lift.Version || row.SuspendUntil != 0 {
		t.Fatal("stale row", row)
	}
	lift = LiftRequest{TargetID: id, Version: row.Version, Mute: true}
	if err := s.LiftRestrictions(ctx, admin.Token, lift); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Run(ctx, func(tx storage.Tx) error { return CheckChat(tx, other.Session) }); err != nil {
		t.Fatal(err)
	}
	reports, err = s.Reports(ctx, admin.Token)
	if err != nil || len(reports) != 1 || reports[0].MuteLiftedAt == 0 || reports[0].SuspendLiftedAt == 0 || reports[0].ActionReason != "" || len(reports[0].Messages) != 0 {
		t.Fatal("retained lifted evidence", reports, err)
	}
	for _, key := range []string{"mms_moderation/mute-" + id, "mms_moderation/suspend-" + id} {
		if found, err := s.db.Get(ctx, key, &storedNotice{}); found || err != nil {
			t.Fatal("retained private notice", key, err)
		}
	}
	if rows, err := s.ActiveRestrictions(ctx, admin.Token); err != nil || len(rows) != 0 {
		t.Fatal("still restricted", rows, err)
	}
}

func TestLiftSurvivesReportDeletion(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "current"
		if legacy {
			name = "legacy"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			s, admin := testModerator(t)
			player, err := registerTest(ctx, s, Input{Name: "Player", Password: "player-password"}, "")
			if err != nil {
				t.Fatal(err)
			}
			id := player.Session.ID
			r := fileComplaint(t, s, admin, player, 1)
			if _, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{Permanent: true}); err != nil {
				t.Fatal(err)
			}
			if err := s.DeleteReport(ctx, admin.Token, r.ID); err != nil {
				t.Fatal(err)
			}
			if legacy {
				if err := s.db.Run(ctx, func(tx storage.Tx) error {
					var notice storedNotice
					key := "mms_moderation/suspend-" + id
					if _, err := tx.Get(key, &notice); err != nil {
						return err
					}
					notice.TargetName = ""
					return tx.Put(key, notice, time.Time{})
				}); err != nil {
					t.Fatal(err)
				}
			}
			row := currentRestriction(t, s, admin, id)
			if row.TargetName != "Player" {
				t.Fatal(row)
			}
			if err := s.LiftRestrictions(ctx, admin.Token, LiftRequest{TargetID: id, Version: row.Version, Suspend: true}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Session(ctx, player.Token); err != nil {
				t.Fatal("could not play", err)
			}
			if reports, err := s.Reports(ctx, admin.Token); err != nil || len(reports) != 0 {
				t.Fatal("deleted report recreated", reports, err)
			}
		})
	}
}

func TestGuestLiftAndStaleDecision(t *testing.T) {
	ctx := t.Context()
	s, admin := testModerator(t)
	guest := func() Grant {
		g, err := s.Authenticate(ctx, "guest", Input{Name: "Twin"}, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	one, two := guest(), guest()
	apply := func(user Grant, id uint64, mins int) {
		r := fileComplaint(t, s, admin, user, id)
		if _, err := s.ReviewReport(ctx, admin.Token, r.ID, ReportAction{MuteMinutes: mins, SuspendMinutes: mins}); err != nil {
			t.Fatal(err)
		}
	}
	apply(one, 1, 30)
	apply(two, 2, 30)
	row := currentRestriction(t, s, admin, one.Session.ID)
	if !row.TargetGuest {
		t.Fatal("missing guest label")
	}
	lift := LiftRequest{TargetID: row.TargetID, Version: row.Version, Mute: true, Suspend: true}
	apply(one, 3, 60)
	if err := s.LiftRestrictions(ctx, admin.Token, lift); err != ErrRestrictionChanged {
		t.Fatal("stale lift", err)
	}
	lift.Version = currentRestriction(t, s, admin, one.Session.ID).Version
	if err := s.LiftRestrictions(ctx, admin.Token, lift); err != nil {
		t.Fatal(err)
	}
	if session, err := s.Session(ctx, one.Token); err != nil || session.MuteUntil != 0 || !session.ExpiresAt.Equal(one.Session.ExpiresAt) {
		t.Fatal("guest session failed", err)
	}
	if _, err := s.Session(ctx, two.Token); err != ErrSession {
		t.Fatal("wrong same-name guest affected", err)
	}
	rows, err := s.Reports(ctx, admin.Token)
	if err != nil || len(rows) != 3 {
		t.Fatal("lost reports", err)
	}
	for _, r := range rows {
		if (r.TargetID == one.Session.ID) != (len(r.Messages) == 0) {
			t.Fatal("overlapping evidence", r)
		}
	}
}
