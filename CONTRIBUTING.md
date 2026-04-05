# Contributing

Russian version: [CONTRIBUTING_RU.md](CONTRIBUTING_RU.md)

FTMS2ANT is maintained as a CLI-first Go project. Please keep changes aligned with that shape:

- `cmd/` contains entrypoints
- `internal/` contains application implementation details
- `testdata/` contains deterministic fixtures that are safe to publish
- the public surface is the CLI, config schema, and release artifacts, not a reusable Go SDK

## Toolchain

- Go: use the version declared in `go.mod`
- Local quality tools: install with `make bootstrap-tools`

```bash
make bootstrap-tools
```

By default tools are installed under `.tools/bin`, which keeps the repository reproducible without
depending on globally installed binaries.

## Local Checks

Before committing:

```bash
make verify-fast
```

Before opening a PR:

```bash
make verify
```

Before preparing a release:

```bash
make verify-release VERSION=1.0.0
```

## Development Notes

- Keep exported identifiers to the minimum required for cross-package use inside the application.
- Do not move code out of `internal/` unless there is a deliberate decision to support a public Go API.
- Prefer deterministic fixtures in `testdata/` over ad hoc local captures.
- Do not commit one-off research artifacts, local IDE output, or patch dumps.
- Update `README.md`, `CHANGELOG.md`, and user-facing config examples when the CLI or config surface changes.

## Release Checklist

`make verify-release` is necessary but not sufficient. Before publishing a release:

1. Confirm `ftms2ant version` reports the expected version and commit metadata.
2. Verify a stable `dry-run` replay using `testdata/ftms-replay.log`.
3. Verify a stable `dry-run` BLE session on macOS.
4. Verify a stable live session on Raspberry Pi 5.
5. Verify `antplus` mode on Raspberry Pi 5 with Garmin and confirm rowing metrics update live.

## Changelog And Compatibility

FTMS2ANT follows SemVer for tagged releases. Within a stable major version, changes to the
documented CLI flags and YAML config keys should be treated as compatibility-sensitive and called
out in `CHANGELOG.md`.
