package ant

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/orange1fruit/ftms2ant/internal/metrics"
)

func TestSchedulerInjectsCommonPages(t *testing.T) {
	scheduler := NewScheduler()
	scheduler.startup = nil
	snapshot := metrics.Snapshot{
		Timestamp:      time.Unix(0, 0),
		State:          metrics.StateReady,
		DistanceMeters: 123,
		HasDistance:    true,
	}
	info := DeviceInfo{
		DeviceNumber:    45001,
		ManufacturerID:  255,
		ProductID:       1,
		HardwareVersion: 1,
		SoftwareVersion: 1,
	}

	var saw80, saw81 bool
	for i := 0; i < 132; i++ {
		page := scheduler.Next(snapshot, info)
		if page[0] == pageManufacturerInfo {
			saw80 = true
		}
		if page[0] == pageProductInfo {
			saw81 = true
		}
	}
	if !saw80 || !saw81 {
		t.Fatalf("expected scheduler to inject pages 80 and 81, got 80=%t 81=%t", saw80, saw81)
	}
}

func TestSchedulerStartsWithIdentityPages(t *testing.T) {
	scheduler := NewScheduler()
	snapshot := metrics.Snapshot{State: metrics.StateReady}

	got := []byte{
		scheduler.Next(snapshot, DeviceInfo{})[0],
		scheduler.Next(snapshot, DeviceInfo{})[0],
		scheduler.Next(snapshot, DeviceInfo{})[0],
		scheduler.Next(snapshot, DeviceInfo{})[0],
	}
	want := []byte{
		pageManufacturerInfo,
		pageManufacturerInfo,
		pageProductInfo,
		pageProductInfo,
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("startup page %d = %d, want %d", i, got[i], want[i])
		}
	}
}

func TestSchedulerUsesConsecutiveCommonPagePairs(t *testing.T) {
	scheduler := NewScheduler()
	scheduler.startup = nil
	snapshot := metrics.Snapshot{State: metrics.StateReady}

	var got [132]byte
	for i := range got {
		got[i] = scheduler.Next(snapshot, DeviceInfo{})[0]
	}

	if got[64] != pageManufacturerInfo || got[65] != pageManufacturerInfo {
		t.Fatalf("manufacturer pair = %d,%d, want %d,%d", got[64], got[65], pageManufacturerInfo, pageManufacturerInfo)
	}
	if got[130] != pageProductInfo || got[131] != pageProductInfo {
		t.Fatalf("product pair = %d,%d, want %d,%d", got[130], got[131], pageProductInfo, pageProductInfo)
	}
}

func TestSchedulerHonorsQueuedPage(t *testing.T) {
	scheduler := NewScheduler()
	scheduler.QueuePage(pageProductInfo)

	page := scheduler.Next(metrics.Snapshot{State: metrics.StateReady}, DeviceInfo{})
	if page[0] != pageProductInfo {
		t.Fatalf("first page = %d, want %d", page[0], pageProductInfo)
	}
}

func TestEncodeSpecificRowerDataUsesSpecLayout(t *testing.T) {
	snapshot := metrics.Snapshot{
		Connected:      true,
		State:          metrics.StateInUse,
		StrokeCount:    513,
		HasStrokeCount: true,
		StrokeRateSPM:  28,
		HasStrokeRate:  true,
		PowerWatts:     123,
		HasPower:       true,
	}

	page := EncodePage(pageSpecificRowerData, snapshot, DeviceInfo{})
	if page[0] != pageSpecificRowerData {
		t.Fatalf("page[0] = %d, want %d", page[0], pageSpecificRowerData)
	}
	if page[1] != 0xFF || page[2] != 0xFF {
		t.Fatalf("reserved bytes = % X, want FF FF", page[1:3])
	}
	if page[3] != 1 {
		t.Fatalf("stroke count byte = %d, want 1", page[3])
	}
	if page[4] != 28 {
		t.Fatalf("stroke rate byte = %d, want 28", page[4])
	}
	if got := binary.LittleEndian.Uint16(page[5:7]); got != 123 {
		t.Fatalf("power = %d, want 123", got)
	}
	if want := buildStateField(metrics.StateInUse, 0x01); page[7] != want {
		t.Fatalf("state/capability byte = 0x%02X, want 0x%02X", page[7], want)
	}
}

func TestEncodePageClearsWorkoutMetricsWhenDisconnected(t *testing.T) {
	snapshot := metrics.Snapshot{
		State:             metrics.StateInUse,
		ElapsedSeconds:    42,
		DistanceMeters:    321,
		HasDistance:       true,
		StrokeRateSPM:     29,
		HasStrokeRate:     true,
		StrokeCount:       88,
		HasStrokeCount:    true,
		PaceSecondsPer500: 124,
		HasPace:           true,
		PowerWatts:        177,
		HasPower:          true,
		HeartRateBPM:      156,
		HasHeartRate:      true,
	}

	general := EncodePage(pageGeneralFEData, snapshot, DeviceInfo{})
	if general[2] != 0 {
		t.Fatalf("elapsed byte = %d, want 0", general[2])
	}
	if general[3] != 0 {
		t.Fatalf("distance byte = %d, want 0", general[3])
	}
	if got := binary.LittleEndian.Uint16(general[4:6]); got != 0xFFFF {
		t.Fatalf("speed = 0x%04X, want 0xFFFF", got)
	}
	if general[6] != 0xFF {
		t.Fatalf("heart rate byte = 0x%02X, want 0xFF", general[6])
	}
	if want := buildStateField(metrics.StateReady, capabilityDistance); general[7] != want {
		t.Fatalf("state/capability byte = 0x%02X, want 0x%02X", general[7], want)
	}

	rower := EncodePage(pageSpecificRowerData, snapshot, DeviceInfo{})
	if rower[3] != 0xFF {
		t.Fatalf("stroke count byte = 0x%02X, want 0xFF", rower[3])
	}
	if rower[4] != 0xFF {
		t.Fatalf("stroke rate byte = 0x%02X, want 0xFF", rower[4])
	}
	if got := binary.LittleEndian.Uint16(rower[5:7]); got != 0xFFFF {
		t.Fatalf("power = 0x%04X, want 0xFFFF", got)
	}
	if want := buildStateField(metrics.StateReady, 0x00); rower[7] != want {
		t.Fatalf("state/capability byte = 0x%02X, want 0x%02X", rower[7], want)
	}
}

func TestEncodeFECapabilitiesUsesSpecLayout(t *testing.T) {
	page := EncodePage(pageFECapabilities, metrics.Snapshot{}, DeviceInfo{})

	if page[0] != pageFECapabilities {
		t.Fatalf("page[0] = %d, want %d", page[0], pageFECapabilities)
	}
	if page[1] != 0xFF || page[2] != 0xFF || page[3] != 0xFF || page[4] != 0xFF {
		t.Fatalf("reserved bytes = % X, want FF FF FF FF", page[1:5])
	}
	if got := binary.LittleEndian.Uint16(page[5:7]); got != 0xFFFF {
		t.Fatalf("max resistance = 0x%04X, want 0xFFFF", got)
	}
	if page[7] != 0x00 {
		t.Fatalf("capabilities = 0x%02X, want 0x00", page[7])
	}
}

func TestEncodeCommandStatusUsesUninitializedDefaults(t *testing.T) {
	page := EncodePage(pageCommandStatus, metrics.Snapshot{}, DeviceInfo{})

	if page[0] != pageCommandStatus {
		t.Fatalf("page[0] = %d, want %d", page[0], pageCommandStatus)
	}
	for i := 1; i < len(page); i++ {
		if page[i] != 0xFF {
			t.Fatalf("page[%d] = 0x%02X, want 0xFF", i, page[i])
		}
	}
}

func TestSchedulerAcceptsCommandStatusRequests(t *testing.T) {
	scheduler := NewScheduler()

	if !scheduler.QueuePage(pageCommandStatus) {
		t.Fatal("expected command status page request to be accepted")
	}

	page := scheduler.Next(metrics.Snapshot{State: metrics.StateReady}, DeviceInfo{})
	if page[0] != pageCommandStatus {
		t.Fatalf("first page = %d, want %d", page[0], pageCommandStatus)
	}
}

func TestParsePageRequest(t *testing.T) {
	msg := Message{
		ID: msgAcknowledgedData,
		Data: []byte{
			defaultChannelNumber,
			pageRequestData,
			0xFF,
			0xFF,
			0xFF,
			0xFF,
			0x82,
			pageFECapabilities,
			0x01,
		},
	}

	request, ok := ParsePageRequest(msg)
	if !ok {
		t.Fatal("expected page request to parse")
	}
	if request.Page != pageFECapabilities {
		t.Fatalf("request page = %d, want %d", request.Page, pageFECapabilities)
	}
	if request.ResponseCount != 2 {
		t.Fatalf("response count = %d, want 2", request.ResponseCount)
	}
	if !request.AckRequested {
		t.Fatal("expected ack requested to be true")
	}
}
