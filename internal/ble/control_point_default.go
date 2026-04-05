//go:build !darwin

package ble

import "tinygo.org/x/bluetooth"

func writeControlPoint(char *bluetooth.DeviceCharacteristic, payload []byte) error {
	_, err := char.WriteWithoutResponse(payload)
	return err
}

func controlPointWriteMode() string {
	return "without_response"
}
