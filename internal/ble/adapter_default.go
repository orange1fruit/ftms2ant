//go:build !linux

package ble

import (
	"fmt"

	"tinygo.org/x/bluetooth"
)

func newAdapter(id string) (*bluetooth.Adapter, error) {
	if id != "" && id != "hci0" {
		return nil, fmt.Errorf("custom BLE adapter %q is only supported on Linux builds", id)
	}
	return bluetooth.DefaultAdapter, nil
}
