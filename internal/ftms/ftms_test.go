package ftms

import (
	"encoding/hex"
	"testing"
)

func TestParseRowerDataSample(t *testing.T) {
	raw, err := hex.DecodeString("2C0B1C01000600005C0119000500FFFFFF000000")
	if err != nil {
		t.Fatalf("decode hex: %v", err)
	}

	update, err := ParseRowerData(raw)
	if err != nil {
		t.Fatalf("ParseRowerData: %v", err)
	}

	if update.Flags != 0x0B2C {
		t.Fatalf("flags = 0x%X, want 0x0B2C", update.Flags)
	}
	if update.StrokeRateSPM == nil || *update.StrokeRateSPM != 28 {
		t.Fatalf("stroke rate = %v, want 28", valueOrNil(update.StrokeRateSPM))
	}
	if update.StrokeCount == nil || *update.StrokeCount != 1 {
		t.Fatalf("stroke count = %v, want 1", valueOrNil(update.StrokeCount))
	}
	if update.DistanceMeters == nil || *update.DistanceMeters != 6 {
		t.Fatalf("distance = %v, want 6", valueOrNil(update.DistanceMeters))
	}
	if update.PaceSecondsPer500m == nil || *update.PaceSecondsPer500m != 348 {
		t.Fatalf("pace = %v, want 348", valueOrNil(update.PaceSecondsPer500m))
	}
	if update.PowerWatts == nil || *update.PowerWatts != 25 {
		t.Fatalf("power = %v, want 25", valueOrNil(update.PowerWatts))
	}
	if update.TotalCalories == nil || *update.TotalCalories != 5 {
		t.Fatalf("calories = %v, want 5", valueOrNil(update.TotalCalories))
	}
	if update.EnergyPerHour != nil {
		t.Fatalf("energy per hour should decode invalid sentinel as nil, got %v", *update.EnergyPerHour)
	}
	if update.HeartRateBPM != nil {
		t.Fatalf("heart rate should decode 0 as nil, got %v", *update.HeartRateBPM)
	}
	if update.ElapsedTimeSeconds == nil || *update.ElapsedTimeSeconds != 0 {
		t.Fatalf("elapsed time = %v, want 0", valueOrNil(update.ElapsedTimeSeconds))
	}
}

func TestParseRowerDataTruncated(t *testing.T) {
	if _, err := ParseRowerData([]byte{0x2C, 0x0B, 0x00}); err == nil {
		t.Fatalf("expected error for truncated payload")
	}
}

func valueOrNil[T any](value *T) any {
	if value == nil {
		return nil
	}
	return *value
}
