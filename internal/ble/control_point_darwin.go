//go:build darwin

package ble

import "tinygo.org/x/bluetooth"

func writeControlPoint(char *bluetooth.DeviceCharacteristic, payload []byte) error {
	_, err := char.Write(payload)
	return err
}

func controlPointWriteMode() string {
	return "with_response"
}
