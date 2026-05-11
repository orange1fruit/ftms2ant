# FTMS2ANT

Russian version: [README_RU.md](README_RU.md)

FTMS2ANT is a Go CLI that bridges a BLE FTMS rower to Garmin as `ANT+ fitness_equipment`.
The primary live target is Raspberry Pi 5 on Linux/arm64. The repository also supports replay
and dry-run development workflows on macOS.

## Highlights

- Idiomatic Go CLI layout: `cmd/` entrypoints with implementation kept in `internal/`
- Deterministic replay mode backed by the repository fixture at `testdata/ftms-replay.log`
- `dry-run` mode that validates the bridge without a real ANT+ network key
- Kubernetes deployment for RPi5 and a local RPi foreground-run example
- CI, linting, vulnerability checks, and secret scanning

## Supported Targets

- Live bridge: Raspberry Pi 5, Linux/arm64, BLE via BlueZ, ANT USB stick via Kubernetes device plugin or a stable `/dev/serial/by-id/...` path
- Development replay: macOS and Linux
- Public Go library API: not provided; `internal/*` is intentionally private to the application

## Install

Build from source:

```bash
go build ./cmd/ftms2ant
```

Install into `GOBIN`:

```bash
go install github.com/orange1fruit/ftms2ant/cmd/ftms2ant@latest
```

Print the embedded build metadata:

```bash
ftms2ant version
```

## Quick Start

Generate a sample config:

```bash
ftms2ant sample-config > config.yaml
```

Replay the canonical repository fixture:

```bash
ftms2ant replay --input testdata/ftms-replay.log
```

Replay with original timing:

```bash
ftms2ant replay --input testdata/ftms-replay.log --realtime
```

Run against a live device:

```bash
ftms2ant run --config ./config.yaml
```

## Configuration

- Example file: `deploy/config/ftms2ant.example.yaml`
- Default container config path: `/etc/ftms2ant/config.yaml`
- `ant.mode` supports `dry-run` and `antplus`
- `ant.network_key_file` is required only in `antplus` mode
- `service.report_dir` controls where dry-run workout reports and BLE trace artifacts are written

## Commands

- `ftms2ant run`: connect to a live FTMS rower and broadcast ANT+ pages
- `ftms2ant replay`: replay a captured FTMS log into the normal pipeline
- `ftms2ant sample-config`: print a complete sample YAML configuration
- `ftms2ant version`: print build version, commit, and build timestamp

## Quality Gates

Bootstrap the local toolchain used by CI:

```bash
make bootstrap-tools
```

Run the fast local gate:

```bash
make verify-fast
```

Run the full local gate:

```bash
make verify
```

Build release artifacts:

```bash
make release-artifacts VERSION=1.0.0
```

## Stability Policy

FTMS2ANT is published as a CLI application. The intended public surface is:

- the documented CLI commands and flags
- the YAML configuration schema
- the release artifacts for supported targets

Everything under `internal/` remains private implementation detail and may change without notice.

## Deployment

The repository includes:

- sample config: `deploy/config/ftms2ant.example.yaml`
- Kubernetes manifests: `k8s/`
- deploy target metadata: `deploy/targets.yaml`
- architecture notes: `docs/architecture.md`

Supported deployment paths:

- Kubernetes on RPi5: [docs/deploy-kubernetes.md](docs/deploy-kubernetes.md)
- Local RPi foreground run: [docs/deploy-rpi-local.md](docs/deploy-rpi-local.md)

Build and publish the RPi5 image:

```bash
make image-build IMAGE_TAG=latest
make image-push IMAGE_TAG=latest
```

Deploy to Kubernetes:

```bash
./.ci/deploy.sh check --target rpi5 ftms2ant-live
./.ci/deploy.sh apply --target rpi5 ftms2ant-live
./.ci/deploy.sh verify --target rpi5 ftms2ant-live
```

The Kubernetes deployment uses an app-owned device plugin for the ANT stick and mounts host BlueZ
D-Bus for BLE. Runtime config, ANT+ key, and host backups stay under ignored `deploy/local/`.

If migrating from the old host service, stop it before the first Kubernetes apply and clean it up
only after the Pod is verified:

```bash
./.ci/deploy.sh stop-host --target rpi5 ftms2ant-live
./.ci/deploy.sh backup-host --target rpi5 ftms2ant-live
CONFIRM_CLEANUP=delete-ftms2ant-host-deploy ./.ci/deploy.sh cleanup-host --target rpi5 ftms2ant-live
```

## Security And License

- Security policy: `SECURITY.md`
- Contribution guide: `CONTRIBUTING.md`
- Code of conduct: `CODE_OF_CONDUCT.md`
- License: Apache-2.0
