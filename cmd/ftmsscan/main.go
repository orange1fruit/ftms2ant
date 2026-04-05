package main

import (
	"fmt"

	"tinygo.org/x/bluetooth"
)

var (
	adapter         = bluetooth.DefaultAdapter
	ftmsServiceUUID = bluetooth.New16BitUUID(0x1826)
)

func main() {
	must("enable BLE stack", adapter.Enable())
	fmt.Println("scanning for FTMS...")
	must("start scan", adapter.Scan(func(_ *bluetooth.Adapter, result bluetooth.ScanResult) {
		if result.HasServiceUUID(ftmsServiceUUID) {
			fmt.Printf("FTMS device: %s rssi=%d name=%q\n", result.Address.String(), result.RSSI, result.LocalName())
		}
	}))
}

func must(action string, err error) {
	if err != nil {
		panic("failed to " + action + ": " + err.Error())
	}
}
