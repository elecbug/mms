// Package game implements the authoritative rules. A Room belongs to a single
// transaction. Only Snapshot is sent to a browser.
package game

import (
	"errors"
	"math"
	"time"

	"github.com/elecbug/mms/internal/account"
)

const (
	PhaseWaiting = "waiting"
	PhasePlaying = "playing"
	PhaseEnded   = "ended"
	MarkFlag     = "flag"
	MarkQuestion = "question"
	// Only the server can put a hit in a player's private marks.
	markHit     = "hit"
	Normal      = "normal"
	Hardcore    = "hardcore"
	MinePenalty = 30
	MineStun    = 2 * time.Second
	maxSide     = 100
	maxCells    = maxSide * maxSide

	// A missing close frame (e.g. a crashed instance) must not hold a seat forever.
	lease = 60 * time.Second
	// SoloLease applies only while no opponent can join or wait on this seat.
	SoloLease = 10 * time.Minute
)

var seatIDs = [...]string{"p1", "p2", "p3", "p4"}

// The host may change Settings while the room is waiting for players.
type Settings struct {
	GameMode string `json:"gameMode"`
	Capacity int    `json:"capacity"`
	Level    string `json:"level"`
}

var Levels = []string{"easy", "normal", "hard", "expert", "giant", "mega"}

type Config struct {
	Width           int
	Height          int
	MineCount       int
	ScoreRate       float64
	CellBonus       float64
	IdleAfter       time.Duration
	DisconnectGrace time.Duration
}

func DefaultConfig() Config {
	return Config{Width: 12, Height: 12, MineCount: 25, ScoreRate: 10, CellBonus: 1, IdleAfter: 8 * time.Second, DisconnectGrace: 30 * time.Second}
}

func (c Config) validSize() bool {
	return c.Width >= 4 && c.Height >= 4 && c.Width <= maxSide && c.Height <= maxSide
}

func (c Config) Validate() error {
	switch {
	case !c.validSize():
		return errors.New("board dimensions must each be 4–100")
	case c.MineCount < 1 || c.MineCount > c.Width*c.Height-10:
		return errors.New("leave the central 3×3 area and at least one playable safe cell")
	case !(c.ScoreRate > 0 && c.ScoreRate <= 10000 && c.CellBonus >= 0 && c.CellBonus <= 10000):
		return errors.New("SCORE_RATE must be positive and CELL_BONUS nonnegative, both at most 10000")
	case c.IdleAfter < time.Second || c.IdleAfter > time.Hour || c.DisconnectGrace < time.Second || c.DisconnectGrace > 10*time.Minute:
		return errors.New("IDLE_AFTER must be 1–3600 and DISCONNECT_GRACE 1–600 seconds")
	}
	return nil
}

// Only orient a board before play. Saved tile and mark indices depend on
// the original width for the lifetime of a round.
func (c Config) portrait() Config {
	if c.Width > c.Height {
		c.Width, c.Height = c.Height, c.Width
	}
	return c
}

func (c Config) Level(level string) (Config, error) {
	switch level {
	case "easy":
		c.Width, c.Height, c.MineCount = 8, 8, 10
	case "normal", "":
	case "hard":
		c.Width, c.Height, c.MineCount = 16, 16, 45
	case "expert":
		c.Width, c.Height, c.MineCount = 16, 30, 99
	case "giant":
		c.Width, c.Height, c.MineCount = 48, 64, 600
	case "mega":
		c.Width, c.Height, c.MineCount = 100, 100, 2000
	default:
		return c, ErrRequest
	}
	return c.portrait(), nil
}

type Cell struct {
	Mine   bool       `json:"m,omitempty"`
	Value  int8       `json:"v,omitempty"`
	Opener cellOpener `json:"o,omitempty"`
}

func (c Cell) IsOpen() bool { return c.Opener != 0 }

func (c Cell) OpenedBy() string {
	if !c.Opener.valid() {
		return ""
	}
	return packedOwners[c.Opener]
}

type PublicCell struct {
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Value    int    `json:"value"`
	OpenedBy string `json:"openedBy,omitempty"`
}

type PublicMark struct {
	X     int    `json:"x"`
	Y     int    `json:"y"`
	State string `json:"state"`
}

// SafeOpen records the pressed tile, not every tile in a flood. The room
// sequence distinguishes repeated chords even across coalesced updates.
type SafeOpen struct {
	Seq   uint64 `json:"seq"`
	Index int    `json:"index"`
}

type Player struct {
	Avatar      account.Avatar `json:"avatar"`
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Guest       bool           `json:"guest"`
	Score       float64        `json:"score"`
	Combo       int            `json:"combo"`
	Connected   bool           `json:"connected"`
	Ready       bool           `json:"ready"`
	Bot         bool           `json:"bot,omitempty"`
	BotReady    bool           `json:"botReady,omitempty"`
	BotLevel    int            `json:"botLevel,omitempty"`
	MineHits    int            `json:"mineHits,omitempty"`
	Eliminated  string         `json:"eliminated,omitempty"`
	Outcome     string         `json:"outcome,omitempty"`
	OpenedSafe  int            `json:"openedSafe"`
	SafeClicks  int            `json:"safeClicks"`
	LastOpen    *SafeOpen      `json:"lastOpen,omitempty"`
	GraceMsLeft int64          `json:"graceMsLeft,omitempty"`
}

type seat struct {
	Player
	Owner          string
	Connection     string
	Seen           time.Time
	DisconnectedAt time.Time
	StunnedUntil   time.Time `json:",omitzero"`
	ChatRefill     time.Time `json:",omitzero"`
	ChatAfter      uint64    `json:",omitempty"`
	Blocked        []string  `json:",omitempty"` // Private owner IDs, never sent to players.
	NextMove       time.Time `json:",omitzero"`
	BotFocus       int       `json:",omitempty"` // One-based last click, zero before the first turn.
	BotTarget      int       `json:",omitempty"` // One-based planned click. Never sent to clients.
	BotIntent      botIntent `json:",omitempty"`
	BotSeen        int       `json:",omitempty"` // Public safe tile count when planning.
	Left           bool
	Marks          cellMarks
	LastResult     *RoundSummary `json:",omitempty"`

	// Private round facts. Missing fields in a pre-upgrade game cannot
	// certify that a player has left the board untouched since the start.
	NoBoardActions bool `json:",omitempty"`
	LastAtHalf     bool `json:",omitempty"`
	WaitBonus      bool `json:",omitempty"`
}

// If a room update skips directly from playing to waiting, each returning
// player can still see their own score without retaining the finished board.
type RoundSummary struct {
	Outcome     string  `json:"outcome"`
	Score       float64 `json:"score"`
	CoinsEarned int     `json:"coinsEarned,omitempty"`
}

type Result struct {
	WinnerID string   `json:"winnerId,omitempty"`
	TiedIDs  []string `json:"tiedIds,omitempty"`
	LoserID  string   `json:"loserId,omitempty"`
	Reason   string   `json:"reason"`
	Message  string   `json:"message"`
}

type Event struct {
	AtUnixMs int64   `json:"atUnixMs"`
	Type     string  `json:"type"`
	PlayerID string  `json:"playerId,omitempty"`
	Message  string  `json:"message"`
	Tiles    int     `json:"tiles,omitempty"`
	Points   float64 `json:"points,omitempty"`
}

type ChatMessage struct {
	ID       uint64 `json:"id"`
	SentAt   int64  `json:"sentAt"`
	PlayerID string `json:"playerId"`
	Name     string `json:"name"`
	Text     string `json:"text"`
}

type Snapshot struct {
	Settings
	ScoreRules
	SettingsVersion uint64        `json:"settingsVersion"`
	HostID          string        `json:"hostId,omitempty"`
	ReturnedBy      string        `json:"returnedBy,omitempty"`
	LastResult      *RoundSummary `json:"lastResult,omitempty"`
	CoinsEarned     int           `json:"coinsEarned,omitempty"`
	CountdownMsLeft int64         `json:"countdownMsLeft,omitempty"`
	Delta           bool          `json:"delta,omitempty"`
	Seq             uint64        `json:"seq"`
	RoomID          string        `json:"roomId"`
	Roster          uint64        `json:"roster"`
	Mode            string        `json:"mode"`
	Phase           string        `json:"phase"`
	Round           int           `json:"round"`
	Width           int           `json:"width"`
	Height          int           `json:"height"`
	MineCount       int           `json:"mineCount"`
	PartialPlayers  bool          `json:"partialPlayers,omitempty"`
	Players         []Player      `json:"players"`
	Revealed        []PublicCell  `json:"revealed"`
	RevealedData    []byte        `json:"revealedData,omitempty"`
	Marks           []PublicMark  `json:"marks"`
	RevealedSafe    int           `json:"revealedSafe"`
	SafeTotal       int           `json:"safeTotal"`
	ScorePool       float64       `json:"scorePool"`
	IdleMsLeft      int64         `json:"idleMsLeft"`
	StunMsLeft      int64         `json:"stunMsLeft,omitempty"`
	IdleMs          int64         `json:"idleMs"`
	ElapsedMs       int64         `json:"elapsedMs"`
	Result          *Result       `json:"result,omitempty"`
	SoloResult      bool          `json:"soloResult,omitempty"`
	PracticeVersion uint64        `json:"practiceVersion,omitempty"`
	KeepEvents      int           `json:"keepEvents,omitempty"`
	Events          []Event       `json:"events"`
	KeepChat        int           `json:"keepChat,omitempty"`
	Chat            []ChatMessage `json:"chat,omitzero"`
}

type Action struct {
	Type            string    `json:"type"`
	RoomID          string    `json:"roomId,omitempty"`
	Phase           string    `json:"phase,omitempty"`
	Roster          uint64    `json:"roster,omitempty"`
	SettingsVersion uint64    `json:"settingsVersion,omitempty"`
	Settings        *Settings `json:"settings,omitempty"`
	BotCount        int       `json:"botCount,omitempty"`
	BotLevel        int       `json:"botLevel,omitempty"`
	Text            string    `json:"text,omitempty"`
	Round           int       `json:"round"`
	X               *int      `json:"x,omitempty"`
	Y               *int      `json:"y,omitempty"`
	Ready           *bool     `json:"ready,omitempty"`
	State           string    `json:"state,omitempty"`
}

func comboMultiplier(combo int) float64 { return math.Min(1.5, 1+float64(combo)*0.1) }
