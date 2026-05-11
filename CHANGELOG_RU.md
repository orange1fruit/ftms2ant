# Changelog

English version: [CHANGELOG.md](CHANGELOG.md)

Все заметные изменения проекта документируются в этом файле.

Формат основан на Keep a Changelog, а FTMS2ANT использует SemVer для тегированных релизов.

## [Unreleased]

## [0.0.1] - 2026-04-05

### Added

- Первый публичный релиз `ftms2ant`
- Go CLI для моста между BLE FTMS rower и Garmin в режиме `ANT+ fitness_equipment`
- Примеры live-деплоя на Raspberry Pi 5 для Kubernetes и локального foreground-запуска
- Replay-режим на базе репозиторного fixture `testdata/ftms-replay.log`
- Встроенная build metadata и команда `ftms2ant version`
- Release artifacts для `darwin/arm64` и `linux/arm64`
- Строгая валидация YAML-конфига, более безопасное завершение transport и защита от BLE disconnect
- Нормальное CLI-ошибочное завершение `ftmsscan`
- Публичная документация на английском и русском
- Community health файлы, issue templates и документация по contributor workflow
