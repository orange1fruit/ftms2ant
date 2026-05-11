# FTMS2ANT Architecture

Russian version: [architecture_RU.md](architecture_RU.md)

## Goal

FTMS2ANT is a headless bridge that connects to a rower over BLE FTMS, normalizes rowing metrics,
and transmits them as `ANT+ fitness_equipment` so Garmin can consume the session as indoor rowing
equipment.

The repository is intentionally shaped as an application, not as a reusable Go SDK.

## Runtime Flow

FTMS2ANT is split into a small number of internal layers:

1. `internal/ble`
   Scans for the FTMS service, connects to the selected device, discovers the required
   characteristics, subscribes to rower data, and triggers control-point startup only when needed.

2. `internal/ftms`
   Parses raw `2AD1` packets into a typed rowing update model and loads replay fixtures from
   `testdata/ftms-replay.log`.

3. `internal/metrics`
   Normalizes FTMS updates into a stable snapshot model used by the rest of the application.

4. `internal/ant`
   Encodes ANT messages, schedules the required fitness-equipment pages, and writes them to the ANT
   transport.

5. `internal/app`
   Wires the runtime together for both live mode and replay mode and produces dry-run reports.

## Public Surface

The intended public surface is:

- the `ftms2ant` CLI
- the YAML configuration schema
- release artifacts
- deployment assets in `deploy/` and `k8s/`

Everything under `internal/` is private implementation detail.

## Commands

- `ftms2ant run`
  Live mode for Raspberry Pi deployment
- `ftms2ant replay`
  Deterministic replay using a captured FTMS log
- `ftms2ant sample-config`
  Emits the full config template
- `ftms2ant version`
  Prints embedded build metadata

The repository also contains `cmd/ftmsscan`, a narrow development utility for scanning BLE FTMS
devices during diagnostics. It is not part of the stable end-user surface.

## Testing Strategy

- Unit tests validate FTMS parsing, metrics normalization, ANT encoding/scheduling, replay logic,
  and dry-run trace/report generation.
- The canonical replay fixture lives at `testdata/ftms-replay.log`.
- `make verify` runs formatting checks, tests, linting, and vulnerability scanning.
- `make verify-release` adds race tests, secret scanning, and release artifact generation.

## Deployment Defaults

- Live target: Raspberry Pi 5 on Linux/arm64
- BLE stack: BlueZ
- ANT transport in Kubernetes: app-owned device plugin exposes `ftms2ant.orangefruit.dev/ant-usb`
- ANT path in the application container: `/dev/ftms2ant-ant`
- Config path in the application container: `/etc/ftms2ant/config.yaml`
- Service model: Kubernetes Deployment plus device-plugin DaemonSet

The local RPi example runs the binary in the foreground and uses the host
`/dev/serial/by-id/...` ANT path directly. It does not install a systemd service.

## ANT+ Key Handling

`dry-run` mode works without an official ANT+ network key and is the recommended development path.
`antplus` mode requires `ant.network_key_file` to point to a valid key file.
