package game

import (
	"context"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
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
			accounts := account.New(a, identity.Options())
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
			member, err := identity.Signup(ctx, accounts, "host", account.Input{}, "")
			must(t, err)
			private, err := left.Connect(ctx, member.Session, JoinRequest{Mode: "create"})
			must(t, err)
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
			// A failed switch can clear obsolete references without moving
			// the player, removing their listing or exposing a private room.
			key := q.settings().queueKey()
			wrong := JoinRequest{Mode: "quick"}.settings().queueKey()
			must(t, a.Run(ctx, func(tx storage.Tx) error {
				exp := time.Now().Add(retention)
				if err := tx.Put(wrong, queue{Codes: []string{host.RoomID}}, exp); err != nil {
					return err
				}
				return tx.Put(key, queue{Codes: []string{host.RoomID, private.RoomID, host.RoomID}}, exp)
			}))
			if _, err := left.SwitchOpen(ctx, host); err != ErrNoOpenRoom {
				t.Fatal(err)
			}
			var kept queue
			if ok, err := b.Get(ctx, wrong, &kept); err != nil || ok {
				t.Fatal("stale queue survived the switch", err)
			}
			if _, err := b.Get(ctx, key, &kept); err != nil || len(kept.Codes) != 1 || kept.Codes[0] != host.RoomID {
				t.Fatal("incorrect listing after failed switch", err)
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
			expireCountdown(t, host)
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

func TestOpenRoomPriority(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	server := NewManager(db, DefaultConfig())
	accounts := account.New(db, account.Options{SignupMode: "open"})
	join := func(req JoinRequest) *Link {
		t.Helper()
		g, err := accounts.Authenticate(ctx, "guest", account.Input{}, "", "")
		must(t, err)
		l, err := server.Connect(ctx, g.Session, req)
		must(t, err)
		return l
	}
	q := JoinRequest{Mode: "quick", Capacity: 3}
	// Two full waiting rooms of the same type reopen in queue order.
	// The room with one empty seat should beat the room with two.
	first := []*Link{join(q), join(q), join(q)}
	second := []*Link{join(q), join(q), join(q)}
	must(t, first[2].Disconnect(ctx, true))
	must(t, first[1].Disconnect(ctx, true))
	must(t, second[2].Disconnect(ctx, true))
	if got := join(JoinRequest{Mode: "any"}); got.RoomID != second[0].RoomID {
		t.Fatal("ignored a later room that could start immediately")
	}

	// Filling a vacancy and emptying the source can update the same key.
	must(t, second[1].Disconnect(ctx, true))
	moved, err := server.SwitchOpen(ctx, first[0])
	must(t, err)
	var remaining queue
	if found, err := db.Get(ctx, q.settings().queueKey(), &remaining); err != nil || found || moved.RoomID != second[0].RoomID {
		t.Fatal("same-queue transfer left a stale listing", err)
	}

	// An older waiting room stays older even when its initial join
	// drops out of the rolling event history.
	older := join(JoinRequest{Mode: "quick"})
	newer := join(JoinRequest{Mode: "quick", GameMode: Hardcore})
	for i := range 14 {
		ready := i%2 == 0
		must(t, older.Act(ctx, Action{Type: "ready", Ready: &ready}))
	}
	if got := join(JoinRequest{Mode: "any"}); got.RoomID != older.RoomID {
		t.Errorf("lost waiting priority after log rotation: chose %s over %s", newer.RoomID, older.RoomID)
	}
}
