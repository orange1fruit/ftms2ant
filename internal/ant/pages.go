package ant

import (
	"encoding/binary"

	"github.com/orange1fruit/ftms2ant/internal/metrics"
)

const (
	pageGeneralFEData     = 16
	pageGeneralSettings   = 17
	pageSpecificRowerData = 22
	pageFECapabilities    = 54
	pageCommandStatus     = 71
	pageManufacturerInfo  = 80
	pageProductInfo       = 81
	pageRequestData       = 70
	equipmentTypeRower    = 22
	capabilityDistance    = 0x04
)

type DeviceInfo struct {
	DeviceNumber    uint16
	ManufacturerID  uint16
	ProductID       uint16
	HardwareVersion uint8
	SoftwareVersion uint8
}

func EncodePage(page byte, snapshot metrics.Snapshot, info DeviceInfo) [8]byte {
	snapshot = snapshotForBroadcast(snapshot)
	switch page {
	case pageGeneralFEData:
		return encodeGeneralFEData(snapshot)
	case pageGeneralSettings:
		return encodeGeneralSettings(snapshot)
	case pageSpecificRowerData:
		return encodeSpecificRowerData(snapshot)
	case pageFECapabilities:
		return encodeFECapabilities()
	case pageCommandStatus:
		return encodeCommandStatus()
	case pageManufacturerInfo:
		return encodeManufacturerInfo(info)
	case pageProductInfo:
		return encodeProductInfo(info)
	default:
		return [8]byte{page, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}
	}
}

func snapshotForBroadcast(snapshot metrics.Snapshot) metrics.Snapshot {
	if snapshot.Connected {
		return snapshot
	}

	snapshot.State = metrics.StateReady
	snapshot.ElapsedSeconds = 0
	snapshot.DistanceMeters = 0
	snapshot.HasDistance = false
	snapshot.StrokeRateSPM = 0
	snapshot.HasStrokeRate = false
	snapshot.StrokeCount = 0
	snapshot.HasStrokeCount = false
	snapshot.PaceSecondsPer500 = 0
	snapshot.HasPace = false
	snapshot.PowerWatts = 0
	snapshot.HasPower = false
	snapshot.CaloriesKCal = 0
	snapshot.HasCalories = false
	snapshot.ResistanceLevel = 0
	snapshot.HasResistance = false
	snapshot.HeartRateBPM = 0
	snapshot.HasHeartRate = false
	return snapshot
}

func encodeGeneralFEData(snapshot metrics.Snapshot) [8]byte {
	page := [8]byte{pageGeneralFEData, equipmentTypeRower, 0xFF, 0, 0xFF, 0xFF, 0xFF, 0}
	page[2] = byte((uint32(snapshot.ElapsedSeconds) * 4) % 256)
	if snapshot.HasDistance {
		page[3] = byte(snapshot.DistanceMeters % 256)
	}

	if speed, ok := snapshot.InstantSpeedMillimetersPerSecond(); ok {
		binary.LittleEndian.PutUint16(page[4:6], speed)
	}
	if snapshot.HasHeartRate {
		page[6] = snapshot.HeartRateBPM
	}

	page[7] = buildStateField(snapshot.State, capabilityDistance)
	return page
}

func encodeGeneralSettings(snapshot metrics.Snapshot) [8]byte {
	page := [8]byte{pageGeneralSettings, 0xFF, 0xFF, 0xFF, 0xFF, 0x7F, 0xFF, 0}
	if cycleLength, ok := snapshot.CycleLengthCentimeters(); ok {
		page[3] = cycleLength
	}
	if resistance, ok := resistanceLevelField(snapshot); ok {
		page[6] = resistance
	}
	page[7] = buildStateField(snapshot.State, 0x00)
	return page
}

func encodeSpecificRowerData(snapshot metrics.Snapshot) [8]byte {
	page := [8]byte{pageSpecificRowerData, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0}
	capabilityNibble := uint8(0x00)
	if snapshot.HasStrokeCount {
		page[3] = byte(snapshot.StrokeCount % 256)
		capabilityNibble |= 0x01
	}
	if snapshot.HasStrokeRate {
		page[4] = snapshot.StrokeRateSPM
	}
	if snapshot.HasPower {
		power := snapshot.PowerWatts
		if power < 0 {
			power = 0
		}
		binary.LittleEndian.PutUint16(page[5:7], uint16(power))
	}
	page[7] = buildStateField(snapshot.State, capabilityNibble)
	return page
}

func encodeManufacturerInfo(info DeviceInfo) [8]byte {
	page := [8]byte{pageManufacturerInfo, 0xFF, info.HardwareVersion, 0, 0, 0, 0, 0xFF}
	binary.LittleEndian.PutUint16(page[3:5], info.ManufacturerID)
	binary.LittleEndian.PutUint16(page[5:7], info.ProductID)
	return page
}

func encodeProductInfo(info DeviceInfo) [8]byte {
	page := [8]byte{pageProductInfo, 0xFF, info.SoftwareVersion, 0, 0, 0, 0, 0xFF}
	serialNumber := uint32(info.DeviceNumber)
	binary.LittleEndian.PutUint32(page[3:7], serialNumber)
	return page
}

func encodeFECapabilities() [8]byte {
	return [8]byte{
		pageFECapabilities,
		0xFF,
		0xFF,
		0xFF,
		0xFF,
		0xFF,
		0xFF,
		0x00,
	}
}

func encodeCommandStatus() [8]byte {
	return [8]byte{
		pageCommandStatus,
		0xFF, // Last received command ID: uninitialized.
		0xFF, // Sequence number: uninitialized.
		0xFF, // Command status: uninitialized.
		0xFF,
		0xFF,
		0xFF,
		0xFF,
	}
}

func buildStateField(state uint8, capabilityNibble uint8) uint8 {
	return ((state & 0x0F) << 4) | (capabilityNibble & 0x0F)
}

func resistanceLevelField(snapshot metrics.Snapshot) (byte, bool) {
	if !snapshot.HasResistance {
		return 0, false
	}

	// FE page 17 encodes resistance as 0.5% steps in the range 1-200.
	level := snapshot.ResistanceLevel
	if level < 0 || level > 100 {
		return 0, false
	}

	return byte(level * 2), true
}
