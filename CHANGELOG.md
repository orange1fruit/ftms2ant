# Changelog

Russian version: [CHANGELOG_RU.md](CHANGELOG_RU.md)

All notable changes to this project will be documented in this file.

The format is based on Keep a Changelog, and FTMS2ANT follows SemVer for tagged releases.

## [Unreleased]

## [0.0.1] - 2026-04-05

### Added

- Initial public release of `ftms2ant`
- Go CLI for bridging a BLE FTMS rower to Garmin as `ANT+ fitness_equipment`
- Live Raspberry Pi 5 deployment target with systemd service assets and sample configuration
- Replay mode backed by the repository fixture at `testdata/ftms-replay.log`
- Embedded build metadata and a `ftms2ant version` command
- Release artifacts for `darwin/arm64` and `linux/arm64`
- Strict YAML config validation, safer transport shutdown, and BLE disconnect safeguards
- Normal CLI error handling in `ftmsscan`
- English and Russian public documentation
- Community health files, issue templates, and contributor workflow documentation
