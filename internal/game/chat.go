package game

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/unicode/norm"
)

const (
	chatHistory             = 30
	chatTTL                 = 48 * time.Hour
	chatLength              = 120
	chatBurst               = 4
	chatInterval            = 2 * time.Second
	chatRepeat              = 8 * time.Second
	errChatText   RuleError = "채팅은 1~120자로 한 줄로 입력해 주세요."
	errChatRate   RuleError = "채팅을 너무 빨리 보내고 있어요. 잠시 후 다시 시도해 주세요."
	errChatURL    RuleError = "채팅에는 링크를 보낼 수 없어요."
	errChatRepeat RuleError = "같은 내용을 연달아 보낼 수 없어요. 잠시 후 다시 시도해 주세요."
)

func (m ChatMessage) expiresAt() time.Time {
	return time.UnixMilli(m.SentAt).Add(chatTTL)
}

// Heartbeats renew the room, never a message. Advance the room sequence
// even when expiry alone changes the transcript, including the last row.
func (r *Room) expireChat(now time.Time) {
	before := len(r.Chat)
	r.Chat = slices.DeleteFunc(r.Chat, func(m ChatMessage) bool { return !now.Before(m.expiresAt()) })
	if len(r.Chat) != before {
		r.Seq++
	}
}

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
	normalized := normalizeChat(text)
	if chatHasURL(normalized) {
		return errChatURL
	}
	key := strings.ReplaceAll(normalized, " ", "")
	cutoff := now.Add(-chatRepeat).UnixMilli()
	for _, m := range r.Chat {
		if m.PlayerID == p.ID && m.SentAt > cutoff && strings.ReplaceAll(normalizeChat(m.Text), " ", "") == key {
			return errChatRepeat
		}
	}
	p.ChatRefill = refill.Add(chatInterval)
	r.Seq++
	r.Chat = append(r.Chat, ChatMessage{ID: r.Seq, PlayerID: p.ID, Name: p.Name, Text: text, SentAt: now.UnixMilli()})
	if len(r.Chat) > chatHistory {
		r.Chat = r.Chat[len(r.Chat)-chatHistory:]
	}
	return nil
}

func chatIgnorable(c rune) bool {
	return unicode.In(c, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// Apply compatibility folding and strip invisible separators for moderation
// only. Preserve the original emoji, punctuation and case in the transcript.
func normalizeChat(text string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case chatIgnorable(c):
			return -1
		case unicode.IsSpace(c):
			return ' '
		case c == '。':
			return '.'
		}
		return unicode.ToLower(c)
	}, norm.NFKC.String(text))
}

var (
	chatURLPrefix = regexp.MustCompile(`[a-z][a-z0-9+.-]* *: */ */|(?:https?|ftps?|file|mailto|tel|javascript|data):\S|www\d*\.\S|localhost:\d|(?:^|\s)//[a-z0-9]`)
	chatMaskedDot = regexp.MustCompile(` *(?:\[(?:\.|dot)\]|\((?:\.|dot)\)) *| +\. *`)
	chatHost      = regexp.MustCompile(`(?:[\pL\pN-]+\.)+([a-z0-9-]+|[\pL\pN-]+)|\[[0-9a-f:]+\]`)
)

// Check bare domain endings against the offline suffix list so ordinary
// sentences, board coordinates and decimal scores can still contain dots.
func chatHasURL(text string) bool {
	if chatURLPrefix.MatchString(text) {
		return true
	}
	text = chatMaskedDot.ReplaceAllString(text, ".")
	for _, host := range chatHost.FindAllStringSubmatch(text, -1) {
		if _, err := netip.ParseAddr(strings.Trim(host[0], "[]")); err == nil {
			return true
		}
		if host[1] == "" {
			continue
		}
		tld, err := idna.ToASCII(host[1])
		if err != nil {
			continue
		}
		if _, known := publicsuffix.PublicSuffix(tld); known || tld == "onion" {
			return true
		}
	}
	return false
}

// Reject control characters, line breaks and directional overrides. Allow
// joiners for compound emoji, but never accept an entirely invisible line.
func validChat(text string) bool {
	visible := false
	for _, c := range text {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) || c == '\u2028' || c == '\u2029' {
			return false
		}
		if !chatIgnorable(c) && (unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.IsSymbol(c) || unicode.IsPunct(c)) {
			visible = true
		}
	}
	return visible
}
