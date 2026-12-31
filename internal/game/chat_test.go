package game

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
)

func TestIndividualChatDeadlines(t *testing.T) {
	r := pair(t)
	must(t, r.act(start, r.Players["p1"], Action{Type: "chat", RoomID: r.ID, Text: "first"}))
	must(t, r.act(start.Add(time.Second), r.Players["p2"], Action{Type: "chat", RoomID: r.ID, Text: "second"}))
	first := start.Add(48 * time.Hour)
	// Both players have stayed connected while the room remained open.
	for _, p := range r.Players {
		p.Seen = first.Add(-time.Second)
	}
	history := slices.Clone(r.Chat)
	for i, due := range []time.Time{first, first.Add(time.Second)} {
		if got := r.deadlineFor("p2"); !got.Equal(due) {
			t.Fatalf("next expiry %v, want %v", got, due)
		}
		seq := r.Seq
		before := due.Add(-time.Millisecond)
		r.advance(before)
		if r.Seq != seq || !slices.Equal(r.snapshot(before, "p2").Chat, history[i:]) {
			t.Fatal("message expired early")
		}
		// A viewer can receive a snapshot before the scheduled write commits.
		if !slices.Equal(r.snapshot(due, "p2").Chat, history[i+1:]) || !slices.Equal(r.Chat, history[i:]) {
			t.Fatal("snapshot exposed expired chat or mutated the room")
		}
		r.advance(due)
		r.advance(due)
		if r.Seq != seq+1 || !slices.Equal(r.Chat, history[i+1:]) {
			t.Fatal("expiry must remove the due message and notify viewers exactly once")
		}
	}
	if !r.deadlineFor("p1").Equal(r.Players["p2"].Seen.Add(lease)) {
		t.Fatal("expiry left an obsolete chat deadline")
	}
}

func TestChatAcrossRounds(t *testing.T) {
	r := pair(t)
	a, b := r.Players["p1"], r.Players["p2"]
	chat := Action{Type: "chat", RoomID: r.ID, Text: "  잘 부탁해요 👩‍💻  "}
	must(t, r.act(readyAt, a, chat))
	want := ChatMessage{ID: r.Seq, PlayerID: "p1", Name: a.Name, Text: "잘 부탁해요 👩‍💻", SentAt: readyAt.UnixMilli()}
	if !slices.Equal(r.snapshot(readyAt, b.ID).Chat, []ChatMessage{want}) || a.Ready {
		t.Fatal("missing waiting chat or changed readiness")
	}
	readyAndStart(t, r, readyAt)
	before := r.snapshot(start, a.ID)
	due := r.deadlineFor("p1")
	a.Combo = 2
	must(t, r.act(start.Add(3*time.Second), b, chat))
	after := r.snapshot(start.Add(3*time.Second), a.ID)
	if after.ScorePool != 30 || a.Combo != 2 || r.deadlineFor("p1") != due || !slices.Equal(before.Events, after.Events) ||
		!slices.Equal(before.Revealed, after.Revealed) || len(after.Chat) != 2 {
		t.Fatal("chat affected game progress")
	}

	must(t, r.act(start.Add(4*time.Second), a, Action{Type: "resign", Round: 1}))
	chat.Text = "한 판 더?"
	must(t, r.act(start.Add(5*time.Second), b, chat))
	backToWaiting(t, r, start.Add(6*time.Second))
	readyAndStart(t, r, start.Add(6*time.Second))
	if r.Round != 2 || len(r.Chat) != 3 || r.Chat[0] != want {
		t.Fatal("rematch lost history")
	}
	next := r.Started
	must(t, r.act(next.Add(time.Second), a, Action{Type: "resign", Round: 2}))
	r.disconnect(next.Add(2*time.Second), a, true)
	_, err := r.join(next.Add(3*time.Second), account.Identity{ID: "C", Name: "Charlie"}, "C", false)
	must(t, err)
	if len(r.Chat) != 0 {
		t.Fatal("new opponent inherited a previous match's chat")
	}
	// The invite code and round number can both stay the same even
	// though the recipient of a queued message has changed.
	for _, kind := range []string{"chat", "ready"} {
		stale := Action{Type: kind, RoomID: r.ID, Phase: PhaseEnded, Round: 2, Text: "previous opponent"}
		if err := r.act(next.Add(4*time.Second), b, stale); err != ErrRequest || len(r.Chat) != 0 || b.Ready {
			t.Errorf("accepted delayed %s after replacing an opponent", kind)
		}
	}
	must(t, r.act(next.Add(5*time.Second), b, Action{Type: "chat", RoomID: r.ID, Phase: PhaseWaiting, Round: 2, Text: "hello"}))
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
	for _, invalid := range []string{"", "　 ", "\u200b", "\u3164", "a\nb", "a\x00b", "a\u202eb", "a\u2069b", "a\u2029b", strings.Repeat("🐱", 121)} {
		msg.Text = invalid
		if err := r.act(start, p, msg); err != errChatText || seq != r.Seq || len(r.Chat) != 0 {
			t.Fatalf("invalid message %q: %v", invalid, err)
		}
	}
	for i := range 4 {
		msg.Text = strings.Repeat("🐱", 120-i)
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
	if err := resumed.act(start.Add(chatInterval-time.Nanosecond), p, msg); err != errChatRate ||
		len(resumed.Chat) != 5 {
		t.Fatal("reconnect bypassed chat throttle or changed history")
	}
	for i := 1; i <= 30; i++ {
		msg.Text = "타일 " + strconv.Itoa(i)
		must(t, resumed.act(start.Add(time.Duration(i)*chatInterval), p, msg))
	}
	if len(resumed.Chat) != 30 || resumed.Chat[0].ID != resumed.Seq-29 ||
		resumed.Chat[29].ID != resumed.Seq || resumed.Chat[29].Text != msg.Text {
		t.Fatal("room did not retain the latest 30 messages in order")
	}
}

func TestChatRejectsRepeatedMessagesAcrossReconnect(t *testing.T) {
	r := pair(t)
	p := r.Players["p1"]
	msg := Action{Type: "chat", RoomID: r.ID, Text: "다음 GG"}
	must(t, r.act(start, p, msg))
	must(t, r.act(start, r.Players["p2"], msg))
	msg.Text = "한 번 더"
	must(t, r.act(start, p, msg))
	r.disconnect(start, p, false)
	data, err := json.Marshal(r)
	must(t, err)
	var resumed Room
	must(t, json.Unmarshal(data, &resumed))
	id, err := resumed.join(start, account.Identity{ID: p.Owner}, "new", true)
	must(t, err)
	p = resumed.Players[id]
	seq, refill := resumed.Seq, p.ChatRefill
	for _, text := range []string{"다음 GG", "다음g g", "다음 ＧＧ", "다\u200b음\u3164Gg"} {
		msg.Text = text
		if err := resumed.act(start.Add(chatRepeat-time.Millisecond), p, msg); err != errChatRepeat ||
			resumed.Seq != seq || p.ChatRefill != refill || len(resumed.Chat) != 3 {
			t.Fatalf("duplicate %q changed state or was not rejected: %v", text, err)
		}
	}
	msg.Text = "다음 GG"
	must(t, resumed.act(start.Add(chatRepeat), p, msg))
}

func TestChatRejectsLinks(t *testing.T) {
	r := pair(t)
	p := r.Players["p1"]
	seq := r.Seq
	for _, text := range []string{
		"Check https://example.com/a?q=x#hi", "HTTP://localhost", "ftp://host", "www.example", "//server/path",
		"링크는 (example.com)이야", "discord.gg/room", "한글.한국", "example.co.kr:1234", "t.me/chat", "악성。com",
		"ｗｗｗ．ｅｘａｍｐｌｅ．ｃｏｍ", "h\u200bttps://host", "example.c\u200dom", "127.0.0.1:8080", "[::1]:8080",
		"localhost:8000", "mailto:me@example.org", "javascript:alert(1)", "data:text/plain,hello",
		"https : / / example", "example [.] com", "example(dot)net", "example . co . kr",
	} {
		err := r.act(start, p, Action{Type: "chat", RoomID: r.ID, Text: text})
		if err != errChatURL || r.Seq != seq || !p.ChatRefill.IsZero() || len(r.Chat) != 0 {
			t.Errorf("link %q changed state or was not rejected: %v", text, err)
		}
	}
	for _, text := range []string{"고생했어요.다음판?", "GG. Nice game!", "점수는 130.5", "v1.2.3", "x=3, y=4", "[12:30]", "go...now!", "🐾 👩‍💻"} {
		if chatHasURL(normalizeChat(text)) {
			t.Errorf("ordinary chat %q was identified as a URL", text)
		}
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
