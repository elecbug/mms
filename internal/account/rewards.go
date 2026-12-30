package account

import (
	"slices"
	"strings"
	"time"
)

type decoration struct {
	id       string
	minTotal float64
}

var decorations = []decoration{
	{id: "admin"},
	{id: "robot", minTotal: 100_000},
	{id: "demon", minTotal: 500_000},
	{id: "angel", minTotal: 1_000_000},
	{id: "early"},
}

// A gift unlocks wings independently of the current human match total.
// The early adopter wings have no score threshold and require a gift.
func (d decoration) unlocked(s *Stats, now int64) bool {
	if d.id == "admin" {
		return false
	}
	if d.minTotal > 0 && s.Scores.TotalScore >= d.minTotal {
		return true
	}
	key := "decoration:" + d.id
	item := s.Inventory[key]
	return item.Gift == key && item.active(now)
}

// Decorations reports access without changing inventory.
func (s *Stats) Decorations(admin bool) []string {
	now := time.Now().UnixMilli()
	allowed := make([]string, 0, len(decorations))
	for _, d := range decorations {
		if admin || d.unlocked(s, now) {
			allowed = append(allowed, d.id)
		}
	}
	return allowed
}

// Millisecond timestamps are server times. A zero expiry is permanent.
type Ownership struct {
	GrantedAt int64  `json:"grantedAt"`
	ExpiresAt int64  `json:"expiresAt,omitempty"`
	Gift      string `json:"gift,omitempty"` // slot:value for a gift, empty for a reward or purchase
}

type Inventory map[string]Ownership

func (o Ownership) active(now int64) bool {
	return o.GrantedAt > 0 && o.GrantedAt <= now && (o.ExpiresAt == 0 || now < o.ExpiresAt)
}

// The award window and the period of use are independent. A promotion may
// end while an already earned item remains usable. No client grants items.
type reward struct {
	id, slot, value  string
	quickWins        int // Consecutive quick wins.
	totalQuickWins   int
	startsAt, endsAt int64
	lifetime         time.Duration
}

var coinGlasses = reward{id: "dollar", slot: "glasses", value: "dollar"}
var mineDetector = reward{id: "detector", slot: "hand", value: "detector"}
var laserGlasses = reward{id: "laser", slot: "glasses", value: "laser"}
var comebackHat = reward{id: "comeback", slot: "head", value: "comeback"}
var ghostCat = reward{id: "ghost", slot: "fur", value: "ghost"}
var superGhostCat = reward{id: "superghost", slot: "fur", value: "superghost"}
var scopeGlasses = reward{id: "scope", slot: "glasses", value: "scope"}
var cosmosEffect = reward{id: "cosmos", slot: "effect", value: "cosmos"}
var hourglass = reward{id: "hourglass", slot: "hand", value: "hourglass"}
var battlefield = reward{id: "battlefield", slot: "effect", value: "battlefield"}

var rewards = []reward{
	{id: "quick10", slot: "head", value: "trophy", quickWins: 10},
	{id: "wins100", slot: "neck", value: "medal", totalQuickWins: 100},
	{id: "wins200", slot: "glasses", value: "comet", totalQuickWins: 200},
	{id: "wins500", slot: "effect", value: "fireworks", totalQuickWins: 500},
	{id: "wins1000", slot: "head", value: "laurel", totalQuickWins: 1000},
	coinGlasses,
	mineDetector,
	laserGlasses,
	comebackHat,
	ghostCat,
	superGhostCat,
	scopeGlasses,
	cosmosEffect,
	hourglass,
	battlefield,
}

func rewardFor(slot, value string) (reward, bool) {
	for _, r := range rewards {
		if r.slot == slot && r.value == value {
			return r, true
		}
	}
	return reward{}, false
}

func (r reward) grant(s *Stats, now int64, gift string) error {
	if now < r.startsAt || (r.endsAt != 0 && now >= r.endsAt) {
		return ErrGiftUnavailable
	}
	// A match can finish before a gift but settle after it. An older
	// award must not erase the recorded gift or shorten its lifetime.
	if existing := s.Inventory[r.id]; existing.GrantedAt > now || existing.active(now) {
		return ErrGiftOwned
	}
	if s.Inventory == nil {
		s.Inventory = make(Inventory)
	}
	item := Ownership{GrantedAt: now, Gift: gift}
	if r.lifetime > 0 {
		item.ExpiresAt = now + r.lifetime.Milliseconds()
	}
	s.Inventory[r.id] = item
	return nil
}

// Older lifetime totals include private matches and unlabeled results.
// Only wins explicitly recorded as quick matches qualify.
func (r reward) reachedQuickWins(s *Stats) bool {
	return r.totalQuickWins > 0 && s.ByRoomType["quick"].Wins >= r.totalQuickWins
}

// Announce only new achievements. Backfills, gifts and purchases also call
// grant, but do not trigger a lobby celebration.
func (r reward) earn(s *Stats, at int64) {
	if r.grant(s, at, "") == nil {
		s.queuePerk(r.id, at)
	}
}

// Spending coins after the first qualifying balance keeps the glasses.
func (s *Stats) checkCoinReward(now int64, received int) {
	const goal = 1000
	if s.Coins == nil || *s.Coins < goal || s.Inventory[coinGlasses.id].GrantedAt != 0 {
		return
	}
	if *s.Coins-received < goal {
		coinGlasses.earn(s, now)
	} else {
		coinGlasses.grant(s, now, "")
	}
}

func (s *Stats) checkLaserReward(now int64, newWin bool) {
	const goal = 10
	if s.AI == nil || s.Inventory[laserGlasses.id].GrantedAt != 0 {
		return
	}
	wins := s.AI.soloWins()
	if newWin && wins == goal {
		laserGlasses.earn(s, now)
	} else if wins >= goal {
		laserGlasses.grant(s, now, "")
	}
}

var perkLevels = [...]string{"easy", "normal", "hard", "expert", "giant", "mega"}
var perkModes = [...]string{"normal", "hardcore"}

func (m Match) humanQuickWin() bool {
	return m.RoomType == "quick" && m.BotCount == 0 && m.Outcome == "win" &&
		m.Capacity >= 2 && m.Capacity <= 4 && slices.Contains(perkModes[:], m.GameMode)
}

// Legacy setup summaries mix quick and private games. A setup with more
// victories than all non-quick wins combined must include a quick win.
// Otherwise only a retained match can prove the room type.
func (s *Stats) backfillQuickBoards() {
	if s.QuickBoards != nil {
		return
	}
	s.QuickBoards = make(map[string]bool)
	for _, m := range s.Recent {
		if m.humanQuickWin() && slices.Contains(perkLevels[:], m.Level) {
			s.QuickBoards[m.GameMode+"/"+m.Level] = true
		}
	}
	quick := s.ByRoomType["quick"].Wins
	if quick <= 0 || quick > s.Scores.Wins {
		return
	}
	// Ignore incomplete or inconsistent historical totals.
	for _, groups := range []breakdown{s.ByRoomType, s.BySetup} {
		total := 0
		for _, row := range groups {
			total += row.Wins
		}
		if total != s.Scores.Wins {
			return
		}
	}
	other := s.Scores.Wins - quick
	for _, mode := range perkModes {
		for _, level := range perkLevels {
			wins := s.BySetup[mode+"/2/"+level].Wins + s.BySetup[mode+"/3/"+level].Wins + s.BySetup[mode+"/4/"+level].Wins
			if wins > other {
				s.QuickBoards[mode+"/"+level] = true
			}
		}
	}
}

func (s *Stats) qualifiedForCosmos() bool {
	return s.Inventory[cosmosEffect.id].GrantedAt == 0 && len(s.QuickBoards) == len(perkModes)*len(perkLevels)
}

func (s *Stats) recordWinPerks(m Match) {
	if !m.humanQuickWin() {
		return
	}
	if slices.Contains(perkLevels[:], m.Level) {
		s.QuickBoards[m.GameMode+"/"+m.Level] = true
	}
	if m.GameMode == "normal" {
		if m.Level == "mega" || m.Board100x100 {
			battlefield.earn(s, m.At)
		}
		if m.MostMineHits && m.Play != nil && m.Play.MineHits > 0 {
			mineDetector.earn(s, m.At)
		}
		if m.WaitBonus {
			hourglass.earn(s, m.At)
		}
	}
	if m.Capacity == 4 && m.LastAtHalf {
		comebackHat.earn(s, m.At)
	}
	if m.Capacity == 4 && m.GameMode == "hardcore" && m.AllRivalsMined {
		ghostCat.earn(s, m.At)
		if m.NoBoardActions {
			superGhostCat.earn(s, m.At)
		}
	}
	if m.PerfectFlags {
		scopeGlasses.earn(s, m.At)
	}
	if s.qualifiedForCosmos() {
		cosmosEffect.earn(s, m.At)
	}
}

// addScore already counted this match toward cumulative wins. Only a
// newly settled quick match may change the streak or grant its trophy.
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
		if (r.quickWins > 0 && s.QuickStreak >= r.quickWins) || r.reachedQuickWins(s) {
			r.earn(s, m.At)
		}
	}
}

func (a Avatar) available(stats *Stats, now int64) Avatar {
	if stats == nil {
		stats = &Stats{}
	}
	if a.Decoration != "" && !slices.ContainsFunc(decorations, func(d decoration) bool {
		return d.id == a.Decoration && d.unlocked(stats, now)
	}) {
		a.Decoration = ""
	}
	remove := func(part, value string) {
		for _, name := range itemSlots(part) {
			if slot := a.slot(name); *slot == value {
				*slot = ""
			}
		}
	}
	for _, r := range rewards {
		if !stats.Inventory[r.id].active(now) {
			remove(r.slot, r.value)
		}
	}
	for _, offer := range shopItems {
		if stats.Inventory[offer.Item].active(now) {
			continue
		}
		part, value, _ := strings.Cut(offer.Item, ":")
		remove(part, value)
	}
	return a
}

// Older outfits could wear Cosmos on the back alongside another effect.
// Keep that other effect if Cosmos has expired or admin access was removed.
func (a Avatar) restore(stats *Stats, now int64, admin bool) Avatar {
	if a.Decoration == cosmosEffect.value {
		a.Decoration = ""
		if admin || stats != nil && stats.Inventory[cosmosEffect.id].active(now) {
			a.Effect = cosmosEffect.value
		}
	}
	if admin {
		return a
	}
	return a.available(stats, now)
}

// Recheck equipped items on sign-in and room entry. Most outfits are free
// and need no extra storage read.
func (s *Service) checkEquipment(c *credential, get func(string, any) (bool, error)) error {
	now := time.Now().UnixMilli()
	if s.IsAdmin(c.Identity) {
		c.Avatar = c.Avatar.restore(nil, now, true)
		return nil
	}
	if c.Avatar.available(nil, now) == c.Avatar {
		return nil
	}
	var profile Stats
	if _, err := get("mms_stats/"+c.ID, &profile); err != nil {
		return err
	}
	profile.backfill(now)
	c.Avatar = c.Avatar.restore(&profile, now, false)
	return nil
}
