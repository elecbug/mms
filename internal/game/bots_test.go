package game

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/elecbug/mms/internal/account"
	"github.com/elecbug/mms/internal/storage"
	"github.com/elecbug/mms/tests/identity"
)

func botRequest(r *Room) Action {
	return Action{Type: "startAI", RoomID: r.ID, Phase: r.Phase, Round: r.Round,
		BotCount: r.Capacity - len(r.Players), Roster: r.Roster}
}

func TestBotConsentFollowsWaitingPlayers(t *testing.T) {
	r := pair(t)
	a, b := r.Players["p1"], r.Players["p2"]
	if _, err := r.confirmBots(a, botRequest(r)); err == nil {
		t.Fatal("full room accepted bots")
	}
	r.Capacity = 3
	request := botRequest(r)
	for _, bad := range []Action{{Type: "startAI"}, {RoomID: r.ID, Phase: PhaseWaiting, BotCount: 2, Roster: r.Roster}} {
		if _, err := r.confirmBots(a, bad); err == nil || a.Ready {
			t.Fatal("invalid request readied the seat")
		}
	}
	must(t, r.ready(start, b, true))
	if fill, err := r.confirmBots(a, request); err != nil || fill || !a.BotReady || !a.Ready {
		t.Fatal("normal ready must not authorize AI", err)
	}
	must(t, r.ready(start, a, false))
	if a.BotReady {
		t.Fatal("unready kept consent")
	}
	_, err := r.confirmBots(a, request)
	must(t, err)
	r.disconnect(start, b, false)
	if _, err := r.confirmBots(a, botRequest(r)); err == nil || a.BotReady || a.Ready {
		t.Fatal("disconnected seat could be filled")
	}
	r.advance(start.Add(r.Config.DisconnectGrace))
	_, err = r.join(start.Add(time.Minute), account.Identity{ID: "new", Name: "New"}, "new", false)
	must(t, err)
	if _, err := r.confirmBots(a, request); err == nil || a.BotReady {
		t.Fatal("old confirmation applied to a different person with the same seat count")
	}
}

func TestBotTurnAndRematch(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		r := newRoom("AIROOM", "create", Settings{mode, 4, "normal"}, DefaultConfig())
		_, err := r.join(start, account.Identity{ID: "guest", Guest: true}, "human", false)
		must(t, err)
		human := r.Players["p1"]
		if fill, err := r.confirmBots(human, botRequest(r)); err != nil || !fill {
			t.Fatal("solo vote should start the match", err)
		}
		must(t, r.startWithBots(nil, start))
		if len(r.Players) != 4 || r.BotInterval != 2700*time.Millisecond || r.Round != 1 || r.RevealedSafe < 9 {
			t.Fatal("missing bots, wrong default pace or no opening")
		}
		for _, id := range []string{"p2", "p3", "p4"} {
			p := r.Players[id]
			if !p.Bot || !p.Connected || p.Owner != "" || p.Connection != "" || p.BotReady {
				t.Fatalf("invalid bot seat %s", id)
			}
			if p.Avatar != (account.Avatar{}) {
				t.Fatalf("bot %s uses player cosmetics", id)
			}
		}
		due := r.deadlineFor(human.ID)
		if !due.Equal(start.Add(r.BotInterval)) {
			t.Fatal("incorrect first move time", due)
		}
		seq := r.Seq
		r.advance(due.Add(-time.Nanosecond))
		if r.Seq != seq {
			t.Fatal("acted before deadline")
		}
		r.advance(due)
		r.advance(due)
		if r.Seq != seq+1 || !r.deadlineFor(human.ID).After(due) {
			t.Fatal("duplicate or missing turn")
		}
		for _, id := range r.ids()[1:] {
			if !r.Players[id].Connected {
				t.Fatal("bot expired as an idle socket")
			}
		}
		must(t, r.act(due, human, Action{Type: "resign", Round: 1}))
		if r.Phase != PhaseEnded || r.outcome(human.ID) != "loss" || r.nextBot() != nil || len(r.results()) != 0 {
			t.Fatal("match continued or recorded stats without any human players")
		}
		must(t, r.ready(due, human, true))
		if r.Round != 2 || r.Phase != PhasePlaying || r.nextBot() == nil || !r.deadlineFor(human.ID).After(due) {
			t.Fatal("bots blocked a rematch")
		}
		must(t, r.act(due, human, Action{Type: "resign", Round: 2}))
		_, err = r.join(due, account.Identity{ID: "other"}, "another", false)
		must(t, err)
		if len(r.Players) != 2 || r.BotInterval != 0 || r.Phase != PhaseWaiting {
			t.Fatal("replacement players inherited old bots")
		}
	}
}

func TestBotAppearanceInSavedRoom(t *testing.T) {
	r := table(t, Normal, 2)
	// Old AI seats wore outfits that were also available to people.
	look := account.Avatar{Fur: "silver", Head: "beanie", Hat: "mint", Glasses: "visor", Right: "pick"}
	r.Players["p1"].Avatar = look
	r.Players["p2"].Avatar = look
	r.Players["p2"].Bot = true
	data, err := json.Marshal(r)
	must(t, err)
	var restored Room
	must(t, json.Unmarshal(data, &restored))
	players := restored.snapshot(start, "p1").Players
	if players[0].Bot || players[0].Avatar != look || !players[1].Bot || players[1].Avatar != (account.Avatar{}) {
		t.Fatal("only the server-assigned bot seat should use the robot cat")
	}
}

func TestBotMineRules(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		r := newRoom("AIROOM", "quick", Settings{mode, 2, "normal"}, DefaultConfig())
		_, err := r.join(start, account.Identity{ID: "guest", Guest: true}, "human", false)
		must(t, err)
		must(t, r.startWithBots(nil, start))
		knownBoard(r, 0)
		bot := r.Players["p2"]
		// Force a blind guess by making only the mine selectable.
		for i := 1; i < len(r.Board); i++ {
			bot.Marks[i] = MarkFlag
		}
		r.BotInterval = time.Second
		due := bot.NextMove
		r.advance(due)
		if mode == Hardcore {
			if bot.Eliminated != "mine" || r.Phase != PhaseEnded || r.Result.WinnerID != "p1" || len(r.results()) != 0 {
				t.Fatal("hardcore mine did not eliminate bot")
			}
			continue
		}
		if bot.Score != -MinePenalty || !bot.NextMove.Equal(due.Add(MineStun)) || r.Phase != PhasePlaying || len(r.snapshot(due, "p1").Revealed) > 0 {
			t.Fatal("normal bot did not receive a private mine penalty and stun")
		}
		bot.Marks = cellMarks{0: markHit}
		r.advance(bot.NextMove.Add(-time.Nanosecond))
		if bot.OpenedSafe != 0 {
			t.Fatal("bot acted during a stun")
		}
		r.advance(bot.NextMove)
		if bot.OpenedSafe == 0 {
			t.Fatal("bot failed to resume")
		}
	}
}

func TestBotMatchAcrossServers(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			var left, right storage.DB
			if backend == "firestore" {
				left, right = emulatorClients(t)
			} else {
				left = testDB(t)
				right = left
			}
			ctx := t.Context()
			service := account.New(left, identity.Options())
			a, err := identity.Signup(ctx, service, "aa", account.Input{Name: "Alice", Password: "a-long-password"}, "")
			must(t, err)
			b, err := identity.Signup(ctx, service, "bb", account.Input{Name: "Bob", Password: "b-long-password"}, "")
			must(t, err)
			guest, err := service.Authenticate(ctx, "guest", account.Input{}, "", "")
			must(t, err)
			must(t, left.Run(ctx, func(tx storage.Tx) error {
				// Different history lengths, including a legacy profile.
				if err := tx.Put("mms_stats/"+a.Session.ID, account.Stats{Scores: account.ScoreSummary{AverageScore: 1000, Games: 20}, QuickStreak: 9}, time.Time{}); err != nil {
					return err
				}
				return tx.Put("mms_stats/"+b.Session.ID, account.Stats{Recent: []account.Match{{Score: 3000, Outcome: "win"}}}, time.Time{})
			}))
			server, peer := NewManager(left, DefaultConfig()), NewManager(right, DefaultConfig())
			q := JoinRequest{Mode: "quick", Capacity: 4}
			first, err := server.Connect(ctx, a.Session, q)
			must(t, err)
			second, err := peer.Connect(ctx, b.Session, q)
			must(t, err)
			third, err := server.Connect(ctx, guest.Session, q)
			must(t, err)
			load := func() *Room {
				t.Helper()
				var room Room
				found, err := right.Get(ctx, rooms+first.RoomID, &room)
				must(t, err)
				if !found {
					t.Fatal("missing room")
				}
				return &room
			}
			req := botRequest(load())
			must(t, first.Act(ctx, req))
			must(t, second.Act(ctx, req))
			if r := load(); r.Phase != PhaseWaiting || len(r.Players) != 3 {
				t.Fatal("started without all votes")
			}
			must(t, third.Act(ctx, req))
			r := load()
			if r.Phase != PhasePlaying || !r.Players["p4"].Bot || r.BotInterval != botInterval(2000) ||
				!(botInterval(0) > botInterval(1000) && botInterval(1000) > r.BotInterval && r.BotInterval > botInterval(5000)) {
				t.Fatal("expected equal weighting of player averages and faster turns for higher scores", r.BotInterval)
			}
			data, err := json.Marshal(r.snapshot(time.Now(), first.PlayerID))
			must(t, err)
			for _, key := range []string{"BotInterval", "NextMove", "AverageScore", a.Session.ID, b.Session.ID} {
				if strings.Contains(string(data), key) {
					t.Fatalf("private field %s leaked", key)
				}
			}
			if found, err := right.Get(ctx, q.settings().queueKey(), &queue{}); err != nil || found {
				t.Fatal("AI match still queued", err)
			}
			if !r.deadlineFor(first.PlayerID).Before(r.deadlineFor(second.PlayerID)) {
				t.Fatal("all servers would compete to drive each turn")
			}
			r.disconnect(r.Started, r.Players[first.PlayerID], false)
			if !r.deadlineFor(second.PlayerID).Equal(r.nextBot().NextMove) {
				t.Fatal("another player did not take over the next turn")
			}
			if err := first.Act(ctx, req); err == nil {
				t.Fatal("duplicate confirmation accepted")
			}
			must(t, third.Act(ctx, Action{Type: "resign", Round: 1}))
			must(t, second.Act(ctx, Action{Type: "resign", Round: 1}))
			must(t, first.Act(ctx, Action{Type: "resign", Round: 1}))
			stats, err := service.Stats(ctx, a.Session)
			must(t, err)
			if load().Phase != PhaseEnded || stats.QuickStreak != 9 || stats.Scores.Games != 20 || stats.Losses != 0 {
				t.Fatal("bot round changed human stats")
			}
		})
	}
}
