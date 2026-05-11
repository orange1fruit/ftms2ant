# FTMS2ANT

English version: [README.md](README.md)

FTMS2ANT — это Go CLI, который работает как мост между гребным тренажёром по BLE FTMS и Garmin в режиме `ANT+ fitness_equipment`.
Основной live-сценарий рассчитан на Raspberry Pi 5 под Linux/arm64. Репозиторий также поддерживает replay
и dry-run режимы разработки на macOS.

## Ключевые свойства

- Идиоматичная структура Go CLI: entrypoint'ы в `cmd/`, реализация в `internal/`
- Детерминированный replay-режим на основе fixture `testdata/ftms-replay.log`
- `dry-run` режим, позволяющий проверять мост без реального ANT+ network key
- Kubernetes-деплой для RPi5 и пример локального foreground-запуска на RPi
- CI, linting, проверка уязвимостей и secret scanning

## Поддерживаемые сценарии

- Live bridge: Raspberry Pi 5, Linux/arm64, BLE через BlueZ, ANT USB stick через Kubernetes device plugin или стабильный `/dev/serial/by-id/...` path
- Development replay: macOS и Linux
- Публичный Go library API: не предоставляется; `internal/*` намеренно остаётся приватным для приложения

## Установка

Сборка из исходников:

```bash
go build ./cmd/ftms2ant
```

Установка в `GOBIN`:

```bash
go install github.com/orange1fruit/ftms2ant/cmd/ftms2ant@latest
```

Вывести вшитую build metadata:

```bash
ftms2ant version
```

## Быстрый старт

Сгенерировать sample config:

```bash
ftms2ant sample-config > config.yaml
```

Проиграть канонический fixture из репозитория:

```bash
ftms2ant replay --input testdata/ftms-replay.log
```

Проиграть fixture с исходными задержками:

```bash
ftms2ant replay --input testdata/ftms-replay.log --realtime
```

Запустить против живого устройства:

```bash
ftms2ant run --config ./config.yaml
```

## Конфигурация

- Пример файла: `deploy/config/ftms2ant.example.yaml`
- Путь к config по умолчанию внутри container: `/etc/ftms2ant/config.yaml`
- `ant.mode` поддерживает `dry-run` и `antplus`
- `ant.network_key_file` обязателен только в `antplus` режиме
- `service.report_dir` управляет каталогом для dry-run workout report и BLE trace artifacts

## Команды

- `ftms2ant run`: подключается к live FTMS rower и передаёт ANT+ страницы
- `ftms2ant replay`: проигрывает сохранённый FTMS лог через обычный pipeline
- `ftms2ant sample-config`: печатает полный YAML-шаблон конфигурации
- `ftms2ant version`: печатает версию сборки, commit и время сборки

## Quality Gates

Установить локальный toolchain, который использует CI:

```bash
make bootstrap-tools
```

Запустить быстрый локальный gate:

```bash
make verify-fast
```

Запустить полный локальный gate:

```bash
make verify
```

Собрать release artifacts:

```bash
make release-artifacts VERSION=1.0.0
```

## Политика стабильности

FTMS2ANT публикуется как CLI-приложение. Предполагаемая публичная поверхность:

- документированные CLI-команды и флаги
- YAML-схема конфигурации
- release artifacts для поддерживаемых targets

Всё под `internal/` остаётся приватной деталью реализации и может меняться без предварительного предупреждения.

## Деплой

В репозитории есть:

- sample config: `deploy/config/ftms2ant.example.yaml`
- Kubernetes manifests: `k8s/`
- deploy target metadata: `deploy/targets.yaml`
- архитектурные заметки: `docs/architecture_RU.md`

Поддерживаемые сценарии деплоя:

- Kubernetes на RPi5: [docs/deploy-kubernetes_RU.md](docs/deploy-kubernetes_RU.md)
- Локальный foreground-запуск на RPi: [docs/deploy-rpi-local_RU.md](docs/deploy-rpi-local_RU.md)

Собрать и опубликовать RPi5 image:

```bash
make image-build IMAGE_TAG=latest
make image-push IMAGE_TAG=latest
```

Задеплоить в Kubernetes:

```bash
./.ci/deploy.sh check --target rpi5 ftms2ant-live
./.ci/deploy.sh apply --target rpi5 ftms2ant-live
./.ci/deploy.sh verify --target rpi5 ftms2ant-live
```

Kubernetes-деплой использует app-owned device plugin для ANT stick и монтирует host BlueZ D-Bus
для BLE. Runtime config, ANT+ key и host backups лежат в ignored `deploy/local/`.

При миграции со старого host service останови его перед первым Kubernetes apply и удаляй только
после проверки Pod:

```bash
./.ci/deploy.sh stop-host --target rpi5 ftms2ant-live
./.ci/deploy.sh backup-host --target rpi5 ftms2ant-live
CONFIRM_CLEANUP=delete-ftms2ant-host-deploy ./.ci/deploy.sh cleanup-host --target rpi5 ftms2ant-live
```

## Безопасность и лицензия

- Политика безопасности: `SECURITY_RU.md`
- Гайд по вкладу: `CONTRIBUTING_RU.md`
- Кодекс поведения: `CODE_OF_CONDUCT_RU.md`
- Лицензия: Apache-2.0
