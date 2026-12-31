package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/game"
	"github.com/elecbug/mms/internal/storage"
)

func TestRestrictionEvents(t *testing.T) {
	for _, guest := range []bool{true, false} {
		name := "permanent member lock"
		if guest {
			name = "muted guest"
		}
		t.Run(name, func(t *testing.T) {
			s, server := testServer(t, game.DefaultConfig())
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			_, admin := signup(t, server, "Moderator", "1234567890", nil)
			var player *http.Cookie
			action := account.ReportAction{Permanent: true}
			if guest {
				_, player = request(t, server, "/api/auth/guest", `{"name":"Visitor"}`, nil, 200)
				action = account.ReportAction{MuteMinutes: 30}
			} else {
				_, player = signup(t, server, "Player", "1234567890", nil)
			}
			session := func(cookie *http.Cookie) account.Session {
				t.Helper()
				who, err := s.accounts.SessionStatus(ctx, cookie.Value)
				if err != nil {
					t.Fatal(err)
				}
				return who
			}
			user := session(player)
			options := s.options.Account
			options.AdminID = session(admin).ID
			service := account.New(s.db, options)
			if err := s.db.Run(ctx, func(tx storage.Tx) error {
				return account.FileReport(tx, account.ChatReport{
					ReporterID: options.AdminID, TargetID: user.ID, TargetGuest: guest, TargetName: user.Name,
					RoomID: "ABCDEF", MessageID: 1, Reason: "spam",
					Messages: []account.ReportMessage{{ID: 1, PlayerID: "seat", Name: user.Name, Text: "private", SentAt: time.Now().UnixMilli()}},
				})
			}); err != nil {
				t.Fatal(err)
			}
			reports, err := service.Reports(ctx, admin.Value)
			if err != nil || len(reports) != 1 {
				t.Fatal(reports, err)
			}
			decision, err := service.ReviewReport(ctx, admin.Value, reports[0].ID, action)
			if err != nil {
				t.Fatal(err)
			}
			const path = "/api/restrictions/events"
			request(t, server, path, "", player, http.StatusForbidden)
			connect := func(marker string, status int) *http.Response {
				t.Helper()
				req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+path, nil)
				req.AddCookie(player)
				req.Header.Set(sessionHeader, marker)
				req.Header.Set("X-MMS-Restrictions", fmt.Sprintf("%d:%d", decision.MuteUntil, decision.SuspendUntil))
				res, err := server.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { res.Body.Close() })
				if res.StatusCode != status {
					t.Fatalf("got %d, want %d", res.StatusCode, status)
				}
				return res
			}
			connect(sessionMarker(admin.Value), http.StatusConflict)
			subscribe := func() *json.Decoder {
				return json.NewDecoder(connect(sessionMarker(player.Value), http.StatusOK).Body)
			}
			expect := func(stream *json.Decoder, changed bool) {
				t.Helper()
				var event map[string]any
				if err := stream.Decode(&event); err != nil || len(event) != 1 || event["accessChanged"] != changed {
					t.Fatalf("expected only accessChanged=%t, got %v (%v)", changed, event, err)
				}
				if changed {
					if err := stream.Decode(&event); err != io.EOF {
						t.Fatal("stream did not close after signal", event, err)
					}
				}
			}
			checkSnapshot := func(changed bool) {
				t.Helper()
				view := "locked"
				if guest {
					view = "guest"
				}
				req := notificationRequest{View: view, Restrictions: fmt.Sprintf("%d:%d", decision.MuteUntil, decision.SuspendUntil)}
				result := notify(t, s, player, req, 200)
				if guest && !changed {
					if result.Cursor == "" || result.Inbox != nil || result.Changed != nil {
						t.Fatal("restricted guest should receive public notifications")
					}
				} else if result.Changed == nil || *result.Changed != changed {
					t.Fatal("incorrect restriction snapshot")
				}
			}
			checkSnapshot(false)
			stream := subscribe()
			expect(stream, false)
			rows, err := service.ActiveRestrictions(ctx, admin.Value)
			if err != nil || len(rows) != 1 {
				t.Fatal(rows, err)
			}
			if err := service.LiftRestrictions(ctx, admin.Value, account.LiftRequest{
				TargetID: user.ID, Version: rows[0].Version, Mute: guest, Suspend: !guest,
			}); err != nil {
				t.Fatal(err)
			}
			expect(stream, true)
			checkSnapshot(true)
			// A tab that was hidden during the lift must also refresh on resume.
			expect(subscribe(), true)
		})
	}
}
