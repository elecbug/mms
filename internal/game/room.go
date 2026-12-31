package game

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/elecbug/mms/internal/account"
)

// RuleError contains a public message. Database and transport errors are private.
type RuleError string

func (e RuleError) Error() string { return string(e) }
func rule(s string) error         { return RuleError(s) }

const (
	ErrRequest       RuleError = "요청을 확인해 주세요."
	ErrPrivateSignIn RuleError = "비공개 대전은 로그인 후 이용할 수 있어요."
	ErrRoomFull      RuleError = "이미 대전 중이거나 자리가 없는 방이에요."
	ErrMissing       RuleError = "방을 찾을 수 없어요. 코드를 확인해 주세요."
	ErrReplaced      RuleError = "다른 창에서 이 방에 접속했어요."
	ErrStunned       RuleError = "지뢰를 밟아 잠시 행동할 수 없어요."
)

type Room struct {
	Settings
	ID              string
	Mode            string
	Config          Config
	Phase           string
	HostID          string        `json:",omitempty"`
	ReturnedBy      string        `json:",omitempty"`
	SettingsVersion uint64        `json:",omitempty"`
	PracticeVersion uint64        `json:",omitempty"`
	CountdownUntil  time.Time     `json:",omitzero"`
	WaitingSince    time.Time     `json:",omitzero"`
	QueueRenewAt    time.Time     `json:",omitzero"`
	Roster          uint64        `json:",omitempty"`
	BotInterval     time.Duration `json:",omitempty"`
	Seq             uint64
	Round           int
	Players         map[string]*seat
	Board           boardCells
	RevealedSafe    int
	Started         time.Time
	Finished        time.Time
	LastAction      time.Time
	ActionScoring   bool `json:",omitempty"`
	Result          *Result
	// A lone disconnected survivor must return before their own grace
	// expires to claim the win. This is never a public result.
	PendingDisconnect *Result `json:",omitempty"`
	Events            []Event
	Chat              []ChatMessage `json:",omitempty"`
}

// Rooms already in storage before game modes were added used one-hit rules.
func (r *Room) UnmarshalJSON(data []byte) error {
	type stored Room
	var saved stored
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	*r = Room(saved)
	// Messages stored before per-seat history began have no reliable
	// admission boundary. Never replay them or accept them as evidence.
	r.Chat = slices.DeleteFunc(r.Chat, func(m ChatMessage) bool { return m.SentAt == 0 })
	// Older rooms stored regular player outfits for bots.
	for _, p := range r.Players {
		if p != nil && p.Bot {
			p.Avatar = account.Avatar{}
			if p.BotLevel == 0 {
				p.BotLevel = defaultBotLevel
				r.BotInterval = botPace(p.BotLevel)
			}
		}
	}
	if r.GameMode == "" {
		r.GameMode = Hardcore
	}
	// Older hardcore rooms stored a detonated mine as a public tile.
	// Move it back into the eliminated player's view before resuming.
	if r.GameMode == Hardcore {
		for i, c := range r.Board {
			if c.Mine && c.OpenedBy != "" {
				if p := r.Players[c.OpenedBy]; p != nil {
					if p.Marks == nil {
						p.Marks = make(cellMarks)
					}
					p.Marks[i] = markHit
				}
				r.Board[i].OpenedBy = ""
			}
		}
	}
	if r.Capacity == 0 {
		r.Capacity = 2
		if r.Mode == "practice" {
			r.Capacity = 1
		}
	}
	if r.Level == "" {
		r.Level = "normal"
	}
	if r.Mode == "quick" && r.Phase == PhaseWaiting && r.WaitingSince.IsZero() && len(r.Events) > 0 {
		r.WaitingSince = time.UnixMilli(r.Events[0].AtUnixMs)
	}
	if !r.Settings.valid(r.Mode) {
		return fmt.Errorf("invalid stored room settings")
	}
	if r.Phase == PhaseWaiting {
		r.Config = r.Config.portrait()
		r.ensureHost()
	}
	if r.Phase == PhasePlaying || r.Phase == PhaseEnded {
		if !r.Config.validSize() || len(r.Board) != r.Config.Width*r.Config.Height ||
			r.RevealedSafe < 0 || r.RevealedSafe > r.safeTotal() {
			return fmt.Errorf("invalid stored board")
		}
	}
	return nil
}

func newRoom(code, mode string, settings Settings, cfg Config) *Room {
	if settings.GameMode == Normal || mode == "practice" {
		cfg.IdleAfter = 0
	}
	if mode == "practice" {
		cfg.ScoreRate = 0
	}
	return &Room{ID: code, Mode: mode, Settings: settings, Config: cfg, Phase: PhaseWaiting, Players: make(map[string]*seat)}
}

func (r *Room) log(now time.Time, kind, id, message string) *Event {
	r.Events = append(r.Events, Event{AtUnixMs: now.UnixMilli(), Type: kind, PlayerID: id, Message: message})
	if len(r.Events) > 12 {
		r.Events = r.Events[len(r.Events)-12:]
	}
	return &r.Events[len(r.Events)-1]
}

// Keep the seat IDs used by live connections, chat and private marks when
// shrinking a room. Fill vacant seats in the same order as the waiting UI.
func (r *Room) ids() []string {
	ids := make([]string, 0, r.Capacity)
	vacancies := r.Capacity - len(r.Players)
	for _, id := range seatIDs {
		if r.Players[id] != nil {
			ids = append(ids, id)
		} else if vacancies > 0 {
			ids = append(ids, id)
			vacancies--
		}
	}
	return ids
}

// A hidden result can go offline when nobody else can change the room.
// Count all human seats, including players who disconnected or left. An
// invitation code could admit another player even after a match ends.
func (r *Room) soloResult() bool {
	if r.Phase != PhaseEnded || (r.Mode != "practice" && r.Mode != "quick") {
		return false
	}
	humans := 0
	for _, p := range r.Players {
		if !p.Bot {
			humans++
		}
	}
	return humans == 1
}

// Opted-in practice has no opponent, automatic move or settlement. Its
// board and original start time survive disconnection until room expiry.
func (r *Room) keepsPractice() bool {
	return r.Mode == "practice" && r.Phase == PhasePlaying && r.PracticeVersion != 0 &&
		r.Capacity == 1 && len(r.Players) == 1
}

func (r *Room) canPause() bool { return r.keepsPractice() || r.soloResult() }

func (r *Room) seatLease() time.Duration {
	if r.canPause() {
		return SoloLease
	}
	return lease
}

// A returning hidden tab must not take a seat back from a newer connection.
// A result can change once on disconnect. In practice a final move can
// also be in flight, so compare the connection version instead.
func (r *Room) checkSoloResume(owner string, seq, practiceVersion uint64) error {
	for _, p := range r.Players {
		if p.Bot || p.Owner != owner || p.Left {
			continue
		}
		if practiceVersion != 0 {
			if r.Mode == "practice" && r.PracticeVersion == practiceVersion {
				return nil
			}
			return ErrReplaced
		}
		if r.soloResult() && (p.Connected && r.Seq == seq || !p.Connected && r.Seq > 0 && r.Seq-1 == seq) {
			return nil
		}
		return ErrReplaced
	}
	return ErrMissing
}

func (r *Room) join(now time.Time, user account.Identity, connection string, resume bool) (string, error) {
	for id, p := range r.Players {
		if !p.Bot && p.Owner == user.ID && !p.Left {
			p.Connection, p.Seen, p.Connected, p.DisconnectedAt = connection, now, true, time.Time{}
			p.Avatar = user.Avatar
			if r.Phase == PhaseWaiting {
				r.ensureHost()
			}
			if !r.canPause() {
				r.log(now, "reconnect", id, p.Name+" 님이 돌아왔어요.")
			}
			if pending := r.PendingDisconnect; pending != nil && pending.WinnerID == id {
				r.finish(now, *pending)
			}
			r.Seq++
			return id, nil
		}
	}
	if resume || r.Mode == "practice" && len(r.Players) > 0 {
		return "", ErrMissing
	}
	if r.Phase == PhasePlaying {
		return "", ErrRoomFull
	}
	// Keep the final scorecard until a different opponent joins.
	if r.Phase == PhaseEnded {
		if err := r.reopen(now, ""); err != nil {
			return "", err
		}
	}
	var id string
	for _, candidate := range r.ids() {
		if r.Players[candidate] == nil {
			id = candidate
			break
		}
	}
	if id == "" {
		return "", ErrRoomFull
	}
	if r.ReturnedBy != "" {
		// A new opponent must not inherit the last group's conversation.
		r.ReturnedBy, r.Chat = "", nil
	}
	if r.Mode == "quick" && len(r.Players) == 0 {
		r.WaitingSince = now
	}
	r.Players[id] = &seat{Player: Player{ID: id, Name: user.Name, Guest: user.Guest, Avatar: user.Avatar, Connected: true},
		Owner: user.ID, Connection: connection, Seen: now, ChatAfter: r.Seq, Marks: make(map[int]string)}
	r.rosterChanged()
	r.log(now, "join", id, user.Name+" 님이 입장했어요.")
	if r.Mode == "practice" {
		r.start(now)
	}
	r.Seq++
	return id, nil
}

func (r *Room) resetPlayers() {
	for _, p := range r.Players {
		if r.Phase == PhasePlaying {
			p.LastResult = nil
		}
		p.Combo, p.Score, p.SafeClicks, p.OpenedSafe, p.Ready = 0, 0, 0, 0, false
		p.LastOpen = nil
		p.NoBoardActions, p.LastAtHalf, p.WaitBonus = r.Phase == PhasePlaying, false, false
		p.Eliminated = ""
		p.BotReady = false
		if !p.Bot {
			p.BotLevel = 0
		}
		p.BotFocus, p.BotTarget, p.BotSeen = 0, 0, 0
		p.BotIntent = ""
		p.NextMove = time.Time{}
		p.StunnedUntil = time.Time{}
		p.Marks = make(map[int]string)
	}
}

func (r *Room) start(now time.Time) {
	// Practice rematches skip the waiting room.
	r.Config = r.Config.portrait()
	r.Round++
	// Keep the original rules when resuming a round saved before this
	// change. Pick the current rules at the start of every new round.
	r.ActionScoring = r.GameMode == Normal && r.Mode != "practice"
	r.CountdownUntil, r.ReturnedBy = time.Time{}, ""
	r.WaitingSince, r.QueueRenewAt = time.Time{}, time.Time{}
	r.Phase, r.Result, r.Events = PhasePlaying, nil, nil
	r.Started, r.LastAction, r.Finished = now, now, time.Time{}
	r.resetPlayers()
	r.generateBoard()
	r.scheduleBots(now)
	r.log(now, "start", "", fmt.Sprintf("중앙에서 %d칸을 열고 시작합니다.", r.RevealedSafe)).Tiles = r.RevealedSafe
}

func (r *Room) disconnect(now time.Time, p *seat, leave bool) {
	p.Connected, p.Ready, p.Connection, p.DisconnectedAt, p.Left = false, false, "", now, leave
	if leave {
		if r.Phase == PhasePlaying && p.Eliminated == "" {
			r.eliminate(now, p, "resign", p.Name+" 님이 기권했어요.")
		}
		if r.Phase == PhaseWaiting {
			r.releaseSeat(p.ID)
		}
		r.log(now, "leave", p.ID, p.Name+" 님이 나갔어요.")
	} else {
		if r.Phase == PhaseWaiting {
			r.rosterChanged()
		}
		if !r.canPause() {
			r.log(now, "disconnect", p.ID, p.Name+" 님의 연결이 끊겼어요.")
		}
	}
	r.Seq++
}

func (r *Room) releaseSeat(id string) {
	delete(r.Players, id)
	r.rosterChanged()
	// A replacement must never inherit another player's messages.
	r.Chat = slices.DeleteFunc(r.Chat, func(m ChatMessage) bool { return m.PlayerID == id })
}

func (r *Room) ready(now time.Time, p *seat, ready bool) error {
	if r.Phase == PhasePlaying {
		return rule("이미 게임이 시작됐어요.")
	}
	if r.Phase == PhaseEnded && r.Mode != "practice" {
		return ErrRequest
	}
	if p.Ready == ready {
		return nil
	}
	p.Ready = ready
	if ready {
		r.log(now, "ready", p.ID, p.Name+" 님이 준비됐어요.")
	} else {
		if !r.CountdownUntil.IsZero() {
			r.rosterChanged()
		}
		p.BotReady = false
		p.BotLevel = 0
		r.log(now, "unready", p.ID, p.Name+" 님이 준비를 취소했어요.")
	}
	r.Seq++
	if len(r.Players) != r.Capacity {
		return nil
	}
	for _, peer := range r.Players {
		if !peer.Bot && (!peer.Connected || !peer.Ready) {
			return nil
		}
	}
	if r.Mode == "practice" {
		r.start(now)
	} else {
		r.CountdownUntil = now.Add(countdown)
	}
	return nil
}

func (r *Room) act(now time.Time, p *seat, a Action) error {
	if !p.Connected {
		return ErrReplaced
	}
	// Switching quick rooms reuses the socket and can reuse round zero.
	// Older clients didn't send a room ID for board actions or ready.
	if a.RoomID != "" && a.RoomID != r.ID {
		return ErrRequest
	}
	if a.Type == "returnWaiting" {
		if a.RoomID != r.ID || a.Phase != PhaseEnded || a.Round != r.Round || r.Mode == "practice" {
			return ErrRequest
		}
		if r.Phase == PhaseWaiting && r.ReturnedBy != "" {
			return nil // A second player returned at the same time.
		}
		if r.Phase != PhaseEnded {
			return ErrRequest
		}
		return r.reopen(now, p.ID)
	}
	// Reopening a finished invitation resets the chat and ready flags
	// without changing the room ID or incrementing the round.
	if r.Phase == PhaseWaiting && a.Phase != "" && (a.Phase != PhaseWaiting || a.Round != r.Round) {
		return ErrRequest
	}
	if a.Type == "chat" {
		// A new player can join the reopened waiting room without
		// changing its ID, phase or round. Reject delayed group messages.
		if a.Roster != 0 && a.Roster != r.Roster {
			return rule("대기 인원이 바뀌었어요. 다시 확인해 주세요.")
		}
		return r.chat(now, p, a)
	}
	if a.Round != r.Round {
		return rule("새 게임이 시작됐어요.")
	}
	if a.Type == "ready" {
		if a.SettingsVersion != r.SettingsVersion {
			return errSettingsChanged
		}
		return r.ready(now, p, a.Ready == nil || *a.Ready)
	}
	if r.Phase != PhasePlaying {
		return rule("게임 중에만 사용할 수 있어요.")
	}
	if p.Eliminated != "" {
		return rule("이번 대전에서는 탈락했어요. 경기를 관전할 수 있어요.")
	}
	if a.Type == "resign" {
		r.eliminate(now, p, "resign", p.Name+" 님이 기권했어요.")
		r.Seq++
		return nil
	}
	if now.Before(p.StunnedUntil) {
		return ErrStunned
	}
	if a.X == nil || a.Y == nil || *a.X < 0 || *a.X >= r.Config.Width || *a.Y < 0 || *a.Y >= r.Config.Height {
		return ErrRequest
	}
	i := *a.Y*r.Config.Width + *a.X
	cell := r.Board[i]
	if p.Marks[i] == markHit {
		return rule("이미 확인한 지뢰예요.")
	}
	switch a.Type {
	case "mark":
		if cell.OpenedBy != "" {
			return rule("이미 열린 칸이에요.")
		}
		if p.Marks[i] == a.State {
			return nil
		}
		switch a.State {
		case "":
			delete(p.Marks, i)
		case MarkFlag, MarkQuestion:
			p.Marks[i] = a.State
		default:
			return ErrRequest
		}
	case "reveal", "chord":
		targets := []int{i}
		if a.Type == "chord" {
			var err error
			targets, err = r.chordTargets(i, p)
			if err != nil {
				return err
			}
		} else {
			if cell.OpenedBy != "" {
				return rule("이미 열린 칸이에요.")
			}
			if p.Marks[i] == MarkFlag {
				return rule("먼저 깃발을 지워 주세요.")
			}
		}
		// Check every target first. One wrong chord triggers just one mine
		// without opening an arbitrary prefix of safe cells.
		for _, j := range targets {
			if r.Board[j].Mine {
				r.hitMine(now, p, j)
				r.Seq++
				return nil
			}
		}
		opened := r.flood(targets, p.ID, p.Marks, a.Type == "chord" && cell.Value == 0)
		if opened == 0 {
			return rule("더 펼칠 수 있는 빈칸이 없어요.")
		}
		gain := r.awardOpen(now, p, opened)
		p.Combo++
		for _, peer := range r.Players {
			if peer != p {
				peer.Combo = 0
			}
		}
		p.OpenedSafe += opened
		p.SafeClicks++
		// Publish only successful opens. Mine hits (including wrong chords)
		// have already returned and stay in the affected seat's private marks.
		p.LastOpen = &SafeOpen{Seq: r.Seq + 1, Index: i}
		r.checkHalfway(opened)
		r.LastAction = now
		event := r.log(now, a.Type, p.ID, fmt.Sprintf("%s · %d칸  +%.1f", p.Name, opened, gain))
		event.Tiles, event.Points = opened, gain
		r.afterReveal(now, p)
	default:
		return ErrRequest
	}
	p.NoBoardActions = false
	r.Seq++
	return nil
}

func (r *Room) hitMine(now time.Time, p *seat, i int) {
	p.NoBoardActions = false
	// A hit belongs to the viewer in both modes. Leave the shared tile
	// covered and every other seat's flags and chord rules unchanged.
	p.Marks[i] = markHit
	if r.GameMode == Normal {
		p.StunnedUntil = now.Add(MineStun)
		p.Combo = 0
		p.Score = math.Round(10*(p.Score-MinePenalty)) / 10
		r.log(now, "hit", p.ID, fmt.Sprintf("지뢰를 밟았어요. −%d점", MinePenalty)).Points = -MinePenalty
		return
	}
	r.eliminate(now, p, "mine", p.Name+" 님이 지뢰를 밟았어요.")
}

func (r *Room) eliminate(now time.Time, p *seat, reason, message string) {
	p.Eliminated, p.Combo = reason, 0
	var remaining []string
	for id, peer := range r.Players {
		if peer.Eliminated == "" {
			remaining = append(remaining, id)
		}
	}
	switch len(remaining) {
	case 0:
		if reason == "disconnect" {
			r.finish(now, Result{Reason: "abandoned", Message: "플레이어들의 연결 시간이 초과됐어요."})
			return
		}
		r.finish(now, Result{LoserID: p.ID, Reason: reason, Message: message})
	case 1:
		result := Result{WinnerID: remaining[0], LoserID: p.ID, Reason: reason, Message: message}
		if reason == "disconnect" && !r.Players[result.WinnerID].Connected {
			r.PendingDisconnect = &result
			r.log(now, reason, p.ID, message)
			return
		}
		r.finish(now, result)
	default:
		// Do not keep a spectator waiting for several bots to finish
		// a large board once every human has been eliminated.
		if r.BotInterval > 0 && !slices.ContainsFunc(remaining, func(id string) bool { return !r.Players[id].Bot }) {
			r.finishByScore(now, "bots", "AI만 남아 현재 점수로 승패를 결정했어요.")
			return
		}
		r.log(now, reason, p.ID, message)
	}
}

func (r *Room) finish(now time.Time, result Result) {
	r.PendingDisconnect = nil
	r.Result = &result
	r.Phase, r.Finished = PhaseEnded, now
	r.log(now, "end", "", result.Message)
}

func (r *Room) safeTotal() int { return r.Config.Width*r.Config.Height - r.Config.MineCount }

// Include every seat after crediting the entire move that crossed halfway.
// If the starting flood crossed it, all scores were tied.
func (r *Room) checkHalfway(opened int) {
	half := (r.safeTotal() + 1) / 2
	if r.Capacity != 4 || r.RevealedSafe < half || r.RevealedSafe-opened >= half {
		return
	}
	var last *seat
	tied := false
	for _, p := range r.Players {
		switch {
		case last == nil || p.Score < last.Score:
			last, tied = p, false
		case p.Score == last.Score:
			tied = true
		}
	}
	if last != nil && !tied {
		last.LastAtHalf = true
	}
}

func (r *Room) afterReveal(now time.Time, actor *seat) {
	if r.RevealedSafe < r.safeTotal() {
		r.reconsiderBots(now, actor)
		return
	}
	if r.Mode == "practice" {
		r.finish(now, Result{WinnerID: "p1", Reason: "clear", Message: "모든 안전한 칸을 열었어요!"})
		return
	}
	r.finishByScore(now, "score", "안전한 칸을 모두 열었어요.")
}

func (r *Room) finishByScore(now time.Time, reason, message string) {
	best := math.Inf(-1)
	var leaders []string
	for _, id := range r.ids() {
		p := r.Players[id]
		if p.Eliminated != "" || p.Score < best {
			continue
		}
		if p.Score > best {
			best = p.Score
			leaders = leaders[:0]
		}
		leaders = append(leaders, id)
	}
	if len(leaders) > 1 {
		r.finish(now, Result{TiedIDs: leaders, Reason: "draw", Message: "최고 점수가 같아 공동 1위예요."})
		return
	}
	winner := leaders[0]
	result := Result{WinnerID: winner, Reason: reason, Message: message}
	if r.Capacity == 2 {
		for id := range r.Players {
			if id != winner {
				result.LoserID = id
			}
		}
	}
	r.finish(now, result)
}

func (r *Room) outcome(id string) string {
	switch {
	case r.Result == nil:
		return ""
	case r.Result.Reason == "abandoned":
		return "abandoned"
	case r.Result.WinnerID == id:
		return "win"
	case r.Result.Reason == "draw" && (len(r.Result.TiedIDs) == 0 || slices.Contains(r.Result.TiedIDs, id)):
		return "draw"
	default:
		return "loss"
	}
}

// advance runs in the same transaction as a join or move. Only the first
// server to commit a deadline transition can record the result.
func (r *Room) advance(now time.Time) {
	r.expireChat(now)
	validFor := r.seatLease()
	for _, p := range r.Players {
		if !p.Bot && p.Connected && now.Sub(p.Seen) >= validFor {
			r.disconnect(p.Seen.Add(validFor), p, false)
		}
	}
	for _, id := range r.ids() {
		p := r.Players[id]
		if p == nil || p.Connected || now.Sub(p.DisconnectedAt) < r.Config.DisconnectGrace {
			continue
		}
		switch r.Phase {
		case PhaseWaiting:
			r.releaseSeat(id)
			r.log(now, "leave", id, p.Name+" 님이 나갔어요.")
			r.Seq++
		case PhasePlaying:
			if p.Eliminated != "" || r.keepsPractice() {
				continue
			}
			r.eliminate(now, p, "disconnect", p.Name+" 님의 재접속 시간이 지났어요.")
			r.Seq++
			if r.Phase == PhaseEnded {
				return
			}
		}
	}
	if r.Phase == PhaseWaiting && !r.CountdownUntil.IsZero() && !now.Before(r.CountdownUntil) {
		r.start(now)
		r.Seq++
		return
	}
	if !r.autoRevealEnabled() || now.Sub(r.LastAction) < r.Config.IdleAfter {
		r.playBot(now)
		return
	}
	candidates := make([]int, 0, r.safeTotal()-r.RevealedSafe)
	for i, c := range r.Board {
		if !c.Mine && c.OpenedBy == "" {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) > 0 {
		r.open(candidates[randomIndex(len(candidates))], "auto")
		r.checkHalfway(1)
		for _, p := range r.Players {
			p.Combo = 0
		}
		r.LastAction = now
		r.log(now, "auto", "", "시간이 지나 안전한 칸 하나가 열렸어요.")
	}
	r.afterReveal(now, nil)
	r.Seq++
}

func (r *Room) autoRevealEnabled() bool {
	return r.Phase == PhasePlaying && r.PendingDisconnect == nil && r.Config.IdleAfter > 0
}

// Give the first connected human's server time to commit a shared game
// transition before another server attempts the same write. Every room
// update replaces the fallback timers. The game clock itself stays shared.
const transitionFallback = 250 * time.Millisecond

func (r *Room) deadlineFor(viewer string) time.Time {
	var ahead int
	for _, id := range seatIDs {
		if id == viewer {
			break
		}
		if p := r.Players[id]; p != nil && !p.Bot && p.Connected {
			ahead++
		}
	}
	next := r.CountdownUntil
	if r.autoRevealEnabled() {
		next = r.LastAction.Add(r.Config.IdleAfter)
	}
	if !next.IsZero() {
		next = next.Add(time.Duration(ahead) * transitionFallback)
	}
	if bot := r.nextBot(); bot != nil {
		due := bot.NextMove.Add(time.Duration(ahead) * time.Second)
		if next.IsZero() || due.Before(next) {
			next = due
		}
	}
	// Never postpone chat expiry, seat leases or disconnect grace.
	validFor := r.seatLease()
	for _, m := range r.Chat {
		if due := m.expiresAt(); next.IsZero() || due.Before(next) {
			next = due
		}
	}
	for _, p := range r.Players {
		if p.Bot {
			continue
		}
		due := p.Seen.Add(validFor)
		if !p.Connected {
			if r.Phase == PhaseEnded || p.Eliminated != "" || r.keepsPractice() {
				continue
			}
			due = p.DisconnectedAt.Add(r.Config.DisconnectGrace)
		}
		if next.IsZero() || due.Before(next) {
			next = due
		}
	}
	return next
}
