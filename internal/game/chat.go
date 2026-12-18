package game

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	chatHistory            = 30
	chatLength             = 120
	chatBurst              = 4
	chatInterval           = time.Second
	errChatText  RuleError = "채팅은 1~120자로 한 줄로 입력해 주세요."
	errChatRate  RuleError = "채팅을 너무 빨리 보내고 있어요. 잠시 후 다시 시도해 주세요."
)

// Chat belongs to the room across rounds. Check the room code so an input
// queued just before switching queues cannot be posted in the next room.
func (r *Room) chat(now time.Time, p *seat, a Action) error {
	if a.RoomID != r.ID || r.Mode == "practice" {
		return ErrRequest
	}
	text := strings.TrimSpace(a.Text)
	if utf8.RuneCountInString(text) > chatLength || !validChat(a.Text) {
		return errChatText
	}

	// The time at which this seat's allowance is fully replenished travels
	// with the room, so reconnecting to a different instance cannot reset it.
	refill := p.ChatRefill
	if refill.Before(now) {
		refill = now
	}
	if refill.Sub(now) > (chatBurst-1)*chatInterval {
		return errChatRate
	}
	p.ChatRefill = refill.Add(chatInterval)
	r.Seq++
	r.Chat = append(r.Chat, ChatMessage{ID: r.Seq, PlayerID: p.ID, Name: p.Name, Text: text})
	if len(r.Chat) > chatHistory {
		r.Chat = r.Chat[len(r.Chat)-chatHistory:]
	}
	return nil
}

// Reject control characters, line breaks and directional overrides. Allow
// joiners for compound emoji, but never accept an entirely invisible line.
func validChat(text string) bool {
	visible := false
	for _, c := range text {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) || c == '\u2028' || c == '\u2029' {
			return false
		}
		if unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.IsSymbol(c) || unicode.IsPunct(c) {
			visible = true
		}
	}
	return visible
}
