# Contributing

English version: [CONTRIBUTING.md](CONTRIBUTING.md)

FTMS2ANT поддерживается как CLI-first Go проект. Старайся сохранять именно такую форму репозитория:

- `cmd/` содержит entrypoint'ы
- `internal/` содержит детали реализации приложения
- `testdata/` содержит детерминированные fixture'ы, которые безопасно публиковать
- публичная поверхность — это CLI, схема конфига и release artifacts, а не переиспользуемый Go SDK

## Toolchain

- Go: используй версию, указанную в `go.mod`
- Локальные quality tools: устанавливаются через `make bootstrap-tools`

```bash
make bootstrap-tools
```

По умолчанию инструменты ставятся в `.tools/bin`, чтобы workflow оставался воспроизводимым и не
зависел от глобально установленных бинарников.

## Локальные проверки

Перед коммитом:

```bash
make verify-fast
```

Перед открытием PR:

```bash
make verify
```

Перед подготовкой релиза:

```bash
make verify-release VERSION=1.0.0
```

## Заметки по разработке

- Сохраняй экспортируемые идентификаторы в минимальном объёме, который нужен для взаимодействия пакетов внутри приложения.
- Не выноси код из `internal/`, если нет отдельного осознанного решения поддерживать публичный Go API.
- Предпочитай детерминированные fixture'ы в `testdata/`, а не случайные локальные захваты.
- Не коммить одноразовые исследовательские артефакты, локальный IDE output или patch dumps.
- Обновляй `README_RU.md`, `CHANGELOG_RU.md` и пользовательские config examples, если меняется CLI или surface конфига.

## Release Checklist

`make verify-release` необходим, но недостаточен. Перед публикацией релиза:

1. Убедись, что `ftms2ant version` показывает ожидаемые version и commit metadata.
2. Проверь стабильный `dry-run` replay на `testdata/ftms-replay.log`.
3. Проверь стабильную `dry-run` BLE-сессию на macOS.
4. Проверь стабильную live-сессию на Raspberry Pi 5.
5. Проверь `antplus` режим на Raspberry Pi 5 с Garmin и удостоверься, что rowing metrics обновляются в реальном времени.

## Changelog и совместимость

FTMS2ANT использует SemVer для тегированных релизов. Внутри стабильной major-версии изменения
документированных CLI-флагов и YAML-ключей конфигурации нужно считать чувствительными к совместимости
и обязательно отмечать в `CHANGELOG_RU.md`.
