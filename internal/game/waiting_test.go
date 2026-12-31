package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
)

func settingsAction(r *Room, settings Settings) Action {
	return Action{Type: "settings", RoomID: r.ID, Round: r.Round, Phase: PhaseWaiting,
		Roster: r.Roster, SettingsVersion: r.SettingsVersion, Settings: &settings}
}

func TestRoomTransitionFallback(t *testing.T) {
	r := pair(t)
	for _, p := range r.Players {
		must(t, r.ready(readyAt, p, true))
	}
	first, backup := r.deadlineFor("p1"), r.deadlineFor("p2")
	if !first.Equal(start) || backup.Sub(first) != transitionFallback ||
		r.snapshot(readyAt, "p1").CountdownMsLeft != r.snapshot(readyAt, "p2").CountdownMsLeft {
		t.Fatal("the countdown must be shared even when the timers are staggered")
	}
	// A chat message can expire between the two timers. Both connections
	// must still be able to remove the transcript at the original deadline.
	expiry := first.Add(100 * time.Millisecond)
	r.Chat = []ChatMessage{{SentAt: expiry.Add(-chatTTL).UnixMilli()}}
	if !r.deadlineFor("p2").Equal(expiry) {
		t.Fatal("backup timer delayed chat expiry")
	}
	r.Chat = nil
	// No timer fired on the first server. A peer starts the game once.
	r.advance(backup)
	r.advance(backup)
	if r.Phase != PhasePlaying || r.Round != 1 {
		t.Fatal("backup did not start exactly one round")
	}

	r = table(t, Hardcore, 4)
	r.disconnect(start, r.Players["p1"], false)
	r.Players["p2"].Bot = true
	due := r.LastAction.Add(r.Config.IdleAfter)
	if !r.deadlineFor("p3").Equal(due) || !r.deadlineFor("p4").Equal(due.Add(transitionFallback)) {
		t.Fatal("a disconnected player or bot delayed the first auto reveal")
	}
	r.Players["p1"].DisconnectedAt = due.Add(100 * time.Millisecond).Add(-r.Config.DisconnectGrace)
	if !r.deadlineFor("p4").Equal(due.Add(100 * time.Millisecond)) {
		t.Fatal("backup timer delayed disconnect grace")
	}
}

func TestCountdownIsSharedAndCancellable(t *testing.T) {
	r := pair(t)
	for _, p := range r.Players {
		must(t, r.ready(readyAt, p, true))
	}
	data, err := json.Marshal(r)
	must(t, err)
	var resumed Room
	must(t, json.Unmarshal(data, &resumed))
	for _, room := range []*Room{r, &resumed} {
		p := room.Players["p1"]
		for _, left := range []int64{3000, 2000, 1000, 1} {
			now := start.Add(-time.Duration(left) * time.Millisecond)
			room.advance(now)
			s := room.snapshot(now, p.ID)
			if s.CountdownMsLeft != left || s.ElapsedMs != 0 || s.ScorePool != 0 || s.IdleMsLeft != 0 ||
				s.Round != 0 || len(s.Revealed) != 0 || !room.deadlineFor("p1").Equal(start) {
				t.Fatal("incorrect countdown snapshot", left, s)
			}
		}
		now := start.Add(-time.Millisecond)
		if err := room.act(now, p, cellAction(room, "reveal", 0)); err == nil {
			t.Fatal("premature reveal")
		}
		if err := room.changeSettings(now, p, settingsAction(room, Settings{Normal, 2, "easy"}), DefaultConfig()); err == nil {
			t.Fatal("changed settings during countdown")
		}
		must(t, room.act(now, p, Action{Type: "chat", RoomID: room.ID, Text: "go"}))
		if !room.CountdownUntil.Equal(start) {
			t.Fatal("chat moved the start time")
		}
	}
	resumed.advance(start)
	resumed.advance(start)
	if resumed.Phase != PhasePlaying || resumed.Round != 1 || !resumed.Started.Equal(start) || !resumed.CountdownUntil.IsZero() {
		t.Fatal("the persisted deadline should start exactly one round")
	}

	p := r.Players["p1"]
	must(t, r.ready(start.Add(-time.Millisecond), p, false))
	r.advance(start)
	if !r.CountdownUntil.IsZero() || r.Phase != PhaseWaiting || p.Ready {
		t.Fatal("unready failed to cancel")
	}
	must(t, r.ready(start, p, true))
	if !r.CountdownUntil.Equal(start.Add(3 * time.Second)) {
		t.Fatal("second countdown did not start from three")
	}
	r.disconnect(start.Add(time.Second), p, false)
	r.advance(start.Add(3 * time.Second))
	if r.Phase != PhaseWaiting || p.Ready || !r.CountdownUntil.IsZero() || r.HostID != "p2" {
		t.Fatal("disconnect failed to cancel countdown or transfer host")
	}
	_, err = r.join(start.Add(4*time.Second), account.Identity{ID: p.Owner}, "replacement", true)
	must(t, err)
	if r.HostID != "p2" || p.Ready {
		t.Fatal("reconnect took over the host or auto-readied")
	}
}

func TestSettingsInvalidateOldVotesAndPreserveSeats(t *testing.T) {
	r, base := pair(t), DefaultConfig()
	base.Width, base.Height, base.MineCount = 14, 11, 30
	a, b := r.Players["p1"], r.Players["p2"]
	request := settingsAction(r, Settings{Normal, 4, "mega"})
	for _, s := range []Settings{{Normal, 5, "normal"}, {"other", 2, "normal"}, {Normal, 3, "unknown"}} {
		if err := r.changeSettings(start, a, settingsAction(r, s), base); err == nil {
			t.Fatal("accepted invalid configuration", s)
		}
	}
	if err := r.changeSettings(start, b, request, base); err == nil {
		t.Fatal("non-host edited the room")
	}
	must(t, r.ready(start, a, true))
	must(t, r.changeSettings(start, a, request, base))
	if a.Ready || r.Config.Width != 100 || r.Config.IdleAfter != 0 || r.SettingsVersion != 1 {
		t.Fatal("new settings not applied")
	}
	if err := r.act(start, b, Action{Type: "ready"}); err != errSettingsChanged || b.Ready {
		t.Fatal("accepted stale ready")
	}
	vote := botRequest(r)
	if _, err := r.confirmBots(b, vote); err != nil {
		t.Fatal(err)
	}
	next := settingsAction(r, Settings{Hardcore, 4, "normal"})
	must(t, r.changeSettings(start, a, next, base))
	want := base
	want.Width, want.Height = 11, 14
	if b.Ready || b.BotReady || r.Config != want {
		t.Fatal("AI consent or old config carried over")
	}
	if _, err := r.confirmBots(b, vote); err == nil || b.Ready {
		t.Fatal("accepted stale AI vote")
	}
	for _, id := range []string{"p3", "p4"} {
		_, err := r.join(start, account.Identity{ID: id}, "socket"+id, false)
		must(t, err)
	}
	duel := Settings{Normal, 2, "easy"}
	if err := r.changeSettings(start, a, settingsAction(r, duel), base); err == nil {
		t.Fatal("settings removed an occupied seat")
	}
	r.disconnect(start, b, true)
	r.disconnect(start, r.Players["p3"], true)
	must(t, r.changeSettings(start, a, settingsAction(r, duel), base))
	if !slices.Equal(r.ids(), []string{"p1", "p4"}) {
		t.Fatal("shrinking a room renumbered an active connection")
	}
	readyAndStart(t, r, start)
	must(t, r.act(r.Started, a, Action{Type: "resign", Round: r.Round}))
	if r.Result.WinnerID != "p4" || len(r.results()) != 2 {
		t.Fatal("resized room scored against the wrong seats")
	}
	if err := r.act(r.Started, a, Action{Type: "ready", Round: r.Round, SettingsVersion: r.SettingsVersion}); err == nil {
		t.Fatal("legacy rematch bypassed waiting room")
	}
	backToWaiting(t, r, r.Started)
	if last := r.snapshot(start, "p4").LastResult; last == nil || last.Outcome != "win" {
		t.Fatal("returning before another player reads the result lost their outcome")
	}
	seq := r.Seq
	must(t, r.act(start, r.Players["p4"], Action{Type: "returnWaiting", RoomID: r.ID, Phase: PhaseEnded, Round: r.Round}))
	if r.Seq != seq || r.Settings != duel || r.ReturnedBy != a.ID {
		t.Fatal("a concurrent return reset the room twice")
	}
}

func TestQuickWaitingQueueChanges(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	server := NewManager(db, DefaultConfig())
	accounts := account.New(db, account.Options{})
	join := func(req JoinRequest) *Link {
		t.Helper()
		user, err := accounts.Authenticate(ctx, "guest", account.Input{}, "", "")
		must(t, err)
		link, err := server.Connect(ctx, user.Session, req)
		must(t, err)
		return link
	}
	host := join(JoinRequest{Mode: "quick"})
	load := func() *Room {
		t.Helper()
		var r Room
		found, err := db.Get(ctx, rooms+host.RoomID, &r)
		must(t, err)
		if !found {
			t.Fatal("room disappeared")
		}
		return &r
	}
	checkQueue := func(s Settings, expected bool) {
		t.Helper()
		var q queue
		_, err := db.Get(ctx, s.queueKey(), &q)
		must(t, err)
		if slices.Contains(q.Codes, host.RoomID) != expected {
			t.Fatalf("expected membership %t for %s, got %v", expected, s.queueKey(), q.Codes)
		}
	}
	original := load()
	settings := Settings{Hardcore, 3, "giant"}
	must(t, host.Act(ctx, settingsAction(original, settings)))
	checkQueue(original.Settings, false)
	checkQueue(settings, true)
	req := botRequest(load())
	must(t, host.Act(ctx, req))
	checkQueue(settings, false)
	no := false
	must(t, host.Act(ctx, Action{Type: "ready", Ready: &no, SettingsVersion: 1}))
	checkQueue(settings, true)
	if r := load(); len(r.Players) != 1 || r.BotInterval != 0 || r.Players["p1"].Ready || r.Players["p1"].BotReady {
		t.Fatal("cancelling kept provisional AI seats or votes")
	}
	if err := host.Act(ctx, req); err == nil {
		t.Fatal("replayed an old AI confirmation")
	}
	must(t, host.Act(ctx, botRequest(load())))
	expireCountdown(t, host)
	must(t, host.Act(ctx, Action{Type: "chat", RoomID: host.RoomID, Text: "private round"}))
	must(t, host.Act(ctx, Action{Type: "resign", Round: 1}))
	checkQueue(settings, false)
	must(t, host.Act(ctx, Action{Type: "returnWaiting", RoomID: host.RoomID, Phase: PhaseEnded, Round: 1}))
	checkQueue(settings, true)
	if r := load(); len(r.Players) != 1 || len(r.Chat) != 1 || r.Result != nil {
		t.Fatal("did not reopen the same human group")
	}
	stale := Action{Type: "chat", RoomID: host.RoomID, Phase: PhaseWaiting, Round: 1, Roster: load().Roster, Text: "old group"}
	newcomer := join(JoinRequest{Mode: "any"})
	if err := host.Act(ctx, stale); err == nil {
		t.Fatal("in-flight message delivered to a new opponent")
	}
	if r := load(); newcomer.RoomID != host.RoomID || len(r.Chat) != 0 || r.ReturnedBy != "" ||
		r.snapshot(time.Now(), newcomer.PlayerID).LastResult != nil {
		t.Fatal("new opponent inherited chat or previous result")
	}
}
