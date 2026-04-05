package ftms

import (
	"encoding/binary"
	"fmt"
)

const (
	FlagAverageStrokeRate = 0x0002
	FlagDistance          = 0x0004
	FlagInstantPace       = 0x0008
	FlagAveragePace       = 0x0010
	FlagInstantPower      = 0x0020
	FlagAveragePower      = 0x0040
	FlagResistanceLevel   = 0x0080
	FlagEnergy            = 0x0100
	FlagHeartRate         = 0x0200
	FlagMet               = 0x0400
	FlagElapsedTime       = 0x0800
	FlagRemainingTime     = 0x1000
)

type RowerUpdate struct {
	Flags                     uint16
	StrokeRateSPM             *uint8
	StrokeCount               *uint16
	AverageStrokeRateSPM      *uint8
	DistanceMeters            *uint32
	PaceSecondsPer500m        *uint16
	AveragePaceSecondsPer500m *uint16
	PowerWatts                *int16
	AveragePowerWatts         *int16
	ResistanceLevel           *int16
	TotalCalories             *uint16
	EnergyPerHour             *uint16
	EnergyPerMinute           *uint8
	HeartRateBPM              *uint8
	MetabolicEquivalent       *uint8
	ElapsedTimeSeconds        *uint16
	RemainingTimeSeconds      *uint16
}

type Packet struct {
	TimestampMicros int64
	Raw             []byte
	Update          RowerUpdate
}

func ParseRowerData(value []byte) (RowerUpdate, error) {
	if len(value) < 5 {
		return RowerUpdate{}, fmt.Errorf("rower packet too short: %d", len(value))
	}

	flags := binary.LittleEndian.Uint16(value[:2])
	offset := 2
	update := RowerUpdate{Flags: flags}

	strokeRate := value[offset]
	update.StrokeRateSPM = &strokeRate
	offset++

	strokeCount := binary.LittleEndian.Uint16(value[offset : offset+2])
	update.StrokeCount = &strokeCount
	offset += 2

	var err error
	if flags&FlagAverageStrokeRate != 0 {
		update.AverageStrokeRateSPM, offset, err = decodeUint8(value, offset, false)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagDistance != 0 {
		update.DistanceMeters, offset, err = decodeUint24(value, offset)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagInstantPace != 0 {
		update.PaceSecondsPer500m, offset, err = decodeUint16(value, offset, 0xFFFF)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagAveragePace != 0 {
		update.AveragePaceSecondsPer500m, offset, err = decodeUint16(value, offset, 0xFFFF)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagInstantPower != 0 {
		update.PowerWatts, offset, err = decodeInt16(value, offset, -0x8000)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagAveragePower != 0 {
		update.AveragePowerWatts, offset, err = decodeInt16(value, offset, -0x8000)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagResistanceLevel != 0 {
		update.ResistanceLevel, offset, err = decodeInt16(value, offset, -0x8000)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagEnergy != 0 {
		update.TotalCalories, offset, err = decodeUint16(value, offset, 0xFFFF)
		if err != nil {
			return RowerUpdate{}, err
		}
		update.EnergyPerHour, offset, err = decodeUint16(value, offset, 0xFFFF)
		if err != nil {
			return RowerUpdate{}, err
		}
		update.EnergyPerMinute, offset, err = decodeUint8(value, offset, true)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagHeartRate != 0 {
		update.HeartRateBPM, offset, err = decodeUint8(value, offset, true)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagMet != 0 {
		update.MetabolicEquivalent, offset, err = decodeUint8(value, offset, true)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagElapsedTime != 0 {
		update.ElapsedTimeSeconds, offset, err = decodeUint16(value, offset, 0xFFFF)
		if err != nil {
			return RowerUpdate{}, err
		}
	}
	if flags&FlagRemainingTime != 0 {
		update.RemainingTimeSeconds, _, err = decodeUint16(value, offset, 0xFFFF)
		if err != nil {
			return RowerUpdate{}, err
		}
	}

	return update, nil
}

func decodeUint8(buf []byte, offset int, zeroIsInvalid bool) (*uint8, int, error) {
	if len(buf) < offset+1 {
		return nil, offset, fmt.Errorf("rower packet truncated at %d", offset)
	}
	value := buf[offset]
	if value == 0xFF || (zeroIsInvalid && value == 0) {
		return nil, offset + 1, nil
	}
	return &value, offset + 1, nil
}

func decodeUint16(buf []byte, offset int, invalid uint16) (*uint16, int, error) {
	if len(buf) < offset+2 {
		return nil, offset, fmt.Errorf("rower packet truncated at %d", offset)
	}
	value := binary.LittleEndian.Uint16(buf[offset : offset+2])
	if value == invalid {
		return nil, offset + 2, nil
	}
	return &value, offset + 2, nil
}

func decodeInt16(buf []byte, offset int, invalid int16) (*int16, int, error) {
	if len(buf) < offset+2 {
		return nil, offset, fmt.Errorf("rower packet truncated at %d", offset)
	}
	value := int16(binary.LittleEndian.Uint16(buf[offset : offset+2]))
	if value == invalid {
		return nil, offset + 2, nil
	}
	return &value, offset + 2, nil
}

func decodeUint24(buf []byte, offset int) (*uint32, int, error) {
	if len(buf) < offset+3 {
		return nil, offset, fmt.Errorf("rower packet truncated at %d", offset)
	}
	value := uint32(buf[offset]) | uint32(buf[offset+1])<<8 | uint32(buf[offset+2])<<16
	return &value, offset + 3, nil
}
