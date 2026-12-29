package account

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/elecbug/mms/internal/storage"
)

// ActiveRestriction deliberately contains no reporter, message or reason.
// The version binds a confirmation to the decisions the admin actually saw.
type ActiveRestriction struct {
	TargetID    string `json:"targetId"`
	TargetName  string `json:"targetName"`
	TargetGuest bool   `json:"targetGuest"`
	Version     string `json:"version"`
	restrictions
}

type LiftRequest struct {
	TargetID string `json:"targetId"`
	Version  string `json:"version"`
	Mute     bool   `json:"mute"`
	Suspend  bool   `json:"suspend"`
}

func (limits restrictions) active(now int64) restrictions {
	if limits.MuteUntil <= now {
		limits.MuteUntil = 0
	}
	if limits.SuspendUntil <= now {
		limits.SuspendUntil = 0
	}
	return limits
}

type restrictionSource struct {
	name          string
	guest         bool
	mute, suspend string
}

func (source *restrictionSource) include(kind string, notice storedNotice) {
	if notice.TargetName != "" {
		source.name, source.guest = notice.TargetName, notice.TargetGuest
	}
	decision := fmt.Sprintf("%s/%d", notice.ReportID, notice.ReviewedAt)
	if kind == "mute" {
		source.mute = decision
	} else {
		source.suspend = decision
	}
}

func (source restrictionSource) current(target moderationTarget, now int64) ActiveRestriction {
	person, limits := target.member.Identity, target.member.restrictions
	if target.guest.Guest {
		person, limits = target.guest.Identity, target.guest.restrictions
	}
	limits = limits.active(now)
	version := digest(fmt.Sprintf("%s/%d/%d/%s/%s", person.ID, limits.MuteUntil, limits.SuspendUntil, source.mute, source.suspend))
	return ActiveRestriction{TargetID: person.ID, TargetName: person.Name, TargetGuest: person.Guest, Version: version, restrictions: limits}
}

// Active notices outlive the bounded report queue. Include report identities
// as well, so restrictions issued before private notices can still be lifted.
func restrictionSources(tx storage.Tx, reports map[string]json.RawMessage, id string, now int64) (map[string]restrictionSource, error) {
	sources := make(map[string]restrictionSource)
	for _, raw := range reports {
		var r ChatReport
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		if (id == "" || r.TargetID == id) && r.ReviewedAt > 0 && r.restrictions.active(now) != (restrictions{}) {
			sources[r.TargetID] = restrictionSource{name: r.TargetName, guest: r.TargetGuest}
		}
	}
	for _, kind := range []string{"mute", "suspend"} {
		prefix := kind + "-"
		notices, err := tx.ListPrefix("mms_moderation", prefix+id)
		if err != nil {
			return nil, err
		}
		for key, raw := range notices {
			target := strings.TrimPrefix(key, "mms_moderation/"+prefix)
			if id != "" && id != target {
				continue
			}
			var n storedNotice
			if err := json.Unmarshal(raw, &n); err != nil {
				return nil, err
			}
			if max(n.MuteUntil, n.SuspendUntil) <= now {
				continue
			}
			source := sources[target]
			source.include(kind, n)
			sources[target] = source
		}
	}
	return sources, nil
}

// The previous release saved only the target ID in a notice. If its report
// has gone too, recover the missing member lookup once, never by display name
// alone. Current notices already include the name and need no migration.
func legacySources(tx storage.Tx, sources map[string]restrictionSource) (map[string]string, error) {
	missing := make(map[string]bool)
	for id, source := range sources {
		if source.name != "" {
			continue
		}
		var key string
		if guest, err := tx.Get(guestIndexKey(id), &key); err != nil {
			return nil, err
		} else if guest {
			source.guest = true
			sources[id] = source
			continue
		}
		if indexed, err := tx.Get(memberIndexKey(id), &key); err != nil {
			return nil, err
		} else if !indexed {
			missing[id] = true
		}
	}
	if len(missing) == 0 {
		return nil, nil
	}
	names, err := tx.List("mms_names")
	if err != nil {
		return nil, err
	}
	recovered := make(map[string]string)
	for key, raw := range names {
		var person struct{ ID, Name string }
		if err := json.Unmarshal(raw, &person); err != nil {
			return nil, err
		}
		if missing[person.ID] && nameKey(person.Name) == key {
			source := sources[person.ID]
			source.name = person.Name
			sources[person.ID] = source
			recovered[person.ID] = key
		}
	}
	return recovered, nil
}

func (s *Service) ActiveRestrictions(ctx context.Context, token string) ([]ActiveRestriction, error) {
	var rows []ActiveRestriction
	err := s.withAdmin(ctx, token, func(tx storage.Tx, _ string) error {
		reports, err := tx.List("mms_reports")
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		sources, err := restrictionSources(tx, reports, "", now)
		if err != nil {
			return err
		}
		recovered, err := legacySources(tx, sources)
		if err != nil {
			return err
		}
		rows = make([]ActiveRestriction, 0, len(sources))
		for id, source := range sources {
			r := ChatReport{TargetID: id, TargetName: source.name, TargetGuest: source.guest}
			target, err := r.resolve(tx)
			if err == ErrReportTarget {
				continue
			}
			if err != nil {
				return err
			}
			row := source.current(target, now)
			if row.MuteUntil > 0 || row.SuspendUntil > 0 {
				rows = append(rows, row)
			}
		}
		for id, key := range recovered {
			if err := tx.Put(memberIndexKey(id), key, time.Time{}); err != nil {
				return err
			}
		}
		slices.SortFunc(rows, func(a, b ActiveRestriction) int {
			return cmp.Or(cmp.Compare(b.SuspendUntil, a.SuspendUntil), cmp.Compare(b.MuteUntil, a.MuteUntil), cmp.Compare(a.TargetID, b.TargetID))
		})
		return nil
	})
	return rows, err
}

func (s *Service) LiftRestrictions(ctx context.Context, token string, in LiftRequest) error {
	return s.withAdmin(ctx, token, func(tx storage.Tx, _ string) error {
		if !validAdminID.MatchString(in.TargetID) || len(in.Version) != 64 || !in.Mute && !in.Suspend {
			return ErrReportInvalid
		}
		reports, err := tx.List("mms_reports")
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		sources, err := restrictionSources(tx, reports, in.TargetID, now)
		if err != nil {
			return err
		}
		source, ok := sources[in.TargetID]
		if !ok {
			return ErrRestrictionChanged
		}
		if source.name == "" {
			var key string
			if source.guest, err = tx.Get(guestIndexKey(in.TargetID), &key); err != nil {
				return err
			}
		}
		r := ChatReport{TargetID: in.TargetID, TargetName: source.name, TargetGuest: source.guest}
		target, err := r.resolve(tx)
		if err == ErrReportTarget {
			return ErrRestrictionChanged
		}
		if err != nil {
			return err
		}
		row := source.current(target, now)
		if row.Version != in.Version || in.Mute && row.MuteUntil == 0 || in.Suspend && row.SuspendUntil == 0 {
			return ErrRestrictionChanged
		}
		index, err := reportIndex(tx)
		if err != nil {
			return err
		}
		if err := target.update(tx, func(limits *restrictions) error {
			if in.Mute {
				limits.MuteUntil = 0
			}
			if in.Suspend {
				limits.SuspendUntil = 0
			}
			return nil
		}); err != nil {
			return err
		}
		if in.Mute {
			if err := tx.Delete("mms_moderation/mute-" + in.TargetID); err != nil {
				return err
			}
		}
		if in.Suspend {
			if err := tx.Delete("mms_moderation/suspend-" + in.TargetID); err != nil {
				return err
			}
		}
		return in.clearReports(tx, reports, index, now)
	})
}

// Multiple reports may have extended the same restriction. Remove evidence
// from each affected record and never extend an existing retention period.
func (in LiftRequest) clearReports(tx storage.Tx, reports map[string]json.RawMessage, index []reportRef, now int64) error {
	for i, ref := range index {
		if !ref.Reviewed {
			continue
		}
		key := "mms_reports/" + ref.ID
		raw, ok := reports[key]
		if !ok {
			continue
		}
		var r ChatReport
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if r.TargetID != in.TargetID {
			continue
		}
		changed := false
		if in.Mute && r.MuteUntil > now {
			r.MuteUntil, r.MuteLiftedAt, changed = 0, now, true
		}
		if in.Suspend && r.SuspendUntil > now {
			r.SuspendUntil, r.SuspendLiftedAt, changed = 0, now, true
		}
		if !changed {
			continue
		}
		r.Reason = ""
		r.ExpiresAt = ref.ExpiresAt
		if until := max(r.MuteUntil, r.SuspendUntil); until > now {
			r.ExpiresAt = min(r.ExpiresAt, until)
			if msg, ok := r.filterEvidence(); ok {
				r.Messages = []ReportMessage{msg}
			}
		} else {
			r.Messages, r.ActionReason = []ReportMessage{}, ""
		}
		index[i].ExpiresAt = r.ExpiresAt
		if err := tx.Put(key, r, time.UnixMilli(r.ExpiresAt)); err != nil {
			return err
		}
	}
	return saveReportIndex(tx, index)
}
