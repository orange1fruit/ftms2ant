# Changelog

English version: [CHANGELOG.md](CHANGELOG.md)

Все заметные изменения проекта документируются в этом файле.

Формат основан на Keep a Changelog, а FTMS2ANT использует SemVer для тегированных релизов.

## [Unreleased]

### Added

- Публичная OSS-обвязка для CLI-first релиза
- Встроенная build metadata и команда `ftms2ant version`
- Локальная установка toolchain через `make bootstrap-tools`
- Сборка release artifacts для `darwin/arm64` и `linux/arm64`
- Community health файлы, issue templates и PR template

### Changed

- Публичная документация переписана на английский как основную
- Replay fixture перенесён в `testdata/ftms-replay.log`
- Архитектурные заметки переписаны в формат публичной технической документации

### Removed

- Локальные исследовательские артефакты и несвязанный с Go мусор в репозитории
