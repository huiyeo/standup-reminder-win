package engine

import (
	"fmt"
	"math"
	"time"

	"standup-reminder/internal/config"
)

// State represents the current phase of the sit-stand reminder state machine.
type State int

const (
	StateSitting State = iota
	StateWaitingForStand
	StateStanding
	StatePaused
)

func (s State) String() string {
	switch s {
	case StateSitting:
		return "sitting"
	case StateWaitingForStand:
		return "waiting_for_stand"
	case StateStanding:
		return "standing"
	case StatePaused:
		return "paused"
	default:
		return "unknown"
	}
}

// EventType represents side-effect notifications requested by the engine.
type EventType int

const (
	EventNone EventType = iota
	EventNotifyStandUp
	EventNotifyStandComplete
)

// Event describes an outgoing notification trigger from the engine.
type Event struct {
	Type           EventType
	IsNag          bool          // true when re-reminding in StateWaitingForStand
	SittingElapsed time.Duration // total sitting duration since last stand/reset
}

// Snapshot is a read-only view of the engine state for tray tooltips and menus.
type Snapshot struct {
	State        State
	Remaining    time.Duration
	SoftIdle     bool
	RestedByIdle bool
	IsAway       bool
	Config       config.Config
}

// TooltipText returns a concise Chinese status line suitable for the Windows tray tooltip.
func (s Snapshot) TooltipText() string {
	switch s.State {
	case StateSitting:
		if s.IsAway || s.RestedByIdle {
			return "久坐提醒 · 已离开座位（归来自动重置）"
		}
		if s.SoftIdle {
			return fmt.Sprintf("久坐提醒 · 空闲暂停中（剩余 %s）", formatDurationCN(s.Remaining))
		}
		return fmt.Sprintf("久坐提醒 · 剩余 %s", formatDurationCN(s.Remaining))
	case StateWaitingForStand:
		return "久坐提醒 · 该站起来活动了！"
	case StateStanding:
		return fmt.Sprintf("站立计时中 · 剩余 %s", formatDurationCN(s.Remaining))
	case StatePaused:
		return "久坐提醒 · 已暂停"
	default:
		return "久坐提醒"
	}
}

func formatDurationCN(d time.Duration) string {
	if d <= 0 {
		return "不到 1 分钟"
	}
	totalSec := int(math.Ceil(d.Seconds()))
	if totalSec < 60 {
		return fmt.Sprintf("%d 秒", totalSec)
	}
	mins := int(math.Ceil(d.Minutes()))
	return fmt.Sprintf("%d 分钟", mins)
}

// Engine implements the pure, deterministic sit-stand state machine.
type Engine struct {
	cfg            config.Config
	state          State
	remaining      time.Duration
	sittingElapsed time.Duration
	nagElapsed     time.Duration
	lastTick       time.Time
	isAway         bool
	awaySince      time.Time
	softIdle       bool
	restedByIdle   bool
}

// New creates a new Engine initialized in StateSitting.
func New(cfg config.Config, now time.Time) *Engine {
	cfg.Normalize()
	return &Engine{
		cfg:       cfg,
		state:     StateSitting,
		remaining: cfg.SitDuration(),
		lastTick:  now,
	}
}

// Snapshot returns the current read-only status.
func (e *Engine) Snapshot() Snapshot {
	return Snapshot{
		State:        e.state,
		Remaining:    e.remaining,
		SoftIdle:     e.softIdle,
		RestedByIdle: e.restedByIdle,
		IsAway:       e.isAway,
		Config:       e.cfg,
	}
}

// UpdateConfig applies new configuration. If sitting interval changed and we are
// currently sitting with remaining > new sit duration, remaining is clamped.
func (e *Engine) UpdateConfig(cfg config.Config) {
	cfg.Normalize()
	oldSit := e.cfg.SitDuration()
	e.cfg = cfg
	if e.state == StateSitting && oldSit != cfg.SitDuration() {
		// Adjust remaining proportionally or reset to new sit duration if remaining exceeds it
		if e.remaining > cfg.SitDuration() || e.remaining == oldSit {
			e.remaining = cfg.SitDuration()
		}
	}
}

// Tick advances the state machine using the current wall clock and OS idle duration.
func (e *Engine) Tick(now time.Time, idleDuration time.Duration) Event {
	dt := now.Sub(e.lastTick)
	e.lastTick = now
	if dt < 0 {
		// Clock jumped backward; ignore negative delta.
		dt = 0
	}
	// Detect implicit sleep/hibernate if wall clock jumped dramatically without PBT_APMSUSPEND
	if !e.isAway && dt >= e.cfg.StandDuration() {
		e.softIdle = false
		e.restedByIdle = false
		if e.state == StateStanding {
			if dt >= e.remaining {
				e.state = StateSitting
				e.remaining = e.cfg.SitDuration()
				return Event{Type: EventNone}
			}
		} else if e.state != StatePaused {
			e.state = StateSitting
			e.remaining = e.cfg.SitDuration()
			e.nagElapsed = 0
			return Event{Type: EventNone}
		}
	}

	if e.state == StatePaused {
		return Event{Type: EventNone}
	}

	// While locked/suspended, only standing countdown continues via wall clock.
	if e.isAway {
		return Event{Type: EventNone}
	}

	switch e.state {
	case StateSitting:
		return e.tickSitting(dt, idleDuration)
	case StateWaitingForStand:
		return e.tickWaitingForStand(dt, idleDuration)
	case StateStanding:
		return e.tickStanding(dt)
	default:
		return Event{Type: EventNone}
	}
}

func (e *Engine) tickSitting(dt, idleDuration time.Duration) Event {
	standDur := e.cfg.StandDuration()
	idlePause := e.cfg.IdlePauseDuration()

	if idleDuration >= standDur {
		e.restedByIdle = true
		e.softIdle = true
		e.remaining = e.cfg.SitDuration()
		return Event{Type: EventNone}
	}
	if idleDuration >= idlePause {
		e.softIdle = true
		return Event{Type: EventNone}
	}

	// User is active
	if e.restedByIdle {
		e.restedByIdle = false
		e.softIdle = false
		e.remaining = e.cfg.SitDuration()
		e.sittingElapsed = 0
		return Event{Type: EventNone}
	}
	e.softIdle = false

	e.remaining -= dt
	e.sittingElapsed += dt
	if e.remaining <= 0 {
		e.remaining = 0
		e.state = StateWaitingForStand
		e.nagElapsed = 0
		return Event{Type: EventNotifyStandUp, IsNag: false, SittingElapsed: e.sittingElapsed}
	}
	return Event{Type: EventNone}
}

func (e *Engine) tickWaitingForStand(dt, idleDuration time.Duration) Event {
	standDur := e.cfg.StandDuration()
	idlePause := e.cfg.IdlePauseDuration()

	// Fallback: user stood up without clicking the button -> auto-recover after standDur of idle!
	if idleDuration >= standDur {
		e.state = StateSitting
		e.remaining = e.cfg.SitDuration()
		e.sittingElapsed = 0
		e.nagElapsed = 0
		e.restedByIdle = true
		e.softIdle = true
		return Event{Type: EventNone}
	}

	// User is briefly away (maybe just stood up); don't nag an empty desk.
	if idleDuration >= idlePause {
		e.softIdle = true
		return Event{Type: EventNone}
	}

	// User is actively using the PC and hasn't acknowledged the reminder.
	e.softIdle = false
	e.sittingElapsed += dt
	e.nagElapsed += dt
	if e.nagElapsed >= e.cfg.NagDuration() {
		e.nagElapsed = 0
		return Event{Type: EventNotifyStandUp, IsNag: true, SittingElapsed: e.sittingElapsed}
	}
	return Event{Type: EventNone}
}

func (e *Engine) tickStanding(dt time.Duration) Event {
	// While standing, the user is expected to be idle; always count down.
	e.softIdle = false
	e.restedByIdle = false
	e.remaining -= dt
	if e.remaining <= 0 {
		e.state = StateSitting
		e.remaining = e.cfg.SitDuration()
		e.sittingElapsed = 0
		return Event{Type: EventNotifyStandComplete}
	}
	return Event{Type: EventNone}
}

// StartStand transitions into the 5-minute standing countdown.
func (e *Engine) StartStand(now time.Time) {
	e.lastTick = now
	e.state = StateStanding
	e.remaining = e.cfg.StandDuration()
	e.nagElapsed = 0
	e.softIdle = false
	e.restedByIdle = false
	e.isAway = false
}

// Snooze delays the stand reminder by SnoozeDuration.
func (e *Engine) Snooze(now time.Time) {
	e.lastTick = now
	e.state = StateSitting
	e.remaining = e.cfg.SnoozeDuration()
	e.nagElapsed = 0
	e.softIdle = false
	e.restedByIdle = false
}

// Skip skips the current break and starts a fresh sitting cycle.
func (e *Engine) Skip(now time.Time) {
	e.lastTick = now
	e.state = StateSitting
	e.remaining = e.cfg.SitDuration()
	e.sittingElapsed = 0
	e.nagElapsed = 0
	e.softIdle = false
	e.restedByIdle = false
}

// FinishStandEarly ends an active standing session and restarts sitting.
func (e *Engine) FinishStandEarly(now time.Time) {
	e.Skip(now)
}

// Reset restarts the sitting timer from full SitDuration.
func (e *Engine) Reset(now time.Time) {
	e.Skip(now)
}

// Pause pauses the engine (preserving remaining sitting time if sitting).
func (e *Engine) Pause(now time.Time) {
	e.lastTick = now
	if e.state != StateSitting || e.remaining <= 0 {
		e.remaining = e.cfg.SitDuration()
	}
	e.state = StatePaused
	e.nagElapsed = 0
	e.softIdle = false
	e.restedByIdle = false
}

// Resume returns from StatePaused to StateSitting.
func (e *Engine) Resume(now time.Time) {
	e.lastTick = now
	if e.state != StatePaused {
		return
	}
	if e.remaining <= 0 {
		e.remaining = e.cfg.SitDuration()
	}
	e.state = StateSitting
	e.isAway = false
	e.softIdle = false
	e.restedByIdle = false
}

// OnAway is called when the workstation is locked or system enters sleep.
func (e *Engine) OnAway(now time.Time) {
	if e.isAway {
		return
	}
	e.isAway = true
	e.awaySince = now
	e.lastTick = now
}

// OnReturn is called when the workstation is unlocked or system resumes from sleep.
func (e *Engine) OnReturn(now time.Time) Event {
	if !e.isAway {
		return Event{Type: EventNone}
	}
	awayDur := now.Sub(e.awaySince)
	if awayDur < 0 {
		awayDur = 0
	}
	e.isAway = false
	e.lastTick = now
	e.softIdle = false
	e.restedByIdle = false

	if e.state == StatePaused {
		return Event{Type: EventNone}
	}

	if e.state == StateStanding {
		if awayDur >= e.remaining {
			prevRemaining := e.remaining
			e.state = StateSitting
			e.remaining = e.cfg.SitDuration()
			// Only notify stand complete if they came back near the end of standing
			if awayDur <= prevRemaining+2*time.Minute {
				return Event{Type: EventNotifyStandComplete}
			}
			return Event{Type: EventNone}
		}
		e.remaining -= awayDur
		return Event{Type: EventNone}
	}

	// Sitting or WaitingForStand:
	if awayDur >= e.cfg.StandDuration() {
		// Away long enough to count as a break -> reset sitting timer
		e.state = StateSitting
		e.remaining = e.cfg.SitDuration()
		e.nagElapsed = 0
		return Event{Type: EventNone}
	}

	// Brief lock/away: resume where we left off (reset nag timer so we don't blast immediately)
	e.nagElapsed = 0
	return Event{Type: EventNone}
}
