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
	ErrReportInvalid   = errors.New("신고 내용이나 조치 기간을 확인해 주세요.")
	ErrReportDuplicate = errors.New("이미 신고한 채팅이에요.")
	ErrReportMissing   = errors.New("신고 기록을 찾을 수 없어요.")
	ErrReportReviewed  = errors.New("이미 처리한 신고예요.")
	ErrReportFull      = errors.New("지금은 신고를 더 받을 수 없어요. 잠시 후 다시 시도해 주세요.")
	ErrReportTarget    = errors.New("이 사용자에게는 조치를 적용할 수 없어요. 조치 없이 종결할 수 있어요.")
	ErrChatMuted       = errors.New("채팅 금지 기간에는 메시지를 보낼 수 없어요.")
	ErrSuspended       = errors.New("계정이 일시 정지됐어요. 정지 기간이 끝나면 다시 로그인해 주세요.")
)

const (
	reportIndexKey = "mms_moderation/reports"
	reportTTL      = 30 * 24 * time.Hour
	reportLimit    = 100
	maxMinutes     = 365 * 24 * 60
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
	ID            string          `json:"id"`
	CreatedAt     int64           `json:"createdAt"`
	RoomID        string          `json:"roomId"`
	MessageID     uint64          `json:"messageId"`
	ReporterID    string          `json:"reporterId"`
	ReporterName  string          `json:"reporterName"`
	ReporterGuest bool            `json:"reporterGuest"`
	TargetID      string          `json:"targetId"`
	TargetName    string          `json:"targetName"`
	TargetGuest   bool            `json:"targetGuest"`
	Reason        string          `json:"reason"`
	Messages      []ReportMessage `json:"messages"`
	ReviewedAt    int64           `json:"reviewedAt,omitempty"`
	restrictions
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

// FileReport runs in the same transaction that checked the reporter's seat,
// message visibility and target. Only the reason is free-form user input.
func FileReport(tx storage.Tx, report ChatReport) error {
	report.Reason = strings.TrimSpace(report.Reason)
	if report.TargetID == "" || report.ReporterID == "" || report.TargetID == report.ReporterID ||
		report.RoomID == "" || report.MessageID == 0 || len(report.Messages) > 9 ||
		!validMessage(report.Reason) || strings.Contains(report.Reason, "\n") || utf8.RuneCountInString(report.Reason) > 200 {
		return ErrReportInvalid
	}
	i := slices.IndexFunc(report.Messages, func(m ReportMessage) bool { return m.ID == report.MessageID })
	if i < 0 || report.Messages[i].Name != report.TargetName {
		return ErrReportInvalid
	}
	// The sent time distinguishes a newly allocated room with a reused code.
	report.ID = digest(fmt.Sprintf("%s/%s/%s/%d/%d", report.ReporterID, report.TargetID, report.RoomID, report.MessageID, report.Messages[i].SentAt))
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
	report.CreatedAt, report.ReviewedAt, report.restrictions = now.UnixMilli(), 0, restrictions{}
	until := now.Add(reportTTL)
	index = append(index, reportRef{ID: report.ID, ExpiresAt: until.UnixMilli()})
	if err := tx.Put(reportIndexKey, index, until); err != nil {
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
		for _, data := range records {
			var report ChatReport
			if err := json.Unmarshal(data, &report); err != nil {
				return err
			}
			reports = append(reports, report)
		}
		slices.SortFunc(reports, func(a, b ChatReport) int {
			return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(a.ID, b.ID))
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reports, nil
}

// ReviewReport commits the decision, account restrictions and session
// revocations together. Passing zero for both actions closes without action.
func (s *Service) ReviewReport(ctx context.Context, token, id string, muteMinutes, suspendMinutes int) (ChatReport, error) {
	var report ChatReport
	err := s.withAdmin(ctx, token, func(tx storage.Tx, admin string) error {
		if muteMinutes < 0 || muteMinutes > maxMinutes || suspendMinutes < 0 || suspendMinutes > maxMinutes {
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
		key := "mms_reports/" + index[i].ID
		report = ChatReport{}
		if found, err := tx.Get(key, &report); err != nil {
			return err
		} else if !found {
			return ErrReportMissing
		}
		now := time.Now()
		report.ReviewedAt = now.UnixMilli()
		if muteMinutes > 0 || suspendMinutes > 0 {
			if report.TargetID == admin {
				return ErrReportTarget
			}
			if muteMinutes > 0 {
				report.MuteUntil = now.Add(time.Duration(muteMinutes) * time.Minute).UnixMilli()
			}
			if suspendMinutes > 0 {
				report.SuspendUntil = now.Add(time.Duration(suspendMinutes) * time.Minute).UnixMilli()
			}
			if err := report.enforce(tx); err != nil {
				return err
			}
		}
		index[i].Reviewed = true
		if err := tx.Put(reportIndexKey, index, time.UnixMilli(index[len(index)-1].ExpiresAt)); err != nil {
			return err
		}
		return tx.Put(key, report, time.UnixMilli(index[i].ExpiresAt))
	})
	if err != nil {
		return ChatReport{}, err
	}
	return report, nil
}

func guestIndexKey(id string) string  { return "mms_moderation/guest-" + id }
func memberIndexKey(id string) string { return "mms_moderation/member-" + id }

func (r *ChatReport) extend(current *restrictions) {
	if r.MuteUntil > 0 {
		r.MuteUntil = max(current.MuteUntil, r.MuteUntil)
		current.MuteUntil = r.MuteUntil
	}
	if r.SuspendUntil > 0 {
		r.SuspendUntil = max(current.SuspendUntil, r.SuspendUntil)
		current.SuspendUntil = r.SuspendUntil
	}
}

func (r *ChatReport) enforce(tx storage.Tx) error {
	if r.TargetGuest {
		var key string
		if found, err := tx.Get(guestIndexKey(r.TargetID), &key); err != nil {
			return err
		} else if !found {
			return ErrReportTarget
		}
		var guest Session
		if found, err := tx.Get(key, &guest); err != nil {
			return err
		} else if !found || !guest.Guest || guest.ID != r.TargetID {
			return ErrReportTarget
		}
		r.extend(&guest.restrictions)
		return tx.Put(key, guest, guest.ExpiresAt)
	}
	key := nameKey(r.TargetName)
	var c credential
	if found, err := tx.Get(key, &c); err != nil {
		return err
	} else if !found || c.Guest || c.ID != r.TargetID {
		// Reports preserve the name shown in chat. If the player has since
		// chosen a login ID, follow their account ID, never a new namesake.
		if found, err := tx.Get(memberIndexKey(r.TargetID), &key); err != nil {
			return err
		} else if !found {
			return ErrReportTarget
		}
		c = credential{}
		if found, err := tx.Get(key, &c); err != nil {
			return err
		} else if !found || c.Guest || c.ID != r.TargetID {
			return ErrReportTarget
		}
	}
	r.extend(&c.restrictions)
	if r.SuspendUntil > 0 {
		if err := c.revoke(tx, ""); err != nil {
			return err
		}
	}
	return tx.Put(key, c, time.Time{})
}

// CheckChat validates the session and reads current restrictions in the
// same transaction as the send, including for already-open sockets.
func CheckChat(tx storage.Tx, session Session) error {
	var limits restrictions
	if session.Guest {
		current, err := session.current(tx)
		if err != nil {
			return err
		}
		limits = current.restrictions
	} else {
		member, err := session.account(tx)
		if err != nil {
			return err
		}
		limits = member.restrictions
	}
	if limits.suspended() {
		return ErrSession
	}
	if time.Now().UnixMilli() < limits.MuteUntil {
		return ErrChatMuted
	}
	return nil
}
