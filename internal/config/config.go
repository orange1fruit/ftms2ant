package config

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/orange1fruit/ftms2ant/internal/logx"
)

type Config struct {
	BLE     BLEConfig     `yaml:"ble"`
	FTMS    FTMSConfig    `yaml:"ftms"`
	ANT     ANTConfig     `yaml:"ant"`
	Service ServiceConfig `yaml:"service"`
}

type BLEConfig struct {
	Adapter       string   `yaml:"adapter"`
	DeviceAddress string   `yaml:"device_address"`
	NamePrefixes  []string `yaml:"name_prefixes"`
}

type FTMSConfig struct {
	AutoStartOnIdle bool `yaml:"auto_start_on_idle"`
}

type ANTConfig struct {
	SerialPath       string `yaml:"serial_path"`
	BaudRate         int    `yaml:"baud_rate"`
	Mode             string `yaml:"mode"`
	NetworkKeyFile   string `yaml:"network_key_file"`
	DeviceNumber     uint16 `yaml:"device_number"`
	TransmissionType uint8  `yaml:"transmission_type"`
	ManufacturerID   uint16 `yaml:"manufacturer_id"`
	ProductID        uint16 `yaml:"product_id"`
	HardwareVersion  uint8  `yaml:"hardware_version"`
	SoftwareVersion  uint8  `yaml:"software_version"`
}

type ServiceConfig struct {
	LogLevel  string `yaml:"log_level"`
	ReportDir string `yaml:"report_dir"`
}

func Default() Config {
	return Config{
		BLE: BLEConfig{
			Adapter:      "hci0",
			NamePrefixes: []string{"FS-", "FitShow", "QW", "ROW"},
		},
		FTMS: FTMSConfig{
			AutoStartOnIdle: true,
		},
		ANT: ANTConfig{
			SerialPath:       "/dev/ttyUSB0",
			BaudRate:         115200,
			Mode:             "dry-run",
			DeviceNumber:     45001,
			TransmissionType: 0x05,
			ManufacturerID:   255,
			ProductID:        1,
			HardwareVersion:  1,
			SoftwareVersion:  1,
		},
		Service: ServiceConfig{
			LogLevel:  "info",
			ReportDir: "reports",
		},
	}
}

func LoadFile(path string) (Config, error) {
	cfg := Default()

	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}

	cfg.Normalize(filepath.Dir(path))
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) Normalize(baseDir string) {
	def := Default()

	if c.BLE.Adapter == "" {
		c.BLE.Adapter = def.BLE.Adapter
	}
	if len(c.BLE.NamePrefixes) == 0 {
		c.BLE.NamePrefixes = def.BLE.NamePrefixes
	}
	if c.ANT.SerialPath == "" {
		c.ANT.SerialPath = def.ANT.SerialPath
	}
	if c.ANT.BaudRate == 0 {
		c.ANT.BaudRate = def.ANT.BaudRate
	}
	if c.ANT.Mode == "" {
		c.ANT.Mode = def.ANT.Mode
	}
	c.ANT.Mode = strings.ToLower(strings.TrimSpace(c.ANT.Mode))
	if c.ANT.DeviceNumber == 0 {
		c.ANT.DeviceNumber = def.ANT.DeviceNumber
	}
	if c.ANT.TransmissionType == 0 {
		c.ANT.TransmissionType = def.ANT.TransmissionType
	}
	if c.ANT.ManufacturerID == 0 {
		c.ANT.ManufacturerID = def.ANT.ManufacturerID
	}
	if c.ANT.ProductID == 0 {
		c.ANT.ProductID = def.ANT.ProductID
	}
	if c.ANT.HardwareVersion == 0 {
		c.ANT.HardwareVersion = def.ANT.HardwareVersion
	}
	if c.ANT.SoftwareVersion == 0 {
		c.ANT.SoftwareVersion = def.ANT.SoftwareVersion
	}
	if c.Service.LogLevel == "" {
		c.Service.LogLevel = def.Service.LogLevel
	}
	if c.Service.ReportDir == "" {
		c.Service.ReportDir = def.Service.ReportDir
	}

	if c.ANT.NetworkKeyFile != "" && !filepath.IsAbs(c.ANT.NetworkKeyFile) && baseDir != "" {
		c.ANT.NetworkKeyFile = filepath.Join(baseDir, c.ANT.NetworkKeyFile)
	}
	if c.BLE.DeviceAddress != "" {
		if canonical, err := canonicalMAC(c.BLE.DeviceAddress); err == nil {
			c.BLE.DeviceAddress = canonical
		}
	}
}

func (c Config) Validate() error {
	switch c.ANT.Mode {
	case "dry-run", "antplus":
	default:
		return fmt.Errorf("ant.mode must be dry-run or antplus, got %q", c.ANT.Mode)
	}

	if c.ANT.Mode == "antplus" && c.ANT.NetworkKeyFile == "" {
		return fmt.Errorf("ant.network_key_file is required in antplus mode")
	}
	if c.BLE.DeviceAddress != "" {
		if _, err := canonicalMAC(c.BLE.DeviceAddress); err != nil {
			return fmt.Errorf("ble.device_address must be a MAC address, got %q: %w", c.BLE.DeviceAddress, err)
		}
	}
	if _, err := logx.ParseLevel(c.Service.LogLevel); err != nil {
		return err
	}
	return nil
}

func canonicalMAC(value string) (string, error) {
	hw, err := net.ParseMAC(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	if len(hw) != 6 {
		return "", fmt.Errorf("expected 6-byte MAC address, got %d bytes", len(hw))
	}
	return hw.String(), nil
}

func SampleYAML() string {
	cfg := Default()
	return fmt.Sprintf(`# FTMS2ANT sample config
ble:
  adapter: %q
  device_address: ""
  name_prefixes:
    - %q
    - %q
    - %q
    - %q

ftms:
  auto_start_on_idle: %t

ant:
  serial_path: %q
  baud_rate: %d
  mode: %q
  network_key_file: "/etc/ftms2ant/antplus-network.key"
  device_number: %d
  transmission_type: 0x%02X
  manufacturer_id: %d
  product_id: %d
  hardware_version: %d
  software_version: %d

service:
  log_level: %q
  report_dir: %q
`,
		cfg.BLE.Adapter,
		cfg.BLE.NamePrefixes[0],
		cfg.BLE.NamePrefixes[1],
		cfg.BLE.NamePrefixes[2],
		cfg.BLE.NamePrefixes[3],
		cfg.FTMS.AutoStartOnIdle,
		cfg.ANT.SerialPath,
		cfg.ANT.BaudRate,
		cfg.ANT.Mode,
		cfg.ANT.DeviceNumber,
		cfg.ANT.TransmissionType,
		cfg.ANT.ManufacturerID,
		cfg.ANT.ProductID,
		cfg.ANT.HardwareVersion,
		cfg.ANT.SoftwareVersion,
		cfg.Service.LogLevel,
		cfg.Service.ReportDir,
	)
}
