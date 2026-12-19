package game

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
)

func TestChatAcrossRounds(t *testing.T) {
	r := pair(t)
	a, b := r.Players["p1"], r.Players["p2"]
	chat := Action{Type: "chat", RoomID: r.ID, Text: "  잘 부탁해요 👩‍💻  "}
	must(t, r.act(start, a, chat))
	want := ChatMessage{ID: r.Seq, PlayerID: "p1", Name: a.Name, Text: "잘 부탁해요 👩‍💻"}
	if !slices.Equal(r.snapshot(start, b.ID).Chat, []ChatMessage{want}) || a.Ready {
		t.Fatal("missing waiting chat or changed readiness")
	}
	must(t, r.act(start, a, Action{Type: "ready"}))
	must(t, r.act(start, b, Action{Type: "ready"}))
	before := r.snapshot(start, a.ID)
	due := r.deadline()
	a.Combo = 2
	must(t, r.act(start.Add(3*time.Second), b, chat))
	after := r.snapshot(start.Add(3*time.Second), a.ID)
	if after.ScorePool != 30 || a.Combo != 2 || r.deadline() != due || !slices.Equal(before.Events, after.Events) ||
		!slices.Equal(before.Revealed, after.Revealed) || len(after.Chat) != 2 {
		t.Fatal("chat affected game progress")
	}

	must(t, r.act(start.Add(4*time.Second), a, Action{Type: "resign", Round: 1}))
	must(t, r.act(start.Add(5*time.Second), b, chat))
	for _, p := range r.Players {
		must(t, r.act(start.Add(6*time.Second), p, Action{Type: "ready", Round: 1}))
	}
	if r.Round != 2 || len(r.Chat) != 3 || r.Chat[0] != want {
		t.Fatal("rematch lost history")
	}
	must(t, r.act(start.Add(7*time.Second), a, Action{Type: "resign", Round: 2}))
	r.disconnect(start.Add(8*time.Second), a, true)
	_, err := r.join(start.Add(9*time.Second), account.Identity{ID: "C", Name: "Charlie"}, "C", false)
	must(t, err)
	if len(r.Chat) != 0 {
		t.Fatal("new opponent inherited a previous match's chat")
	}
	// The invite code and round number can both stay the same even
	// though the recipient of a queued message has changed.
	for _, kind := range []string{"chat", "ready"} {
		stale := Action{Type: kind, RoomID: r.ID, Phase: PhaseEnded, Round: 2, Text: "previous opponent"}
		if err := r.act(start.Add(10*time.Second), b, stale); err != ErrRequest || len(r.Chat) != 0 || b.Ready {
			t.Errorf("accepted delayed %s after replacing an opponent", kind)
		}
	}
	must(t, r.act(start.Add(11*time.Second), b, Action{Type: "chat", RoomID: r.ID, Phase: PhaseWaiting, Round: 2, Text: "hello"}))
}

func TestChatWhileSpectatingOrStunned(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		r := table(t, mode, 3)
		knownBoard(r, 0)
		a := r.Players["p1"]
		must(t, r.act(start, a, cellAction(r, "reveal", 0)))
		must(t, r.act(start, a, Action{Type: "chat", RoomID: r.ID, Text: "💥"}))
		s := r.snapshot(start, "p2")
		if len(s.Chat) != 1 || s.Chat[0].Text != "💥" || r.Phase != PhasePlaying {
			t.Fatal("missing spectator or stunned player's chat")
		}
		data, err := json.Marshal(s)
		must(t, err)
		for _, key := range []string{"owner-", "socket-", "ChatRefill", "stunMsLeft"} {
			if strings.Contains(string(data), key) {
				t.Fatalf("leaked %s to opponent", key)
			}
		}
		if mode == Normal && (len(s.Revealed) > 0 || r.snapshot(start, a.ID).StunMsLeft != 2000) {
			t.Fatal("chat exposed a mine or reset the stun timer")
		}
	}
}

func TestChatBoundsAndRate(t *testing.T) {
	r := pair(t)
	msg := Action{Type: "chat", RoomID: r.ID}
	p := r.Players["p1"]
	seq := r.Seq
	for _, invalid := range []string{"", "　 ", "\u200b", "a\nb", "a\x00b", "a\u202eb", "a\u2069b", "a\u2029b", strings.Repeat("🐱", 121)} {
		msg.Text = invalid
		if err := r.act(start, p, msg); err != errChatText || seq != r.Seq || len(r.Chat) != 0 {
			t.Fatalf("invalid message %q: %v", invalid, err)
		}
	}
	msg.Text = strings.Repeat("🐱", 120)
	for range 4 {
		must(t, r.act(start, p, msg))
	}
	must(t, r.act(start, r.Players["p2"], msg))
	r.disconnect(start, p, false)
	data, err := json.Marshal(r)
	must(t, err)
	var resumed Room
	must(t, json.Unmarshal(data, &resumed))
	id, err := resumed.join(start, account.Identity{ID: p.Owner}, "new", true)
	must(t, err)
	p = resumed.Players[id]
	if err := resumed.act(start.Add(time.Second-time.Nanosecond), p, msg); err != errChatRate ||
		len(resumed.Chat) != 5 {
		t.Fatal("reconnect bypassed chat throttle or changed history")
	}
	for i := 1; i <= 30; i++ {
		must(t, resumed.act(start.Add(time.Duration(i)*time.Second), p, msg))
	}
	if len(resumed.Chat) != 30 || resumed.Chat[0].ID != resumed.Seq-29 ||
		resumed.Chat[29].ID != resumed.Seq || resumed.Chat[29].Text != msg.Text {
		t.Fatal("room did not retain the latest 30 messages in order")
	}
}

func TestChatSeatScope(t *testing.T) {
	r := pair(t)
	p := r.Players["p1"]
	a := Action{Type: "chat", Text: "hey"}
	for _, code := range []string{"", "OTHER1"} {
		a.RoomID = code
		if err := r.act(start, p, a); err != ErrRequest {
			t.Fatal("accepted mismatched room")
		}
	}
	a.RoomID = r.ID
	must(t, r.act(start, p, a))
	must(t, r.act(start, r.Players["p2"], a))
	r.disconnect(start, p, false)
	if err := r.act(start, p, a); err != ErrReplaced {
		t.Fatal("disconnected player could send chat")
	}
	r.advance(start.Add(r.Config.DisconnectGrace))
	id, err := r.join(start.Add(r.Config.DisconnectGrace), account.Identity{ID: "third", Name: "Charlie"}, "third", false)
	must(t, err)
	if id != p.ID || len(r.Chat) != 1 || r.Chat[0].PlayerID != "p2" {
		t.Fatal("waiting seat replacement inherited the previous occupant's chat")
	}
	practice := newRoom(r.ID, "practice", Settings{Normal, 1, "normal"}, DefaultConfig())
	_, err = practice.join(start, account.Identity{ID: "A"}, "socket", false)
	must(t, err)
	if err := practice.act(start, practice.Players["p1"], a); err != ErrRequest {
		t.Fatal("accepted chat in practice")
	}
}
