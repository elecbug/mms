package game

import (
	"context"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
)

func TestOpenMatch(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var a, b storage.DB
			if backend == "firestore" {
				a, b = emulatorClients(t)
			} else {
				a = testDB(t)
				b = a
			}
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			left, right := NewManager(a, DefaultConfig()), NewManager(b, DefaultConfig())
			accounts := account.New(a, account.Options{SignupMode: "open"})
			guest := func() account.Session {
				t.Helper()
				g, err := accounts.Authenticate(ctx, "guest", account.Input{Avatar: account.Avatar{Hat: "rose", Glasses: "round"}}, "", "")
				must(t, err)
				return g.Session
			}
			join := func(m *Manager, req JoinRequest) *Link {
				t.Helper()
				l, err := m.Connect(ctx, guest(), req)
				must(t, err)
				return l
			}
			load := func(id string) *Room {
				t.Helper()
				var r Room
				ok, err := b.Get(ctx, rooms+id, &r)
				must(t, err)
				if !ok {
					return nil
				}
				return &r
			}
			anyRoom := JoinRequest{Mode: "any"}
			private := join(left, JoinRequest{Mode: "create"})
			if _, err := right.Connect(ctx, guest(), anyRoom); err != ErrNoOpenRoom {
				t.Fatalf("private room exposed: %v", err)
			}
			if _, err := right.Connect(ctx, guest(), JoinRequest{Mode: "any", Level: "normal"}); err != ErrRequest {
				t.Fatal("any accepted options", err)
			}
			if _, err := left.SwitchOpen(ctx, private); err != ErrRequest {
				t.Fatal("private switch", err)
			}
			q := JoinRequest{Mode: "quick", GameMode: Hardcore, Level: "giant", Capacity: 3}
			host := join(left, q)
			must(t, host.Act(ctx, Action{Type: "ready"}))
			if _, err := left.SwitchOpen(ctx, host); err != ErrNoOpenRoom {
				t.Fatal(err)
			}
			if r := load(host.RoomID); len(r.Players) != 1 || !r.Players[host.PlayerID].Ready {
				t.Fatal("no match lost the original seat")
			}
			if _, err := right.Connect(ctx, host.session, anyRoom); err != ErrNoOpenRoom {
				t.Fatal("matched own room", err)
			}
			second := join(right, anyRoom)
			if second.RoomID != host.RoomID {
				t.Fatal("failed to find open room")
			}
			wait := join(right, JoinRequest{Mode: "quick", Capacity: 4})
			switched, err := right.SwitchOpen(ctx, wait)
			must(t, err)
			if switched.RoomID != host.RoomID || load(wait.RoomID) != nil {
				t.Fatal("seat transfer left a ghost")
			}
			r := load(host.RoomID)
			if r.Settings != q.settings() || r.Players[switched.PlayerID].Avatar.Hat != "rose" || r.Players[switched.PlayerID].Ready {
				t.Fatal("settings or avatar not inherited")
			}
			if _, err := left.Connect(ctx, guest(), anyRoom); err != ErrNoOpenRoom {
				t.Fatal("full room exposed", err)
			}
			must(t, second.Act(ctx, Action{Type: "ready"}))
			must(t, switched.Act(ctx, Action{Type: "ready"}))
			if load(host.RoomID).Phase != PhasePlaying {
				t.Fatal("did not start the match")
			}
			if _, err := right.SwitchOpen(ctx, switched); err != ErrRequest {
				t.Fatal("left a running match", err)
			}
			if _, err := left.Connect(ctx, guest(), anyRoom); err != ErrNoOpenRoom {
				t.Fatal("match in progress exposed", err)
			}
			// Two viewers race for a single seat across instances.
			duel := join(left, JoinRequest{Mode: "quick"})
			done := make(chan error, 2)
			for _, m := range []*Manager{left, right} {
				user := guest()
				go func() { _, err := m.Connect(ctx, user, anyRoom); done <- err }()
			}
			e1, e2 := <-done, <-done
			if e1 != nil {
				e1, e2 = e2, e1
			}
			if e1 != nil || e2 != ErrNoOpenRoom || len(load(duel.RoomID).Players) != 2 {
				t.Fatalf("race: %v %v", e1, e2)
			}
		})
	}
}
