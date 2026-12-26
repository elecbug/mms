package account

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/elecbug/mms/internal/storage"
)

var (
	ErrMessage   = errors.New("메시지 내용을 1~500자로 입력해 주세요.")
	ErrInboxFull = errors.New("받는 사람에게 아직 표시하지 못한 알림이 100개 있어요. 나중에 다시 보내 주세요.")
	ErrNotice    = errors.New("알림 상태가 바뀌었어요. 다시 확인해 주세요.")
)

const (
	inboxLimit  = 100
	noticeLease = 30 * time.Second
)

func inboxKey(id string) string { return "mms_inbox/" + id }

func (s *Service) SendMessage(ctx context.Context, token, name, text string) error {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	return s.deliver(ctx, token, name, InboxEntry{Text: text})
}

func validMessage(text string) bool {
	if utf8.RuneCountInString(text) > 500 {
		return false
	}
	visible := false
	for _, r := range text {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return false
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsSymbol(r) || unicode.IsPunct(r) {
			visible = true
		}
	}
	return visible
}

type InboxEntry struct {
	ID        int64  `json:"id"`
	CreatedAt int64  `json:"createdAt"`
	Item      string `json:"item,omitempty"`
	Text      string `json:"text,omitempty"`
}

// Entries are newest first. Only this projection is returned to the reader.
type Inbox struct {
	Entries     []InboxEntry `json:"entries"`
	ReadThrough int64        `json:"readThrough"`
}

// Viewing the inbox and acknowledging a popup are independent. At most one
// visible client can hold the oldest unacknowledged entry at a time.
type mailbox struct {
	Inbox
	ShownThrough int64
	Claim        string `json:",omitempty"`
	ClaimUntil   int64  `json:",omitempty"`
}

func (b *mailbox) latest() int64 {
	if len(b.Entries) == 0 {
		return 0
	}
	return b.Entries[0].ID
}

func (b *mailbox) add(entry InboxEntry, now int64) error {
	if len(b.Entries) == inboxLimit {
		// Never evict an undelivered notification, including an active claim.
		if b.Entries[inboxLimit-1].ID > b.ShownThrough {
			return ErrInboxFull
		}
		b.Entries = b.Entries[:inboxLimit-1]
	}
	entry.ID, entry.CreatedAt = b.latest()+1, now
	b.Entries = append([]InboxEntry{entry}, b.Entries...)
	return nil
}

func (s *Service) Inbox(ctx context.Context, session Session) (Inbox, error) {
	if session.Guest || session.key == "" {
		return Inbox{}, ErrSession
	}
	box := Inbox{Entries: []InboxEntry{}}
	_, err := s.db.Get(ctx, inboxKey(session.ID), &box)
	return box, err
}

type InboxStatus struct {
	Latest  int64 `json:"latest"`
	Unread  int   `json:"unread"`
	Pending bool  `json:"pending"`
}

// Publish only counts and the latest ID. Message bodies and delivery tokens
// require a separate authenticated request. Reconnects receive a full status.
func (s *Service) WatchInbox(ctx context.Context, session Session, emit func(InboxStatus) error) error {
	if session.Guest || session.key == "" {
		return ErrSession
	}
	var last *InboxStatus
	return s.db.Watch(ctx, inboxKey(session.ID), func(raw []byte) error {
		var b mailbox
		if raw != nil {
			if err := json.Unmarshal(raw, &b); err != nil {
				return err
			}
		}
		status := InboxStatus{
			Latest: b.latest(), Pending: b.latest() > b.ShownThrough,
			Unread: min(len(b.Entries), int(b.latest()-b.ReadThrough)),
		}
		if last != nil && *last == status {
			return nil
		}
		last = &status
		return emit(status)
	})
}

func (s *Service) updateInbox(ctx context.Context, session Session, change func(*mailbox) (bool, error)) error {
	if session.Guest {
		return ErrSession
	}
	return s.db.Run(ctx, func(tx storage.Tx) error {
		if err := session.Check(tx); err != nil {
			return err
		}
		key := inboxKey(session.ID)
		var b mailbox
		if _, err := tx.Get(key, &b); err != nil {
			return err
		}
		if write, err := change(&b); err != nil || !write {
			return err
		}
		return tx.Put(key, b, time.Time{})
	})
}

func (s *Service) ReadInbox(ctx context.Context, session Session, id int64) error {
	return s.updateInbox(ctx, session, func(b *mailbox) (bool, error) {
		if id <= 0 || id > b.latest() {
			return false, ErrNotice
		}
		if id <= b.ReadThrough {
			return false, nil
		}
		b.ReadThrough = id
		return true, nil
	})
}

type Notice struct {
	Entry   *InboxEntry `json:"entry"`
	Token   string      `json:"token"`
	RetryMS int64       `json:"retryMs"`
}

// If the tab disappears before rendering, another tab or login can recover
// the same entry after the lease. Firestore may retry this callback.
func (s *Service) ClaimNotice(ctx context.Context, session Session) (Notice, error) {
	var result Notice
	err := s.updateInbox(ctx, session, func(b *mailbox) (bool, error) {
		result = Notice{}
		if b.latest() <= b.ShownThrough {
			return false, nil
		}
		now := time.Now().UnixMilli()
		if b.ClaimUntil > now {
			result.RetryMS = b.ClaimUntil - now
			return false, nil
		}
		b.Claim, b.ClaimUntil = randomID(), now+noticeLease.Milliseconds()
		result.Token = b.Claim
		result.Entry = &b.Entries[b.latest()-b.ShownThrough-1]
		return true, nil
	})
	return result, err
}

func (s *Service) AcknowledgeNotice(ctx context.Context, session Session, id int64, token string) error {
	return s.updateInbox(ctx, session, func(b *mailbox) (bool, error) {
		if id > 0 && id <= b.ShownThrough {
			return false, nil // Safe to retry after a lost response.
		}
		if token == "" || token != b.Claim || id != b.ShownThrough+1 {
			return false, ErrNotice
		}
		b.ShownThrough, b.Claim, b.ClaimUntil = id, "", 0
		return true, nil
	})
}
