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

func TestBotDifficultyConsent(t *testing.T) {
	r := pair(t)
	r.Capacity = 3
	a, b := r.Players["p1"], r.Players["p2"]
	req := botRequest(r)
	for _, level := range []int{-1, 11} {
		req.BotLevel = level
		if _, err := r.confirmBots(a, req); err != ErrRequest || a.BotReady {
			t.Fatal("accepted invalid AI level", level)
		}
	}
	req.BotLevel = 10
	if fill, err := r.confirmBots(a, req); err != nil || fill || a.BotLevel != 10 {
		t.Fatal("missing proposal", err)
	}
	for _, p := range []*seat{a, b} {
		if fill, err := r.confirmBots(p, botRequest(r)); err == nil || fill || b.BotReady || a.BotLevel != 10 {
			t.Fatal("silently changed a pending vote to automatic")
		}
	}
	must(t, r.ready(start, a, false))
	if a.BotLevel != 0 || a.BotReady {
		t.Fatal("cancelled proposal still set")
	}
	req.BotLevel = 3
	_, err := r.confirmBots(b, req)
	must(t, err)
	if fill, err := r.confirmBots(a, req); err != nil || !fill {
		t.Fatal("expected unanimous consent", err)
	}
	must(t, r.startWithBots(nil, start)) // Manual levels need no profile reads.
	r.advance(start.Add(3 * time.Second))
	if r.Players["p3"].BotLevel != 3 || a.BotLevel != 0 || b.BotLevel != 0 || r.BotInterval != botPace(3) {
		t.Fatal("wrong level on start")
	}
}

func TestAutomaticBotLevels(t *testing.T) {
	if autoBotLevel(100000) != 5 {
		t.Fatal("challenge levels must be selected explicitly")
	}
	for i, floor := range []float64{-100, 250, 1000, 2000, 5000} {
		if autoBotLevel(floor) != i+1 || i > 0 && (autoBotLevel(floor-0.1) != i || botPace(i) <= botPace(i+1)) {
			t.Fatal("wrong level or pace at", floor)
		}
	}
}

func TestChallengeBotPace(t *testing.T) {
	if len(BotLevels) != 10 {
		t.Fatal("expected ten selectable AI levels")
	}
	for i, ms := range []int{1800, 1300, 900, 550, 280} {
		level := i + 6
		r := table(t, Normal, 2)
		knownBoard(r, 0, 143)
		r.open(1, "start")
		bot := r.Players["p2"]
		bot.Marks[0] = markHit
		bot.Bot, bot.BotLevel, r.BotInterval = true, level, botPace(level)
		r.scheduleBots(start)
		due := start.Add(time.Duration(ms) * time.Millisecond)
		if !bot.NextMove.Equal(due) || bot.BotIntent != botDeduction || r.deadlineFor("p1") != due {
			t.Fatalf("level %d scheduled %s for %v", level, bot.BotIntent, bot.NextMove.Sub(start))
		}
		r.advance(due.Add(-time.Nanosecond))
		if bot.SafeClicks != 0 {
			t.Fatal("bot moved before the deadline")
		}
		r.advance(due)
		if bot.SafeClicks != 1 || bot.Score <= 0 {
			t.Fatal("bot did not make a scored move at the deadline")
		}
	}
}

func stalledBot(t *testing.T, mode string, level int) (*Room, *seat) {
	t.Helper()
	r := table(t, mode, 2)
	r.Config.Width, r.Config.Height = 4, 4
	knownBoard(r, 1, 15)
	r.open(0, "start")
	bot := r.Players["p2"]
	bot.Bot, bot.BotLevel, bot.BotFocus = true, level, 16
	r.BotInterval = botPace(level)
	r.planBotMove(bot, start.Add(r.BotInterval), false)
	return r, bot
}

func TestBotStalemateByMode(t *testing.T) {
	for level := 1; level <= len(BotLevels); level++ {
		r, bot := stalledBot(t, Normal, level)
		due := bot.NextMove
		if bot.BotIntent != botGuess || bot.BotTarget != 6 ||
			due.Before(start.Add(8*time.Second)) || due.After(start.Add(9500*time.Millisecond)) {
			t.Fatal("normal should save the bonus before choosing a nearby guess", level, bot.BotTarget, due)
		}
		before := r.Seq
		r.advance(due.Add(-time.Nanosecond))
		if r.Seq != before || r.RevealedSafe != 1 || r.pool(due) != 4 {
			t.Fatal("moved before collecting the bonus")
		}
		r.advance(due)
		if bot.OpenedSafe != 1 || bot.Score != 10+1+4 || bot.BotFocus != 6 || r.pool(due) != 0 {
			t.Fatal("did not collect the bonus via ordinary scoring", bot.Score)
		}

		r, bot = stalledBot(t, Hardcore, level)
		due = r.LastAction.Add(r.Config.IdleAfter)
		if r.nextBot() != nil || bot.BotTarget != 0 || !r.deadlineFor("p1").Equal(due) {
			t.Fatal("hardcore should wait for the room's idle timer")
		}
		before = r.Seq
		for second := 1; second < 8; second++ {
			r.advance(start.Add(time.Duration(second) * time.Second))
		}
		if r.Seq != before || bot.Score != 0 || !bot.NextMove.IsZero() {
			t.Fatal("polling rerolled a mistake or moved during idle wait")
		}
		r.advance(due)
		if r.RevealedSafe != 2 || bot.BotSeen != 2 || bot.Score != 0 || bot.BotFocus != 16 ||
			r.Events[len(r.Events)-1].Type != "auto" || (!bot.NextMove.IsZero() && !bot.NextMove.After(due)) {
			t.Fatal("hardcore did not reconsider after the auto-open")
		}
	}
}

func TestBotReconsidersWhenSomeoneOpensATile(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		r, bot := stalledBot(t, mode, 2)
		knownBoard(r, 1, 4)
		r.open(0, "start")
		r.planBotMove(bot, start.Add(r.BotInterval), false)
		// Opening 5 proves that the other two neighbors of 0 are mines.
		now := start.Add(time.Second)
		must(t, r.act(now, r.Players["p1"], cellAction(r, "reveal", 5)))
		if bot.BotIntent != botDeduction || bot.BotTarget == 0 || bot.BotSeen != 2 ||
			!bot.NextMove.Equal(now.Add(r.BotInterval)) {
			t.Fatal("wait did not end when a safe option appeared", mode, bot)
		}
	}
	r, bot := stalledBot(t, Normal, 2)
	initial := bot.NextMove
	now := initial.Add(-time.Second)
	// A new clue, but still no deduction at level 2. A previous
	// decision to wait cannot cash in a bonus that someone else took.
	must(t, r.act(now, r.Players["p1"], cellAction(r, "reveal", 4)))
	r.advance(initial)
	if bot.BotIntent != botGuess || bot.NextMove.Before(now.Add(botBonusWait)) || bot.Score != 0 {
		t.Fatal("did not restart bonus wait after a safe reveal")
	}
}

func TestBotPlanSurvivesReloadAndChangesWithClues(t *testing.T) {
	r := table(t, Normal, 2)
	knownBoard(r, 0, 50)
	r.open(1, "start")
	bot := r.Players["p2"]
	bot.Bot, bot.BotLevel = true, 4
	r.BotInterval = botPace(bot.BotLevel)
	r.planBotMove(bot, start.Add(r.BotInterval), false)
	due := bot.NextMove
	if due.Before(start.Add(botBonusWait)) || bot.BotTarget == 0 || bot.BotIntent != botGuess {
		t.Fatal("uncertain guess should wait for the bonus")
	}
	data, err := json.Marshal(r)
	must(t, err)
	var resumed Room
	must(t, json.Unmarshal(data, &resumed))
	if p := resumed.Players["p2"]; p.BotTarget != bot.BotTarget || p.BotIntent != botGuess || !p.NextMove.Equal(due) {
		t.Fatal("reload changed the pending move")
	}
	// Another player opened enough clues to prove 0 a mine. The bot
	// should pause to reconsider instead of clicking it or instantly moving.
	bot.BotTarget = 1
	for _, i := range []int{2, 12, 13} {
		r.open(i, "p1")
	}
	before := r.Seq
	r.advance(due)
	if bot.BotTarget <= 1 || !bot.NextMove.After(due) || bot.Score != 0 || r.Seq <= before {
		t.Fatal("stale plan not replaced with a fresh deadline")
	}
	r.advance(bot.NextMove)
	if bot.BotFocus == 0 {
		t.Fatal("bot stalled after replanning")
	}
}

func TestBotTurnAndRematch(t *testing.T) {
	for _, mode := range []string{Normal, Hardcore} {
		r := newRoom("AIROOM", "create", Settings{mode, 4, "normal"}, DefaultConfig())
		_, err := r.join(readyAt, account.Identity{ID: "guest", Guest: true}, "human", false)
		must(t, err)
		human := r.Players["p1"]
		if fill, err := r.confirmBots(human, botRequest(r)); err != nil || !fill {
			t.Fatal("solo vote should start the match", err)
		}
		must(t, r.startWithBots(nil, readyAt))
		if r.nextBot() != nil || !r.deadlineFor(human.ID).Equal(start) || len(r.Board) != 0 {
			t.Fatal("AI round did not wait for the countdown")
		}
		r.advance(start)
		if len(r.Players) != 4 || r.BotInterval != 5*time.Second || r.Round != 1 || r.RevealedSafe < 9 {
			t.Fatal("missing bots, wrong default pace or no opening")
		}
		for _, id := range []string{"p2", "p3", "p4"} {
			p := r.Players[id]
			if !p.Bot || !p.Connected || p.Owner != "" || p.Connection != "" || p.BotReady || p.BotLevel != 2 {
				t.Fatalf("invalid bot seat %s", id)
			}
			if p.Avatar != (account.Avatar{}) {
				t.Fatalf("bot %s uses player cosmetics", id)
			}
		}
		// Each neighbor of the open zero is safe and numbered. No
		// frontier guess or large opening can affect this timing check.
		knownBoard(r, 2, 24)
		r.open(0, "start")
		r.scheduleBots(start)
		due := r.deadlineFor(human.ID)
		if due.Before(start.Add(r.BotInterval)) || due.After(start.Add(r.BotInterval+2*time.Second)) {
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
		backToWaiting(t, r, due)
		req := botRequest(r)
		req.BotLevel = 10
		if fill, err := r.confirmBots(human, req); err != nil || !fill {
			t.Fatal("could not choose new bots in the waiting room", err)
		}
		must(t, r.startWithBots(nil, due))
		next := due.Add(3 * time.Second)
		r.advance(next)
		if r.Round != 2 || r.Phase != PhasePlaying || r.Players["p2"].BotLevel != 10 || !r.deadlineFor(human.ID).After(next) {
			t.Fatal("bots blocked a rematch")
		}
		must(t, r.act(next, human, Action{Type: "resign", Round: 2}))
		_, err = r.join(next, account.Identity{ID: "other"}, "another", false)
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
		_, err := r.join(readyAt, account.Identity{ID: "guest", Guest: true}, "human", false)
		must(t, err)
		if fill, err := r.confirmBots(r.Players["p1"], botRequest(r)); err != nil || !fill {
			t.Fatal("could not confirm AI player", err)
		}
		must(t, r.startWithBots(nil, readyAt))
		r.advance(start)
		knownBoard(r, 0)
		r.open(1, "start")
		bot := r.Players["p2"]
		// Force a slip onto an uncertain frontier mine. Restore the
		// other options before the click so the bot can resume.
		for i := 1; i < len(r.Board); i++ {
			bot.Marks[i] = MarkFlag
		}
		r.planBotMove(bot, start.Add(time.Second), true)
		if bot.BotIntent != botSlip || bot.BotTarget != 1 {
			t.Fatal("a mistake should allow a risky edge click")
		}
		bot.Marks = make(cellMarks)
		due := bot.NextMove
		r.advance(due)
		if mode == Hardcore {
			if bot.Eliminated != "mine" || r.Phase != PhaseEnded || r.Result.WinnerID != "p1" || len(r.results()) != 0 {
				t.Fatal("hardcore mine did not eliminate bot")
			}
			continue
		}
		if bot.Score != -MinePenalty || !bot.NextMove.After(due.Add(MineStun)) || r.Phase != PhasePlaying || len(r.snapshot(due, "p1").Revealed) != 1 {
			t.Fatal("normal bot did not receive a private mine penalty and stun")
		}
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

func TestSoloBotPerkSettlement(t *testing.T) {
	ctx, db := t.Context(), testDB(t)
	const owner = "solo"
	must(t, db.Run(ctx, func(tx storage.Tx) error {
		return tx.Put("mms_stats/"+owner, account.Stats{}, time.Time{})
	}))
	for round := 1; round <= 10; round++ {
		at := readyAt.Add(time.Duration(round) * time.Minute)
		r := newRoom("AIROOM", "create", Settings{Normal, 4, "normal"}, DefaultConfig())
		id, err := r.join(at, account.Identity{ID: owner}, "human", false)
		must(t, err)
		request := botRequest(r)
		request.BotLevel = 6 + (round-1)%5
		if fill, err := r.confirmBots(r.Players[id], request); err != nil || !fill {
			t.Fatal("could not start solo match", err)
		}
		must(t, r.startWithBots(nil, at))
		r.advance(r.CountdownUntil)
		knownBoard(r, 0, 143)
		must(t, r.act(r.Started.Add(time.Second), r.Players[id], cellAction(r, "reveal", 80)))
		if r.outcome(id) != "win" {
			t.Fatal("expected human to win the round")
		}
		must(t, db.Run(ctx, func(tx storage.Tx) error { return r.recordResults(tx, r.results()) }))
		var stats account.Stats
		_, err = db.Get(ctx, "mms_stats/"+owner, &stats)
		must(t, err)
		if a := stats.Achievements["laser"]; (a.EarnedAt > 0) != (round == 10) || a.ClaimedAt != 0 || stats.Inventory["laser"].GrantedAt != 0 {
			t.Fatalf("unexpected laser achievement after round %d: %+v", round, a)
		}
		if stats.AI == nil || stats.AI.Scores.Wins != round || stats.Wins != 0 || stats.QuickStreak != 0 {
			t.Fatal("solo match did not stay in the AI history")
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
			expireCountdown(t, second)
			r := load()
			if r.Phase != PhasePlaying || !r.Players["p4"].Bot || r.Players["p4"].BotLevel != 4 || r.BotInterval != botPace(4) {
				t.Fatal("expected equal weighting of player averages and faster turns for higher scores", r.BotInterval)
			}
			data, err := json.Marshal(r.snapshot(time.Now(), first.PlayerID))
			must(t, err)
			for _, key := range []string{"BotInterval", "NextMove", "BotFocus", "BotTarget", "BotIntent", "BotSeen", "AverageScore", a.Session.ID, b.Session.ID} {
				if strings.Contains(string(data), key) {
					t.Fatalf("private field %s leaked", key)
				}
			}
			if found, err := right.Get(ctx, q.settings().queueKey(), &queue{}); err != nil || found {
				t.Fatal("AI match still queued", err)
			}
			// Drive the deadline check from a guaranteed playable edge.
			knownBoard(r, 2, 24)
			r.open(0, "start")
			r.scheduleBots(r.Started)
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
			for _, session := range []account.Session{a.Session, b.Session} {
				s, err := service.Stats(ctx, session)
				must(t, err)
				if s.AI == nil || s.AI.Scores.Losses != 1 || s.AI.ByBotLevel["4"].Games != 1 || len(s.AI.Recent) != 1 ||
					s.AI.Recent[0].BotCount != 1 || s.AI.Recent[0].BotLevel != 4 || s.AI.Recent[0].RoomType != "quick" {
					t.Fatal("missing or duplicated AI game for a signed-in participant", s.AI)
				}
			}
			// A robot cannot return to the waiting room by itself.
			for _, link := range []*Link{first, second, third} {
				must(t, link.Disconnect(ctx, true))
			}
			if found, err := right.Get(ctx, rooms+first.RoomID, &Room{}); err != nil || found {
				t.Fatal("a bot kept the finished public room", err)
			}
			// Leaving as the sole human ends the match and removes the
			// room in the same transaction that awards the result.
			solo, err := peer.Connect(ctx, a.Session, q)
			must(t, err)
			var waiting Room
			_, err = left.Get(ctx, rooms+solo.RoomID, &waiting)
			must(t, err)
			must(t, solo.Act(ctx, botRequest(&waiting)))
			expireCountdown(t, solo)
			must(t, solo.Disconnect(ctx, true))
			if found, err := left.Get(ctx, rooms+solo.RoomID, &Room{}); err != nil || found {
				t.Fatal("sole human left a finished public room", err)
			}
			stats, err = service.Stats(ctx, a.Session)
			must(t, err)
			if stats.AI == nil || stats.AI.Scores.Losses != 2 || len(stats.AI.Recent) != 2 {
				t.Fatal("last departure lost the AI result")
			}
		})
	}
}
