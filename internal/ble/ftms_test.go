package ble

import (
	"testing"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/ftms"
)

func TestShouldIgnoreHeartbeatError(t *testing.T) {
	now := time.Unix(100, 0)

	if shouldIgnoreHeartbeatError(time.Time{}, now) {
		t.Fatalf("expected zero lastPacketAt to require reconnect")
	}
	if !shouldIgnoreHeartbeatError(now.Add(-heartbeatGraceWindow+time.Second), now) {
		t.Fatalf("expected recent rower packet to keep stream alive")
	}
	if shouldIgnoreHeartbeatError(now.Add(-heartbeatGraceWindow-time.Second), now) {
		t.Fatalf("expected stale rower packet to trigger reconnect")
	}
}

func TestRowerUpdateHasUsableMetrics(t *testing.T) {
	elapsed := uint16(66)
	zeroStrokeRate := uint8(0)
	zeroStrokeCount := uint16(0)
	zeroDistance := uint32(0)
	zeroPower := int16(0)
	zeroCalories := uint16(0)
	if rowerUpdateHasUsableMetrics(ftms.RowerUpdate{
		StrokeRateSPM:      &zeroStrokeRate,
		StrokeCount:        &zeroStrokeCount,
		DistanceMeters:     &zeroDistance,
		PowerWatts:         &zeroPower,
		TotalCalories:      &zeroCalories,
		ElapsedTimeSeconds: &elapsed,
	}) {
		t.Fatalf("expected idle packet to stay idle even if elapsed time advances")
	}

	distance := uint32(6)
	if !rowerUpdateHasUsableMetrics(ftms.RowerUpdate{DistanceMeters: &distance}) {
		t.Fatalf("expected non-zero distance to count as usable metrics")
	}

	strokes := uint16(1)
	if !rowerUpdateHasUsableMetrics(ftms.RowerUpdate{StrokeCount: &strokes}) {
		t.Fatalf("expected non-zero stroke count to count as usable metrics")
	}

	power := int16(25)
	if !rowerUpdateHasUsableMetrics(ftms.RowerUpdate{PowerWatts: &power}) {
		t.Fatalf("expected non-zero power to count as usable metrics")
	}
}
