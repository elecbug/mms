package account

import "time"

// Millisecond timestamps are server times. A zero expiry is permanent.
type Ownership struct {
	GrantedAt int64 `json:"grantedAt"`
	ExpiresAt int64 `json:"expiresAt,omitempty"`
}

type Inventory map[string]Ownership

func (o Ownership) active(now int64) bool {
	return o.GrantedAt > 0 && o.GrantedAt <= now && (o.ExpiresAt == 0 || now < o.ExpiresAt)
}

// The award window and the period of use are independent. A promotion may
// end while an already earned item remains usable. No client grants items.
type reward struct {
	id, value        string
	slot             func(*Avatar) *string
	quickWins        int
	startsAt, endsAt int64
	lifetime         time.Duration
}

var rewards = []reward{
	{id: "quick10", value: "trophy", slot: func(a *Avatar) *string { return &a.Head }, quickWins: 10},
}

func (r reward) grant(s *Stats, now int64) {
	if now < r.startsAt || (r.endsAt != 0 && now >= r.endsAt) || s.Inventory[r.id].active(now) {
		return
	}
	if s.Inventory == nil {
		s.Inventory = make(Inventory)
	}
	item := Ownership{GrantedAt: now}
	if r.lifetime > 0 {
		item.ExpiresAt = now + r.lifetime.Milliseconds()
	}
	s.Inventory[r.id] = item
}

// Only a newly settled public match affects streaks. Private rooms,
// abandoned matches, practice and legacy backfills cannot grant the prize.
func (s *Stats) recordStreak(m Match) {
	if m.RoomType != "quick" {
		return
	}
	if m.Outcome != "win" {
		s.QuickStreak = 0
		return
	}
	s.QuickStreak++
	s.BestQuickStreak = max(s.BestQuickStreak, s.QuickStreak)
	for _, r := range rewards {
		if r.quickWins > 0 && s.QuickStreak >= r.quickWins {
			r.grant(s, m.At)
		}
	}
}

func (a Avatar) available(owned Inventory, now int64) Avatar {
	for _, r := range rewards {
		slot := r.slot(&a)
		if *slot == r.value && !owned[r.id].active(now) {
			*slot = ""
		}
	}
	return a
}

// Recheck equipped items on sign-in and room entry. Most outfits are free
// and need no extra storage read.
func (c *credential) checkEquipment(get func(string, any) (bool, error)) error {
	now := time.Now().UnixMilli()
	if c.Avatar.available(nil, now) == c.Avatar {
		return nil
	}
	var profile struct{ Inventory Inventory }
	if _, err := get("mms_stats/"+c.ID, &profile); err != nil {
		return err
	}
	c.Avatar = c.Avatar.available(profile.Inventory, now)
	return nil
}
