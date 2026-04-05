package metrics

import (
	"testing"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/ftms"
)

func TestIsActiveIgnoresStalePaceWhenStrokeRateAndPowerAreZero(t *testing.T) {
	snapshot := Snapshot{
		HasStrokeRate:     true,
		StrokeRateSPM:     0,
		HasPower:          true,
		PowerWatts:        0,
		HasPace:           true,
		PaceSecondsPer500: 829,
	}

	if isActive(snapshot) {
		t.Fatalf("expected snapshot to be inactive when stroke rate and power are explicitly zero")
	}
}

func TestIsActiveFallsBackToPaceWhenStrokeRateAndPowerAreUnavailable(t *testing.T) {
	snapshot := Snapshot{
		HasPace:           true,
		PaceSecondsPer500: 125,
	}

	if !isActive(snapshot) {
		t.Fatalf("expected snapshot with only pace to be active")
	}
}

func TestTrackerResetsCountersWhenElapsedTimeRestarts(t *testing.T) {
	tracker := NewTracker(nil)

	first := tracker.Apply(time.Unix(100, 0), ftms.RowerUpdate{
		ElapsedTimeSeconds: uint16Ptr(99),
		DistanceMeters:     uint32Ptr(240),
		StrokeCount:        uint16Ptr(40),
		StrokeRateSPM:      uint8Ptr(30),
		PowerWatts:         int16Ptr(27),
	})
	if first.DistanceMeters != 240 || first.StrokeCount != 40 || first.ElapsedSeconds != 99 {
		t.Fatalf("unexpected initial snapshot: %+v", first)
	}

	second := tracker.Apply(time.Unix(110, 0), ftms.RowerUpdate{
		ElapsedTimeSeconds: uint16Ptr(1),
		DistanceMeters:     uint32Ptr(6),
		StrokeCount:        uint16Ptr(1),
		StrokeRateSPM:      uint8Ptr(24),
		PowerWatts:         int16Ptr(23),
	})

	if second.ElapsedSeconds != 1 {
		t.Fatalf("elapsed = %d, want 1", second.ElapsedSeconds)
	}
	if !second.HasDistance || second.DistanceMeters != 6 {
		t.Fatalf("distance = %d (has=%t), want 6", second.DistanceMeters, second.HasDistance)
	}
	if !second.HasStrokeCount || second.StrokeCount != 1 {
		t.Fatalf("stroke_count = %d (has=%t), want 1", second.StrokeCount, second.HasStrokeCount)
	}
	if second.State != StateInUse {
		t.Fatalf("state = %d, want %d", second.State, StateInUse)
	}
}

func TestTrackerResetsCountersWhenDistanceDrops(t *testing.T) {
	tracker := NewTracker(nil)

	tracker.Apply(time.Unix(200, 0), ftms.RowerUpdate{
		DistanceMeters: uint32Ptr(240),
		StrokeCount:    uint16Ptr(40),
		StrokeRateSPM:  uint8Ptr(30),
		PowerWatts:     int16Ptr(27),
	})

	next := tracker.Apply(time.Unix(205, 0), ftms.RowerUpdate{
		DistanceMeters: uint32Ptr(12),
		StrokeCount:    uint16Ptr(2),
		StrokeRateSPM:  uint8Ptr(28),
		PowerWatts:     int16Ptr(25),
	})

	if !next.HasDistance || next.DistanceMeters != 12 {
		t.Fatalf("distance = %d (has=%t), want 12", next.DistanceMeters, next.HasDistance)
	}
	if !next.HasStrokeCount || next.StrokeCount != 2 {
		t.Fatalf("stroke_count = %d (has=%t), want 2", next.StrokeCount, next.HasStrokeCount)
	}
}

func uint8Ptr(value uint8) *uint8 {
	return &value
}

func uint16Ptr(value uint16) *uint16 {
	return &value
}

func uint32Ptr(value uint32) *uint32 {
	return &value
}

func int16Ptr(value int16) *int16 {
	return &value
}
