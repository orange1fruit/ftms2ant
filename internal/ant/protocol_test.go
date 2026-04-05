package ant

import (
	"bytes"
	"testing"
)

func TestEncodeDecodeRoundTrip(t *testing.T) {
	encoded, err := EncodeMessage(msgBroadcastData, []byte{0x00, 0x10, 1, 2, 3, 4, 5, 6, 7})
	if err != nil {
		t.Fatalf("EncodeMessage: %v", err)
	}
	msg, err := DecodeMessage(encoded)
	if err != nil {
		t.Fatalf("DecodeMessage: %v", err)
	}
	if msg.ID != msgBroadcastData {
		t.Fatalf("msg.ID = 0x%02X, want 0x%02X", msg.ID, msgBroadcastData)
	}
	if !bytes.Equal(msg.Data, []byte{0x00, 0x10, 1, 2, 3, 4, 5, 6, 7}) {
		t.Fatalf("msg.Data = %x", msg.Data)
	}
}

func TestDecodeRejectsBadChecksum(t *testing.T) {
	frame := []byte{syncByte, 1, msgOpenChannel, 0x00, 0x00}
	if _, err := DecodeMessage(frame); err == nil {
		t.Fatalf("expected checksum error")
	}
}
