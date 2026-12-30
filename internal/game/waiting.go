package game

import (
	"slices"
	"time"
)

const (
	countdown                    = 3 * time.Second
	errSettingsChanged RuleError = "방 설정이 바뀌었어요. 다시 확인해 주세요."
)

// A later arrival in a vacated lower-numbered seat cannot take over.
func (r *Room) ensureHost() {
	if p := r.Players[r.HostID]; p != nil && p.Connected && !p.Bot {
		return
	}
	r.HostID = ""
	for _, id := range seatIDs {
		if p := r.Players[id]; p != nil && p.Connected && !p.Bot {
			r.HostID = id
			return
		}
	}
}

// An explicit return keeps the chat for the same players. A new opponent
// joining a finished private room also reopens it, with a clean history.
func (r *Room) reopen(now time.Time, returnedBy string) error {
	for id, p := range r.Players {
		if p.Bot || p.Left || !p.Connected && now.Sub(p.DisconnectedAt) >= r.Config.DisconnectGrace {
			delete(r.Players, id)
		}
	}
	if returnedBy == "" {
		if len(r.Players) == r.Capacity {
			return ErrRoomFull
		}
		r.Chat = nil
	} else {
		r.Chat = slices.DeleteFunc(r.Chat, func(m ChatMessage) bool { return r.Players[m.PlayerID] == nil })
	}
	for id, p := range r.Players {
		// Members already have a settlement receipt. Guests and rooms
		// finished before match coins were introduced do not.
		if p.LastResult == nil {
			p.LastResult = &RoundSummary{Outcome: r.outcome(id), Score: p.Score}
		}
	}
	r.Phase, r.ReturnedBy, r.BotInterval = PhaseWaiting, returnedBy, 0
	r.ActionScoring = false
	r.Result, r.Board, r.Events, r.RevealedSafe = nil, nil, nil, 0
	r.Config = r.Config.portrait()
	r.Started, r.Finished, r.LastAction = time.Time{}, time.Time{}, time.Time{}
	r.WaitingSince = now
	r.resetPlayers()
	r.rosterChanged()
	r.Seq++
	return nil
}

func (r *Room) changeSettings(now time.Time, p *seat, a Action, base Config) error {
	if r.Mode == "practice" || r.Phase != PhaseWaiting || !p.Connected || p.Bot ||
		a.RoomID != r.ID || a.Phase != PhaseWaiting || a.Round != r.Round || a.Settings == nil || !a.Settings.valid(r.Mode) {
		return ErrRequest
	}
	if r.HostID != p.ID {
		return rule("방장만 설정을 변경할 수 있어요.")
	}
	if !r.CountdownUntil.IsZero() {
		return rule("카운트다운 중에는 설정을 바꿀 수 없어요.")
	}
	if a.Roster != r.Roster || a.SettingsVersion != r.SettingsVersion {
		return errSettingsChanged
	}
	if a.Settings.Capacity < len(r.Players) {
		return rule("현재 인원보다 적게 설정할 수 없어요.")
	}
	if *a.Settings == r.Settings {
		return nil
	}
	// Use the server defaults again so Normal can restore custom board
	// dimensions and Hardcore can restore the configured idle timer.
	cfg, err := base.Level(a.Settings.Level)
	if err != nil {
		return err
	}
	if a.Settings.GameMode == Normal {
		cfg.IdleAfter = 0
	}
	r.Settings, r.Config, r.WaitingSince = *a.Settings, cfg, now
	r.SettingsVersion++
	r.rosterChanged()
	for _, player := range r.Players {
		player.Ready = false
	}
	r.Seq++
	return nil
}
