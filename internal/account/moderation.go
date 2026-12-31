package account

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/elecbug/mms/internal/storage"
)

var (
	ErrRestrictionChanged = errors.New("제재 상태가 변경됐어요. 목록을 새로고침하고 다시 확인해 주세요.")
	ErrReportInvalid      = errors.New("신고 내용이나 조치 기간을 확인해 주세요.")
	ErrReportDuplicate    = errors.New("이미 신고한 채팅이에요.")
	ErrReportMissing      = errors.New("신고 기록을 찾을 수 없어요.")
	ErrReportReviewed     = errors.New("이미 처리한 신고예요.")
	ErrReportFull         = errors.New("지금은 신고를 더 받을 수 없어요. 잠시 후 다시 시도해 주세요.")
	ErrReportTarget       = errors.New("이 사용자에게는 조치를 적용할 수 없어요. 조치 없이 종결할 수 있어요.")
	ErrChatMuted          = errors.New("채팅 금지 기간에는 메시지를 보낼 수 없어요.")
	ErrSuspended          = errors.New("이용 정지 중에는 이 작업을 할 수 없어요.")
)

const (
	reportIndexKey              = "mms_moderation/reports"
	reportTTL                   = 30 * 24 * time.Hour
	reportLimit                 = 100
	MaxRestrictionMinutes       = 365 * 24 * 60
	PermanentSuspension   int64 = 253402300799999 // 9999-12-31T23:59:59.999Z
)

type ReportMessage struct {
	ID       uint64 `json:"id"`
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	Text     string `json:"text"`
	SentAt   int64  `json:"sentAt"`
}

// The room supplies the evidence and identities. Only the administrator
// receives this record, even if the reporting player is also signed in.
type ChatReport struct {
	ID              string          `json:"id"`
	CreatedAt       int64           `json:"createdAt"`
	ExpiresAt       int64           `json:"expiresAt"`
	RoomID          string          `json:"roomId"`
	MessageID       uint64          `json:"messageId"`
	ReporterID      string          `json:"reporterId"`
	ReporterName    string          `json:"reporterName"`
	ReporterGuest   bool            `json:"reporterGuest"`
	TargetID        string          `json:"targetId"`
	TargetName      string          `json:"targetName"`
	TargetGuest     bool            `json:"targetGuest"`
	Reason          string          `json:"reason"`
	Messages        []ReportMessage `json:"messages"`
	ReviewedAt      int64           `json:"reviewedAt,omitempty"`
	ActionReason    string          `json:"actionReason,omitempty"`
	MuteLiftedAt    int64           `json:"muteLiftedAt,omitempty"`
	SuspendLiftedAt int64           `json:"suspendLiftedAt,omitempty"`
	restrictions
}

// The restricted player sees only their own message and the moderator's
// explanation. Neither report identities nor the reporter's reason belong here.
type RestrictionNotice struct {
	ReviewedAt   int64  `json:"reviewedAt"`
	MuteUntil    int64  `json:"muteUntil,omitempty"`
	SuspendUntil int64  `json:"suspendUntil,omitempty"`
	Reason       string `json:"reason"`
	Message      string `json:"message"`
	SentAt       int64  `json:"sentAt"`
}

type storedNotice struct {
	RestrictionNotice
	ReportID string
	// Only the server needs the name to find the account after report expiry.
	TargetName  string
	TargetGuest bool
}

// RestrictionNotices exposes only active decisions for the signed-in player.
func (s *Service) RestrictionNotices(ctx context.Context, session Session) ([]RestrictionNotice, error) {
	var notices []RestrictionNotice
	var origin string
	now := time.Now().UnixMilli()
	for _, item := range []struct {
		kind  string
		until int64
	}{{"mute", session.MuteUntil}, {"suspend", session.SuspendUntil}} {
		if item.until <= now {
			continue
		}
		var saved storedNotice
		found, err := s.db.Get(ctx, "mms_moderation/"+item.kind+"-"+session.ID, &saved)
		if err != nil {
			return nil, err
		}
		if !found || saved.ReportID == "" || max(saved.MuteUntil, saved.SuspendUntil) != item.until {
			continue
		}
		if len(notices) > 0 && saved.ReportID == origin && notices[0].ReviewedAt == saved.ReviewedAt && notices[0].Reason == saved.Reason {
			notices[0].SuspendUntil = saved.SuspendUntil
		} else {
			origin = saved.ReportID
			notices = append(notices, saved.RestrictionNotice)
		}
	}
	return notices, nil
}

// Older reports contain other players' replies. Match the reported seat
// and its display name, since different guests can share a name.
func (r *ChatReport) filterEvidence() (ReportMessage, bool) {
	i := slices.IndexFunc(r.Messages, func(m ReportMessage) bool { return m.ID == r.MessageID })
	if i < 0 || r.Messages[i].PlayerID == "" || r.Messages[i].Name != r.TargetName {
		r.Messages = []ReportMessage{}
		return ReportMessage{}, false
	}
	target := r.Messages[i]
	messages := make([]ReportMessage, 0, len(r.Messages))
	var at int
	for j, m := range r.Messages {
		if j == i {
			at = len(messages)
		}
		if m.PlayerID == target.PlayerID && m.Name == target.Name {
			messages = append(messages, m)
		}
	}
	r.Messages = messages[max(0, at-4):min(len(messages), at+5)]
	return target, true
}

// All deadlines are absolute Unix milliseconds. A mute can outlast a
// suspension. Neither action can shorten a previously imposed restriction.
type restrictions struct {
	MuteUntil    int64 `json:"muteUntil,omitempty"`
	SuspendUntil int64 `json:"suspendUntil,omitempty"`
}

func (r restrictions) suspended() bool { return time.Now().UnixMilli() < r.SuspendUntil }

// Store only short references in the shared queue. Filing a report never
// scans earlier transcripts and never evicts a pending report.
type reportRef struct {
	ID        string
	ExpiresAt int64
	Reviewed  bool
}

func reportIndex(tx storage.Tx) ([]reportRef, error) {
	var index []reportRef
	if _, err := tx.Get(reportIndexKey, &index); err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	return slices.DeleteFunc(index, func(r reportRef) bool { return r.ExpiresAt <= now }), nil
}

// Reviewed records can expire before or after newer pending reports.
func saveReportIndex(tx storage.Tx, index []reportRef) error {
	if len(index) == 0 {
		return tx.Delete(reportIndexKey)
	}
	var latest int64
	for _, ref := range index {
		latest = max(latest, ref.ExpiresAt)
	}
	return tx.Put(reportIndexKey, index, time.UnixMilli(latest))
}

func validReason(text string) bool {
	return validMessage(text) && !strings.ContainsAny(text, "\n\r\u2028\u2029") && utf8.RuneCountInString(text) <= 200
}

// FileReport runs in the same transaction that checked the reporter's seat,
// message visibility and target. Only the reason is free-form user input.
func FileReport(tx storage.Tx, report ChatReport) error {
	report.Reason = strings.TrimSpace(report.Reason)
	if report.TargetID == "" || report.ReporterID == "" || report.TargetID == report.ReporterID ||
		report.RoomID == "" || report.MessageID == 0 || len(report.Messages) > 9 ||
		!validReason(report.Reason) {
		return ErrReportInvalid
	}
	target, ok := report.filterEvidence()
	if !ok {
		return ErrReportInvalid
	}
	// The sent time distinguishes a newly allocated room with a reused code.
	report.ID = digest(fmt.Sprintf("%s/%s/%s/%d/%d", report.ReporterID, report.TargetID, report.RoomID, report.MessageID, target.SentAt))
	index, err := reportIndex(tx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(index, func(r reportRef) bool { return r.ID == report.ID }) {
		return ErrReportDuplicate
	}
	if len(index) >= reportLimit {
		i := slices.IndexFunc(index, func(r reportRef) bool { return r.Reviewed })
		if i < 0 {
			return ErrReportFull
		}
		if err := tx.Delete("mms_reports/" + index[i].ID); err != nil {
			return err
		}
		index = slices.Delete(index, i, i+1)
	}
	now := time.Now()
	report.ActionReason = ""
	report.CreatedAt, report.ReviewedAt, report.restrictions = now.UnixMilli(), 0, restrictions{}
	until := now.Add(reportTTL)
	report.ExpiresAt = until.UnixMilli()
	index = append(index, reportRef{ID: report.ID, ExpiresAt: report.ExpiresAt})
	if err := saveReportIndex(tx, index); err != nil {
		return err
	}
	return tx.Put("mms_reports/"+report.ID, report, until)
}

func (s *Service) Reports(ctx context.Context, token string) ([]ChatReport, error) {
	var reports []ChatReport
	err := s.withAdmin(ctx, token, func(tx storage.Tx, _ string) error {
		records, err := tx.List("mms_reports")
		if err != nil {
			return err
		}
		reports = make([]ChatReport, 0, len(records))
		now := time.Now().UnixMilli()
		var index []reportRef
		migrating := false
		for key, data := range records {
			var report ChatReport
			if err := json.Unmarshal(data, &report); err != nil {
				return err
			}
			legacy := report.ExpiresAt == 0
			if legacy {
				report.ExpiresAt = time.UnixMilli(report.CreatedAt).Add(reportTTL).UnixMilli()
			}
			if report.ReviewedAt == 0 {
				report.filterEvidence()
			} else if legacy || report.Reason != "" || len(report.Messages) > 1 {
				// Older deployments archived a full transcript after review.
				// Purge it on the first read without renewing its original TTL.
				if !migrating {
					index, err = reportIndex(tx)
					if err != nil {
						return err
					}
					migrating = true
				}
				report.Reason = ""
				target, ok := report.filterEvidence()
				if end := max(report.MuteUntil, report.SuspendUntil); ok && end > now {
					report.Messages = []ReportMessage{target}
					report.ExpiresAt = min(report.ExpiresAt, end)
				} else {
					report.Messages, report.ActionReason = []ReportMessage{}, ""
				}
				if i := slices.IndexFunc(index, func(ref reportRef) bool { return ref.ID == report.ID }); i >= 0 {
					report.ExpiresAt = min(report.ExpiresAt, index[i].ExpiresAt)
					index[i].ExpiresAt = report.ExpiresAt
				}
				if err := tx.Put(key, report, time.UnixMilli(report.ExpiresAt)); err != nil {
					return err
				}
			}
			reports = append(reports, report)
		}
		slices.SortFunc(reports, func(a, b ChatReport) int {
			return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(a.ID, b.ID))
		})
		if migrating {
			return saveReportIndex(tx, index)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reports, nil
}

// Read the room before enforcement starts writing. When the room still
// contains this message, remove it in the same transaction as the decision.
func (s *Service) loadReport(tx storage.Tx, id string) (ChatReport, func() error, error) {
	var report ChatReport
	found, err := tx.Get("mms_reports/"+id, &report)
	if err != nil {
		return ChatReport{}, nil, err
	}
	if !found {
		return ChatReport{}, nil, ErrReportMissing
	}
	var remove func() error
	if prepare := s.options.PrepareChatRemoval; prepare != nil {
		remove, err = prepare(tx, report)
	}
	return report, remove, err
}

// Deleting the admin record never changes restrictions or player notices.
func (s *Service) DeleteReport(ctx context.Context, token, id string) error {
	return s.withAdmin(ctx, token, func(tx storage.Tx, _ string) error {
		index, err := reportIndex(tx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(index, func(r reportRef) bool { return r.ID == id })
		if i < 0 {
			return ErrReportMissing
		}
		_, remove, err := s.loadReport(tx, id)
		if err != nil {
			return err
		}
		if remove != nil {
			if err := remove(); err != nil {
				return err
			}
		}
		if err := tx.Delete("mms_reports/" + id); err != nil {
			return err
		}
		return saveReportIndex(tx, slices.Delete(index, i, i+1))
	})
}

type ReportAction struct {
	MuteMinutes    int
	SuspendMinutes int
	Permanent      bool
	Reason         string
}

// ReviewReport commits the decision, restrictions and player notices together.
// An empty action closes the report without retaining any evidence.
func (s *Service) ReviewReport(ctx context.Context, token, id string, action ReportAction) (ChatReport, error) {
	var report ChatReport
	err := s.withAdmin(ctx, token, func(tx storage.Tx, admin string) error {
		muteMinutes, suspendMinutes := action.MuteMinutes, action.SuspendMinutes
		reason := strings.TrimSpace(action.Reason)
		if muteMinutes < 0 || muteMinutes > MaxRestrictionMinutes || suspendMinutes < 0 ||
			suspendMinutes > MaxRestrictionMinutes || (action.Permanent && suspendMinutes != 0) ||
			(reason != "" && !validReason(reason)) {
			return ErrReportInvalid
		}
		index, err := reportIndex(tx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(index, func(r reportRef) bool { return r.ID == id })
		if i < 0 {
			return ErrReportMissing
		}
		if index[i].Reviewed {
			return ErrReportReviewed
		}
		var remove func() error
		report, remove, err = s.loadReport(tx, id)
		if err != nil {
			return err
		}
		now := time.Now()
		report.ReviewedAt = now.UnixMilli()
		report.Reason, report.ActionReason = "", ""
		if muteMinutes > 0 || suspendMinutes > 0 || action.Permanent {
			if report.TargetID == admin {
				return ErrReportTarget
			}
			target, ok := report.filterEvidence()
			if !ok || (action.Permanent && report.TargetGuest) {
				return ErrReportInvalid
			}
			report.Messages, report.ActionReason = []ReportMessage{target}, reason
			if muteMinutes > 0 {
				report.MuteUntil = now.Add(time.Duration(muteMinutes) * time.Minute).UnixMilli()
			}
			if action.Permanent {
				report.SuspendUntil = PermanentSuspension
			} else if suspendMinutes > 0 {
				report.SuspendUntil = now.Add(time.Duration(suspendMinutes) * time.Minute).UnixMilli()
			}
			// An older, longer restriction must not extend this evidence.
			until := max(report.MuteUntil, report.SuspendUntil)
			if err := report.enforce(tx); err != nil {
				return err
			}
			index[i].ExpiresAt = min(index[i].ExpiresAt, until, max(report.MuteUntil, report.SuspendUntil))
		} else {
			report.Messages = []ReportMessage{}
		}
		if remove != nil {
			if err := remove(); err != nil {
				return err
			}
		}
		index[i].Reviewed = true
		report.ExpiresAt = index[i].ExpiresAt
		if err := saveReportIndex(tx, index); err != nil {
			return err
		}
		return tx.Put("mms_reports/"+id, report, time.UnixMilli(report.ExpiresAt))
	})
	if err != nil {
		return ChatReport{}, err
	}
	return report, nil
}

func guestIndexKey(id string) string  { return "mms_moderation/guest-" + id }
func memberIndexKey(id string) string { return "mms_moderation/member-" + id }

func (r *ChatReport) extend(tx storage.Tx, current *restrictions) error {
	previous := *current
	if r.MuteUntil > 0 {
		r.MuteUntil = max(current.MuteUntil, r.MuteUntil)
		current.MuteUntil = r.MuteUntil
	}
	if r.SuspendUntil > 0 {
		r.SuspendUntil = max(current.SuspendUntil, r.SuspendUntil)
		current.SuspendUntil = r.SuspendUntil
	}
	if len(r.Messages) == 0 {
		return nil
	}
	// A shorter overlapping decision must not replace the explanation for the
	// longer action. Each restriction owns just one independently expiring copy.
	notice := storedNotice{ReportID: r.ID, TargetName: r.TargetName, TargetGuest: r.TargetGuest, RestrictionNotice: RestrictionNotice{
		ReviewedAt: r.ReviewedAt, Reason: r.ActionReason, Message: r.Messages[0].Text, SentAt: r.Messages[0].SentAt,
	}}
	if r.MuteUntil > previous.MuteUntil {
		notice.MuteUntil = r.MuteUntil
		if err := tx.Put("mms_moderation/mute-"+r.TargetID, notice, time.UnixMilli(r.MuteUntil)); err != nil {
			return err
		}
	}
	if r.SuspendUntil > previous.SuspendUntil {
		notice.MuteUntil, notice.SuspendUntil = 0, r.SuspendUntil
		var expires time.Time
		if r.SuspendUntil != PermanentSuspension {
			expires = time.UnixMilli(r.SuspendUntil)
		}
		return tx.Put("mms_moderation/suspend-"+r.TargetID, notice, expires)
	}
	return nil
}

// Resolve a report or notice by immutable ID. Names can change and may
// belong to another player by the time a moderator acts.
type moderationTarget struct {
	key    string
	member credential
	guest  Session
}

func (r *ChatReport) resolve(tx storage.Tx) (moderationTarget, error) {
	if r.TargetGuest {
		var key string
		if found, err := tx.Get(guestIndexKey(r.TargetID), &key); err != nil {
			return moderationTarget{}, err
		} else if !found {
			return moderationTarget{}, ErrReportTarget
		}
		var guest Session
		if found, err := tx.Get(key, &guest); err != nil {
			return moderationTarget{}, err
		} else if !found || !guest.Guest || guest.ID != r.TargetID {
			return moderationTarget{}, ErrReportTarget
		}
		return moderationTarget{guest: guest, key: key}, nil
	}
	key := nameKey(r.TargetName)
	var c credential
	if found, err := tx.Get(key, &c); err != nil {
		return moderationTarget{}, err
	} else if !found || c.Guest || c.ID != r.TargetID {
		// Reports preserve the name shown in chat. If the player has since
		// chosen a login ID, follow their account ID, never a new namesake.
		if found, err := tx.Get(memberIndexKey(r.TargetID), &key); err != nil {
			return moderationTarget{}, err
		} else if !found {
			return moderationTarget{}, ErrReportTarget
		}
		c = credential{}
		if found, err := tx.Get(key, &c); err != nil {
			return moderationTarget{}, err
		} else if !found || c.Guest || c.ID != r.TargetID {
			return moderationTarget{}, ErrReportTarget
		}
	}
	return moderationTarget{member: c, key: key}, nil
}

func (target *moderationTarget) update(tx storage.Tx, change func(*restrictions) error) error {
	if target.guest.Guest {
		if err := change(&target.guest.restrictions); err != nil {
			return err
		}
		return tx.Put(target.key, target.guest, target.guest.ExpiresAt)
	}
	c := &target.member
	// Firestore requires all reads before any writes. Old keys may belong
	// to signed-out or expired devices and must never resurrect a session.
	var devices []Session
	for _, sessionKey := range c.SessionKeys {
		var device Session
		found, err := tx.Get(sessionKey, &device)
		if err != nil {
			return err
		}
		if found && !device.Guest && device.ID == c.ID && time.Now().Before(device.ExpiresAt) {
			device.key = sessionKey
			devices = append(devices, device)
		}
	}
	if err := change(&c.restrictions); err != nil {
		return err
	}
	for _, device := range devices {
		device.restrictions = c.restrictions
		if err := device.save(tx); err != nil {
			return err
		}
	}
	return tx.Put(target.key, c, time.Time{})
}

func (r *ChatReport) enforce(tx storage.Tx) error {
	target, err := r.resolve(tx)
	if err != nil {
		return err
	}
	if r.TargetGuest {
		until := target.guest.ExpiresAt.UnixMilli()
		r.MuteUntil, r.SuspendUntil = min(r.MuteUntil, until), min(r.SuspendUntil, until)
		target.guest.MuteUntil, target.guest.SuspendUntil = min(target.guest.MuteUntil, until), min(target.guest.SuspendUntil, until)
	}
	return target.update(tx, func(current *restrictions) error { return r.extend(tx, current) })
}

// CheckChat validates the session and reads current restrictions in the
// same transaction as the send, including for already-open sockets.
func CheckChat(tx storage.Tx, session Session) error {
	return session.ReadForPlay(tx, "", nil, true)
}

// ReadForPlay checks this device in the same batch as a room or queue. A member
// chat also needs the owner's current mute and suspension. Use a fresh
// destination and discard it on any error, including revoked access.
func (s Session) ReadForPlay(tx storage.Tx, playKey string, dst any, chat bool) error {
	if s.key == "" {
		return ErrSession
	}
	var current Session
	var member credential
	read := map[string]any{s.key: &current}
	if playKey != "" {
		read[playKey] = dst
	}
	if chat && !s.Guest {
		read[nameKey(s.Name)] = &member
	}
	if err := tx.GetAll(read); err != nil {
		return err
	}
	if !s.matches(current) || current.suspended() {
		return ErrSession
	}
	limits := current.restrictions
	if chat && !s.Guest {
		if !s.belongsTo(&member) || member.suspended() {
			return ErrSession
		}
		limits = member.restrictions
	}
	if chat && time.Now().UnixMilli() < limits.MuteUntil {
		return ErrChatMuted
	}
	return nil
}
