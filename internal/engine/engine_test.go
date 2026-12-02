package engine

import (
	"testing"
	"time"

	"standup-reminder/internal/config"
)

func TestFullSitStandCycle(t *testing.T) {
	cfg := config.Default()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	eng := New(cfg, now)

	// Sit for 44 minutes -> still sitting
	for i := 0; i < 44; i++ {
		now = now.Add(time.Minute)
		ev := eng.Tick(now, 0)
		if ev.Type != EventNone {
			t.Fatalf("unexpected event at minute %d: %+v", i+1, ev)
		}
	}
	if eng.Snapshot().State != StateSitting {
		t.Fatalf("expected StateSitting, got %v", eng.Snapshot().State)
	}

	// Minute 45 -> WaitingForStand + EventNotifyStandUp
	now = now.Add(time.Minute)
	ev := eng.Tick(now, 0)
	if ev.Type != EventNotifyStandUp || ev.IsNag {
		t.Fatalf("expected initial standup notify, got %+v", ev)
	}
	if eng.Snapshot().State != StateWaitingForStand {
		t.Fatalf("expected StateWaitingForStand, got %v", eng.Snapshot().State)
	}

	// User clicks StartStand
	eng.StartStand(now)
	if eng.Snapshot().State != StateStanding {
		t.Fatalf("expected StateStanding, got %v", eng.Snapshot().State)
	}

	// Stand for 5 minutes (even with 5 min OS idle, standing must still finish!)
	for i := 1; i <= 4; i++ {
		now = now.Add(time.Minute)
		ev = eng.Tick(now, time.Duration(i)*time.Minute)
		if ev.Type != EventNone {
			t.Fatalf("unexpected event during stand minute %d: %+v", i, ev)
		}
	}
	now = now.Add(time.Minute)
	ev = eng.Tick(now, 5*time.Minute)
	if ev.Type != EventNotifyStandComplete {
		t.Fatalf("expected EventNotifyStandComplete, got %+v", ev)
	}
	if eng.Snapshot().State != StateSitting || eng.Snapshot().Remaining != 45*time.Minute {
		t.Fatalf("expected fresh sitting cycle, got %+v", eng.Snapshot())
	}
}

func TestWaitingForStandNagAndIdleAutoRecover(t *testing.T) {
	cfg := config.Default()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	eng := New(cfg, now)

	// Advance to WaitingForStand
	for i := 0; i < 45; i++ {
		now = now.Add(time.Minute)
		eng.Tick(now, 0)
	}

	// User ignores notification for 5 active minutes -> gentle nag fires
	var ev Event
	for i := 0; i < 5; i++ {
		now = now.Add(time.Minute)
		ev = eng.Tick(now, 0)
	}
	if ev.Type != EventNotifyStandUp || !ev.IsNag {
		t.Fatalf("expected nag event after 5 active minutes, got %+v", ev)
	}

	// Now user stands up without clicking button -> idle reaches 5 minutes -> auto-recovers to Sitting
	now = now.Add(time.Minute)
	ev = eng.Tick(now, 5*time.Minute)
	if ev.Type != EventNone {
		t.Fatalf("expected no event on idle auto-recover, got %+v", ev)
	}
	snap := eng.Snapshot()
	if snap.State != StateSitting || !snap.RestedByIdle || snap.Remaining != 45*time.Minute {
		t.Fatalf("expected auto-recovered sitting state, got %+v", snap)
	}
}

func TestSmartIdlePauseAndReset(t *testing.T) {
	cfg := config.Default()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	eng := New(cfg, now)

	// Sit actively for 20 minutes -> 25 min remaining
	for i := 0; i < 20; i++ {
		now = now.Add(time.Minute)
		eng.Tick(now, 0)
	}
	if eng.Snapshot().Remaining != 25*time.Minute {
		t.Fatalf("expected 25m remaining, got %v", eng.Snapshot().Remaining)
	}

	// Brief idle (2 minutes, < 5 min stand duration) -> pauses without decrementing
	now = now.Add(time.Minute)
	eng.Tick(now, 2*time.Minute)
	if eng.Snapshot().Remaining != 25*time.Minute || !eng.Snapshot().SoftIdle {
		t.Fatalf("expected soft-idle pause at 25m, got %+v", eng.Snapshot())
	}

	// Long idle (5 minutes) -> resets to 45m
	now = now.Add(time.Minute)
	eng.Tick(now, 5*time.Minute)
	if eng.Snapshot().Remaining != 45*time.Minute || !eng.Snapshot().RestedByIdle {
		t.Fatalf("expected rested reset to 45m, got %+v", eng.Snapshot())
	}
}

func TestLockUnlockBehavior(t *testing.T) {
	cfg := config.Default()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	eng := New(cfg, now)

	// Sit 30 min -> 15 min remaining
	for i := 0; i < 30; i++ {
		now = now.Add(time.Minute)
		eng.Tick(now, 0)
	}

	// Short lock (3 min) -> resumes at 15 min
	eng.OnAway(now)
	now = now.Add(3 * time.Minute)
	eng.OnReturn(now)
	if eng.Snapshot().Remaining != 15*time.Minute {
		t.Fatalf("expected 15m remaining after short lock, got %v", eng.Snapshot().Remaining)
	}

	// Long lock (6 min >= 5 min stand) -> resets to 45 min
	eng.OnAway(now)
	now = now.Add(6 * time.Minute)
	eng.OnReturn(now)
	if eng.Snapshot().Remaining != 45*time.Minute {
		t.Fatalf("expected 45m reset after long lock, got %v", eng.Snapshot().Remaining)
	}
}

func TestSnoozeAndSkip(t *testing.T) {
	cfg := config.Default()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	eng := New(cfg, now)

	eng.Snooze(now)
	if eng.Snapshot().State != StateSitting || eng.Snapshot().Remaining != 10*time.Minute {
		t.Fatalf("expected 10m snooze, got %+v", eng.Snapshot())
	}

	eng.Skip(now)
	if eng.Snapshot().State != StateSitting || eng.Snapshot().Remaining != 45*time.Minute {
		t.Fatalf("expected 45m after skip, got %+v", eng.Snapshot())
	}
}

func TestSittingElapsedAcrossSnoozeAndNag(t *testing.T) {
	cfg := config.Default()
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	eng := New(cfg, now)

	var lastEv Event
	for i := 0; i < 45; i++ {
		now = now.Add(time.Minute)
		lastEv = eng.Tick(now, 0)
	}
	if lastEv.Type != EventNotifyStandUp || lastEv.IsNag || lastEv.SittingElapsed != 45*time.Minute {
		t.Fatalf("expected 45m sitting elapsed on initial notify, got %+v", lastEv)
	}

	eng.Snooze(now)
	for i := 0; i < 10; i++ {
		now = now.Add(time.Minute)
		lastEv = eng.Tick(now, 0)
	}
	if lastEv.Type != EventNotifyStandUp || lastEv.IsNag || lastEv.SittingElapsed != 55*time.Minute {
		t.Fatalf("expected 55m sitting elapsed after 10m snooze, got %+v", lastEv)
	}

	for i := 0; i < 5; i++ {
		now = now.Add(time.Minute)
		lastEv = eng.Tick(now, 0)
	}
	if lastEv.Type != EventNotifyStandUp || !lastEv.IsNag || lastEv.SittingElapsed != 60*time.Minute {
		t.Fatalf("expected 60m sitting elapsed on nag, got %+v", lastEv)
	}

	eng.Skip(now)
	for i := 0; i < 45; i++ {
		now = now.Add(time.Minute)
		lastEv = eng.Tick(now, 0)
	}
	if lastEv.Type != EventNotifyStandUp || lastEv.IsNag || lastEv.SittingElapsed != 45*time.Minute {
		t.Fatalf("expected 45m sitting elapsed after skip reset, got %+v", lastEv)
	}
}
