package ftms

import (
	"testing"
)

func TestLoadPacketsFromLog(t *testing.T) {
	packets, err := LoadPacketsFromLog("../../testdata/ftms-replay.log")
	if err != nil {
		t.Fatalf("LoadPacketsFromLog: %v", err)
	}
	if len(packets) != 45 {
		t.Fatalf("len(packets) = %d, want 45", len(packets))
	}
	if packets[0].TimestampMicros >= packets[len(packets)-1].TimestampMicros {
		t.Fatalf("packet timestamps are not ascending")
	}
	first := packets[0].Update
	if first.StrokeRateSPM == nil || *first.StrokeRateSPM != 28 {
		t.Fatalf("first stroke rate = %v, want 28", valueOrNil(first.StrokeRateSPM))
	}
	last := packets[len(packets)-1].Update
	if last.ElapsedTimeSeconds == nil || *last.ElapsedTimeSeconds != 44 {
		t.Fatalf("last elapsed = %v, want 44", valueOrNil(last.ElapsedTimeSeconds))
	}
}
