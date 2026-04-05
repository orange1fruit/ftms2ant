package ftms

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

var rowerPacketPattern = regexp.MustCompile(`^\[(\d{2}:\d{2}:\d{2}\.\d{4})\].*Updated Value of Characteristic 2AD1 to ([0-9A-F ]+)\.$`)

func LoadPacketsFromLog(path string) ([]Packet, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open replay log %s: %w", path, err)
	}
	defer func() {
		_ = file.Close()
	}()

	var packets []Packet
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		matches := rowerPacketPattern.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		ts, err := parseLogTimestamp(matches[1])
		if err != nil {
			return nil, fmt.Errorf("parse log timestamp %q: %w", matches[1], err)
		}
		rawHex := strings.ReplaceAll(matches[2], " ", "")
		raw, err := hex.DecodeString(rawHex)
		if err != nil {
			return nil, fmt.Errorf("decode FTMS hex %q: %w", rawHex, err)
		}
		update, err := ParseRowerData(raw)
		if err != nil {
			return nil, fmt.Errorf("parse FTMS payload %q: %w", rawHex, err)
		}

		packets = append(packets, Packet{
			TimestampMicros: ts.UnixMicro(),
			Raw:             bytes.Clone(raw),
			Update:          update,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan replay log %s: %w", path, err)
	}
	if len(packets) == 0 {
		return nil, fmt.Errorf("no FTMS rower packets found in %s", path)
	}
	return packets, nil
}

func parseLogTimestamp(value string) (time.Time, error) {
	parsed, err := time.Parse("15:04:05.0000", value)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(2000, 1, 1, parsed.Hour(), parsed.Minute(), parsed.Second(), parsed.Nanosecond(), time.UTC), nil
}
