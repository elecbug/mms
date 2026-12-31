package account

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/elecbug/mms/internal/storage"
)

var (
	ErrMessage              = errors.New("메시지 내용을 1~500자로 입력해 주세요.")
	ErrInboxFull            = errors.New("받는 사람에게 아직 표시하지 못한 알림이 100개 있어요. 나중에 다시 보내 주세요.")
	ErrNotice               = errors.New("알림 상태가 바뀌었어요. 다시 확인해 주세요.")
	ErrAnnouncementDeadline = errors.New("공지 마감 시각을 현재보다 늦게 설정해 주세요.")
	ErrAnnouncementMissing  = errors.New("이미 삭제됐거나 찾을 수 없는 공지예요.")
)

const (
	inboxLimit  = 100
	noticeLease = 30 * time.Second
)

func inboxKey(id string) string { return "mms_inbox/" + id }

func (s *Service) SendMessage(ctx context.Context, token, name, text string) error {
	return s.deliver(ctx, token, name, InboxEntry{Text: text})
}

func (s *Service) SendAnnouncement(ctx context.Context, token, text string, includeGuests bool) error {
	return s.deliver(ctx, token, "", InboxEntry{Text: text, Announcement: true, IncludeGuests: includeGuests})
}

func (s *Service) SendLiveAnnouncement(ctx context.Context, token, text string, includeGuests bool) error {
	return s.SendLiveAnnouncementUntil(ctx, token, text, includeGuests, 0)
}

// A zero deadline restricts delivery to visits active at publication.
func (s *Service) SendLiveAnnouncementUntil(ctx context.Context, token, text string, includeGuests bool, deliveryUntil int64) error {
	return s.deliver(ctx, token, "", InboxEntry{
		Text: text, Announcement: true, Live: true, IncludeGuests: includeGuests, DeliveryUntil: deliveryUntil,
	})
}

func cleanMessage(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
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
	ID              int64  `json:"id"`
	CreatedAt       int64  `json:"createdAt"`
	Item            string `json:"item,omitempty"`
	Coins           int    `json:"coins,omitempty"`
	Text            string `json:"text,omitempty"`
	Announcement    bool   `json:"announcement,omitempty"`
	AnnouncementKey string `json:"announcementKey,omitempty"`
	Removed         string `json:"removed,omitempty"` // Feed events only, never delivered as mail.
	Live            bool   `json:"live,omitempty"`
	DeliveryUntil   int64  `json:"deliveryUntil,omitempty"`
	IncludeGuests   bool   `json:"includeGuests,omitempty"`
}

// Entries are newest first. Only this projection is returned to the reader.
type Inbox struct {
	Entries     []InboxEntry `json:"entries"`
	ReadThrough int64        `json:"readThrough"`
	LobbyPostID int64        `json:"-"` // Response header only, never persisted.
}

// Viewing the inbox and acknowledging a popup are independent. At most one
// visible client can hold the oldest unacknowledged entry at a time.
type mailbox struct {
	Inbox
	Revision         int64 `json:",omitempty"`
	LastID           int64 `json:",omitempty"`
	ShownThrough     int64
	LastAnnouncement int64            `json:",omitempty"`
	LastLive         int64            `json:",omitempty"`
	LobbyPost        *InboxEntry      `json:",omitempty"`
	LobbyPublication int64            `json:",omitempty"`
	TimedLobby       []timedLobbyPost `json:",omitempty"`
	LastGift         int64            `json:",omitempty"`
	Claim            string           `json:",omitempty"`
	ClaimUntil       int64            `json:",omitempty"`
}

func (b *mailbox) latest() int64 {
	if len(b.Entries) == 0 {
		return b.LastID
	}
	return max(b.LastID, b.Entries[0].ID)
}

// Removing announcements leaves gaps. Local IDs are never reused, including
// after deleting the last entry while a browser still holds its popup lease.
func (b *mailbox) countAfter(id int64) int {
	for i, entry := range b.Entries {
		if entry.ID <= id {
			return i
		}
	}
	return len(b.Entries)
}

func (b *mailbox) nextNotice() *InboxEntry {
	if n := b.countAfter(b.ShownThrough); n > 0 {
		return &b.Entries[n-1]
	}
	return nil
}

// Never evict an undelivered notification, including an active claim.
func (b *mailbox) full() bool {
	return len(b.Entries) >= inboxLimit && b.Entries[inboxLimit-1].ID > b.ShownThrough
}

func (b *mailbox) add(entry InboxEntry, now int64) error {
	if b.full() {
		return ErrInboxFull
	}
	if len(b.Entries) == inboxLimit {
		b.Entries = b.Entries[:inboxLimit-1]
	}
	entry.ID, entry.CreatedAt = b.latest()+1, now
	if entry.Coins > 0 || entry.Item != "" {
		b.LastGift = entry.ID
	}
	b.Entries = append([]InboxEntry{entry}, b.Entries...)
	return nil
}

func (s *Service) Inbox(ctx context.Context, session Session) (Inbox, error) {
	var box Inbox
	err := s.updateInbox(ctx, session, func(b *inboxUpdate) (bool, error) {
		box = b.Inbox
		if box.Entries == nil {
			box.Entries = []InboxEntry{}
		}
		// A client refreshing both views can use this exact snapshot.
		// The post may still be visible after leaving the inbox window.
		post := b.latestPost(time.Now().UnixMilli())
		if post != nil {
			box.LobbyPostID = post.ID
		}
		return b.retainLobbyPost(post), nil
	})
	return box, err
}

type InboxStatus struct {
	AccessChanged bool  `json:"accessChanged,omitempty"`
	Revision      int64 `json:"revision,omitempty"`
	Latest        int64 `json:"latest"`
	LastGift      int64 `json:"lastGift,omitempty"`
	Unread        int   `json:"unread"`
	Pending       bool  `json:"pending"`
}

func (b *mailbox) status() *InboxStatus {
	return &InboxStatus{
		LastGift: b.LastGift, Revision: b.Revision,
		Latest: b.latest(), Pending: b.countAfter(b.ShownThrough) > 0,
		Unread: b.countAfter(b.ReadThrough),
	}
}

// Each transaction attempt has its own mailbox and withdrawal window.
// Only the mailbox is written back to storage.
type inboxUpdate struct {
	mailbox
	tx     storage.Tx
	window removalWindow
}

func (s *Service) updateInbox(ctx context.Context, session Session, change func(*inboxUpdate) (bool, error)) error {
	if session.Guest || session.key == "" {
		return ErrSession
	}
	// Even a GET can import or withdraw an announcement. A lobby refresh
	// and an open inbox should not race to apply the same change.
	release, err := storage.LockWriter(ctx, &s.inboxWriters, session.ID)
	if err != nil {
		return err
	}
	defer release()
	return s.db.Run(ctx, func(tx storage.Tx) error {
		key := inboxKey(session.ID)
		b := inboxUpdate{tx: tx}
		var current Session
		if err := tx.GetAll(map[string]any{session.key: &current, key: &b.mailbox, announcementRemovals: &b.window}); err != nil {
			return err
		}
		if !session.matches(current) {
			return ErrSession
		}
		for i := range b.Entries {
			b.Entries[i].Item = canonicalGift(b.Entries[i].Item)
		}
		cursor, revision := b.LastAnnouncement, b.Revision
		if err := b.collectAnnouncements(tx, b.window); err != nil {
			return err
		}
		if write, err := change(&b); err != nil || (!write && cursor == b.LastAnnouncement && revision == b.Revision) {
			return err
		}
		return tx.Put(key, b.mailbox, time.Time{})
	})
}

func (s *Service) ReadInbox(ctx context.Context, session Session, id int64) error {
	return s.updateInbox(ctx, session, func(b *inboxUpdate) (bool, error) {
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
	err := s.updateInbox(ctx, session, func(b *inboxUpdate) (bool, error) {
		result = Notice{}
		// A member may have disconnected after delivery, before a tab
		// showed the alert. Keep the mail, but skip outdated popups.
		now := time.Now().UnixMilli()
		before := b.ShownThrough
		next := b.nextNotice()
		for next != nil && next.expired(now) {
			b.ShownThrough = next.ID
			b.Claim, b.ClaimUntil = "", 0
			next = b.nextNotice()
		}
		if next == nil {
			return before != b.ShownThrough, nil
		}
		if b.ClaimUntil > now {
			result.RetryMS = b.ClaimUntil - now
			return false, nil
		}
		b.Claim, b.ClaimUntil = randomID(), now+noticeLease.Milliseconds()
		result.Token = b.Claim
		result.Entry = next
		return true, nil
	})
	return result, err
}

func (s *Service) AcknowledgeNotice(ctx context.Context, session Session, id int64, token string) error {
	return s.updateInbox(ctx, session, func(b *inboxUpdate) (bool, error) {
		if id > 0 && id <= b.ShownThrough {
			return false, nil // Safe to retry after a lost response.
		}
		if next := b.nextNotice(); token == "" || token != b.Claim || next == nil || id != next.ID {
			return false, ErrNotice
		}
		b.ShownThrough, b.Claim, b.ClaimUntil = id, "", 0
		return true, nil
	})
}
