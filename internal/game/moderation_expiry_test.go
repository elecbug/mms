package game

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
)

func TestPrepareChatRemoval(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	r := pair(t)
	now := time.Now()
	post := func(at time.Time, player, text string) ChatMessage {
		t.Helper()
		must(t, r.chat(at, r.Players[player], Action{RoomID: r.ID, Text: text}))
		return r.Chat[len(r.Chat)-1]
	}
	post(now.Add(-chatTTL), "p2", "expired")
	before := post(now, "p1", "before")
	target := post(now, "p1", "reported")
	after := post(now, "p2", "after")
	roomKey, expires := rooms+r.ID, now.Add(time.Hour)
	report := account.ChatReport{
		RoomID: r.ID, MessageID: target.ID, TargetID: r.Players["p1"].Owner, TargetName: target.Name,
		Messages: []account.ReportMessage{
			{ID: before.ID, PlayerID: before.PlayerID, Name: before.Name, Text: before.Text, SentAt: before.SentAt},
			{ID: target.ID, PlayerID: target.PlayerID, Name: target.Name, Text: target.Text, SentAt: target.SentAt},
		},
	}
	checkSkipped := func(report account.ChatReport) {
		t.Helper()
		must(t, db.Run(ctx, func(tx storage.Tx) error {
			write, err := PrepareChatRemoval(tx, report)
			if write != nil {
				t.Fatal("unrelated room or message scheduled for deletion")
			}
			return err
		}))
	}
	checkSkipped(report) // Missing room.
	must(t, db.Run(ctx, func(tx storage.Tx) error { return tx.Put(roomKey, r, expires) }))
	// The room code was reallocated. Even if every other field happens
	// to match the old report, a single mismatch must prevent deletion.
	for _, change := range []func(*account.ChatReport){
		func(c *account.ChatReport) { c.TargetID = "different-owner" },
		func(c *account.ChatReport) { c.Messages[1].SentAt++ },
		func(c *account.ChatReport) { c.Messages[1].Text = "other text" },
		func(c *account.ChatReport) { c.Messages[1].Name = "other name" },
		func(c *account.ChatReport) { c.Messages[1].PlayerID = "p2" },
		func(c *account.ChatReport) { c.Messages = nil },
	} {
		other := report
		other.Messages = slices.Clone(report.Messages)
		change(&other)
		checkSkipped(other)
	}
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		write, err := PrepareChatRemoval(tx, report)
		if err != nil {
			return err
		}
		var original Room
		if found, err := tx.Get(roomKey, &original); err != nil || !found || write == nil || !slices.Equal(original.Chat, r.Chat) {
			t.Fatal("deletion not deferred", err)
		}
		return write()
	}))
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		var saved Room
		found, until, err := tx.GetWithExpiry(roomKey, &saved)
		if !found || !until.Equal(expires) || saved.Seq <= r.Seq || !slices.Equal(saved.Chat, []ChatMessage{before, after}) {
			t.Fatal("wrong room deadline, sequence or transcript", until, saved.Seq, saved.Chat)
		}
		return err
	}))
	checkSkipped(report) // A second decision for the same message is harmless.
}

func TestModerationAtChatExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, db := t.Context(), testDB(t)
		opts := identity.Options()
		viewer, err := identity.Signup(ctx, account.New(db, opts), "viewer", account.Input{}, "")
		must(t, err)
		opts.AdminID = viewer.Session.ID
		server := NewManager(db, DefaultConfig())
		r := pair(t)
		r.Players["p2"].Owner = viewer.Session.ID
		post := func(at time.Time, text string) ChatRequest {
			t.Helper()
			must(t, r.chat(at, r.Players["p1"], Action{RoomID: r.ID, Text: text}))
			must(t, db.Run(ctx, func(tx storage.Tx) error {
				return tx.Put(rooms+r.ID, r, time.Now().Add(retention))
			}))
			return ChatRequest{RoomID: r.ID, MessageID: r.Seq}
		}
		moderate := func(action string, req ChatRequest) error {
			if action == "report" {
				req.Reason = "spam"
			}
			return server.ModerateChat(ctx, viewer.Session, action, req)
		}

		old := post(time.Now().Add(-48*time.Hour+time.Millisecond), "old")
		must(t, moderate("report", old))
		fresh := post(time.Now(), "fresh")
		// Reach the exact cutoff without a room tick or a chat write.
		time.Sleep(time.Millisecond)
		for _, action := range []string{"report", "block"} {
			if err := moderate(action, old); err != ErrChatMissing {
				t.Fatalf("%s on expired chat: %v", action, err)
			}
		}
		must(t, moderate("report", fresh))
		reports, err := account.New(db, opts).Reports(ctx, viewer.Token)
		must(t, err)
		if len(reports) != 2 || len(reports[0].Messages) != 1 || reports[0].Messages[0].Text != "fresh" ||
			len(reports[1].Messages) != 1 || reports[1].Messages[0].Text != "old" {
			t.Fatalf("expired context or lost evidence: %+v", reports)
		}
	})
}
