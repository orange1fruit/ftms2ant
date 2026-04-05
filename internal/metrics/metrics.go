package metrics

import (
	"sync"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/ftms"
)

const (
	StateReady    uint8 = 2
	StateInUse    uint8 = 3
	StateFinished uint8 = 4
)

type Snapshot struct {
	Timestamp         time.Time
	Connected         bool
	State             uint8
	ElapsedSeconds    uint16
	DistanceMeters    uint32
	HasDistance       bool
	StrokeRateSPM     uint8
	HasStrokeRate     bool
	StrokeCount       uint16
	HasStrokeCount    bool
	PaceSecondsPer500 uint16
	HasPace           bool
	PowerWatts        int16
	HasPower          bool
	CaloriesKCal      uint16
	HasCalories       bool
	ResistanceLevel   int16
	HasResistance     bool
	HeartRateBPM      uint8
	HasHeartRate      bool
}

func (s Snapshot) InstantSpeedMillimetersPerSecond() (uint16, bool) {
	if !s.HasPace || s.PaceSecondsPer500 == 0 {
		return 0, false
	}
	speed := uint32(500000) / uint32(s.PaceSecondsPer500)
	if speed > 0xFFFF {
		speed = 0xFFFF
	}
	return uint16(speed), true
}

func (s Snapshot) CycleLengthCentimeters() (uint8, bool) {
	return 0xFF, false
}

type Tracker struct {
	mu         sync.RWMutex
	clock      func() time.Time
	baseTime   time.Time
	lastPacket time.Time
	lastActive time.Time
	finishedAt time.Time
	snapshot   Snapshot
	wasActive  bool
}

func NewTracker(clock func() time.Time) *Tracker {
	if clock == nil {
		clock = time.Now
	}
	return &Tracker{
		clock: clock,
		snapshot: Snapshot{
			State: StateReady,
		},
	}
}

func (t *Tracker) Apply(now time.Time, update ftms.RowerUpdate) Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()

	if now.IsZero() {
		now = t.clock()
	}
	if t.shouldResetForNewSession(update) {
		t.resetLocked(now)
	}
	if t.baseTime.IsZero() {
		t.baseTime = now
	}
	t.lastPacket = now
	t.snapshot.Timestamp = now
	t.snapshot.Connected = true

	if update.ElapsedTimeSeconds != nil {
		t.snapshot.ElapsedSeconds = *update.ElapsedTimeSeconds
	} else {
		t.snapshot.ElapsedSeconds = uint16(now.Sub(t.baseTime).Seconds())
	}

	if update.DistanceMeters != nil {
		if !t.snapshot.HasDistance || *update.DistanceMeters >= t.snapshot.DistanceMeters {
			t.snapshot.DistanceMeters = *update.DistanceMeters
			t.snapshot.HasDistance = true
		}
	}
	if update.StrokeRateSPM != nil {
		t.snapshot.StrokeRateSPM = *update.StrokeRateSPM
		t.snapshot.HasStrokeRate = true
	}
	if update.StrokeCount != nil {
		if !t.snapshot.HasStrokeCount || *update.StrokeCount >= t.snapshot.StrokeCount {
			t.snapshot.StrokeCount = *update.StrokeCount
			t.snapshot.HasStrokeCount = true
		}
	}
	if update.PaceSecondsPer500m != nil {
		t.snapshot.PaceSecondsPer500 = *update.PaceSecondsPer500m
		t.snapshot.HasPace = true
	}
	if update.PowerWatts != nil {
		t.snapshot.PowerWatts = *update.PowerWatts
		t.snapshot.HasPower = true
	}
	if update.TotalCalories != nil {
		t.snapshot.CaloriesKCal = *update.TotalCalories
		t.snapshot.HasCalories = true
	}
	if update.ResistanceLevel != nil {
		t.snapshot.ResistanceLevel = *update.ResistanceLevel
		t.snapshot.HasResistance = true
	}
	if update.HeartRateBPM != nil && *update.HeartRateBPM > 0 {
		t.snapshot.HeartRateBPM = *update.HeartRateBPM
		t.snapshot.HasHeartRate = true
	}

	if isActive(t.snapshot) {
		t.lastActive = now
		t.finishedAt = time.Time{}
		t.snapshot.State = StateInUse
		t.wasActive = true
	} else {
		t.advanceLocked(now)
	}

	return t.snapshot
}

func (t *Tracker) shouldResetForNewSession(update ftms.RowerUpdate) bool {
	if update.ElapsedTimeSeconds != nil && t.snapshot.ElapsedSeconds > 0 && *update.ElapsedTimeSeconds < t.snapshot.ElapsedSeconds {
		return true
	}
	if update.DistanceMeters != nil && t.snapshot.HasDistance && *update.DistanceMeters < t.snapshot.DistanceMeters {
		return true
	}
	if update.StrokeCount != nil && t.snapshot.HasStrokeCount && *update.StrokeCount < t.snapshot.StrokeCount {
		return true
	}
	return false
}

func (t *Tracker) resetLocked(now time.Time) {
	t.baseTime = now
	t.lastPacket = time.Time{}
	t.lastActive = time.Time{}
	t.finishedAt = time.Time{}
	t.wasActive = false
	t.snapshot = Snapshot{
		State: StateReady,
	}
}

func (t *Tracker) Advance(now time.Time) Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.IsZero() {
		now = t.clock()
	}
	t.advanceLocked(now)
	t.snapshot.Timestamp = now
	return t.snapshot
}

func (t *Tracker) MarkDisconnected(now time.Time) Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.IsZero() {
		now = t.clock()
	}
	t.snapshot.Timestamp = now
	t.snapshot.Connected = false
	t.snapshot.State = StateReady
	t.finishedAt = time.Time{}
	t.wasActive = false
	return t.snapshot
}

func (t *Tracker) Snapshot() Snapshot {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.snapshot
}

func (t *Tracker) advanceLocked(now time.Time) {
	if t.wasActive && !t.lastActive.IsZero() && now.Sub(t.lastActive) >= 3*time.Second {
		if t.snapshot.State != StateFinished {
			t.snapshot.State = StateFinished
			t.finishedAt = now
		}
	}
	if t.snapshot.State == StateFinished && !t.finishedAt.IsZero() && now.Sub(t.finishedAt) >= 15*time.Second {
		t.snapshot.State = StateReady
		t.wasActive = false
	}
	if !t.wasActive && t.snapshot.State == 0 {
		t.snapshot.State = StateReady
	}
}

func isActive(snapshot Snapshot) bool {
	if snapshot.HasStrokeRate && snapshot.StrokeRateSPM > 0 {
		return true
	}
	if snapshot.HasPower && snapshot.PowerWatts > 0 {
		return true
	}
	if snapshot.HasStrokeRate || snapshot.HasPower {
		return false
	}
	return snapshot.HasPace && snapshot.PaceSecondsPer500 > 0 && snapshot.PaceSecondsPer500 != 0xFFFF
}
