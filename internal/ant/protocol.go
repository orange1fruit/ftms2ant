package ant

import (
	"errors"
	"fmt"
)

const (
	syncByte = 0xA4

	msgResponseEvent    = 0x40
	msgAssignChannel    = 0x42
	msgChannelPeriod    = 0x43
	msgChannelRFFreq    = 0x45
	msgNetworkKey       = 0x46
	msgTransmitPower    = 0x47
	msgSystemReset      = 0x4A
	msgOpenChannel      = 0x4B
	msgBroadcastData    = 0x4E
	msgAcknowledgedData = 0x4F
	msgSetChannelID     = 0x51
	msgStartupMessage   = 0x6F

	channelTypeMasterTransmit  = 0x10
	deviceTypeFitnessEquipment = 0x11
	rfFrequencyAntPlus         = 57
	defaultChannelPeriod       = 8192
	defaultNetworkNumber       = 0
	defaultChannelNumber       = 0
	maxPayloadLength           = 249

	responseNoError = 0x00
	txPower0dBm     = 0x03

	eventRxSearchTimeout    = 0x01
	eventRxFail             = 0x02
	eventTx                 = 0x03
	eventTransferRxFailed   = 0x04
	eventTransferTxComplete = 0x05
	eventTransferTxFailed   = 0x06
	eventChannelClosed      = 0x07
	eventRxFailGoToSearch   = 0x08
)

type Message struct {
	ID   byte
	Data []byte
}

func EncodeMessage(id byte, data []byte) ([]byte, error) {
	if len(data) > maxPayloadLength {
		return nil, fmt.Errorf("ANT payload too large: %d", len(data))
	}

	frame := make([]byte, 0, len(data)+4)
	frame = append(frame, syncByte, byte(len(data)), id)
	frame = append(frame, data...)

	checksum := byte(0)
	for _, b := range frame {
		checksum ^= b
	}
	frame = append(frame, checksum)
	return frame, nil
}

func DecodeMessage(frame []byte) (Message, error) {
	if len(frame) < 4 {
		return Message{}, errors.New("ANT frame too short")
	}
	if frame[0] != syncByte {
		return Message{}, fmt.Errorf("invalid ANT sync byte: 0x%02X", frame[0])
	}
	length := int(frame[1])
	if len(frame) != length+4 {
		return Message{}, fmt.Errorf("invalid ANT frame length: header=%d actual=%d", length, len(frame))
	}

	checksum := byte(0)
	for _, b := range frame[:len(frame)-1] {
		checksum ^= b
	}
	if checksum != frame[len(frame)-1] {
		return Message{}, fmt.Errorf("invalid ANT checksum: want 0x%02X got 0x%02X", checksum, frame[len(frame)-1])
	}

	return Message{
		ID:   frame[2],
		Data: append([]byte(nil), frame[3:len(frame)-1]...),
	}, nil
}
