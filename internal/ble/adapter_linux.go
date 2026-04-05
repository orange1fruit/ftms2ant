//go:build linux

package ble

import "tinygo.org/x/bluetooth"

func newAdapter(id string) (*bluetooth.Adapter, error) {
	return bluetooth.NewAdapter(id), nil
}
