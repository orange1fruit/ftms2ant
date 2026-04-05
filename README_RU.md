# FTMS2ANT

English version: [README.md](README.md)

FTMS2ANT — это Go CLI, который работает как мост между гребным тренажёром по BLE FTMS и Garmin в режиме `ANT+ fitness_equipment`.
Основной live-сценарий рассчитан на Raspberry Pi 5 под Linux/arm64. Репозиторий также поддерживает replay
и dry-run режимы разработки на macOS.

## Ключевые свойства

- Идиоматичная структура Go CLI: entrypoint'ы в `cmd/`, реализация в `internal/`
- Детерминированный replay-режим на основе fixture `testdata/ftms-replay.log`
- `dry-run` режим, позволяющий проверять мост без реального ANT+ network key
- Артефакты для systemd-деплоя в `deploy/`
- CI, linting, проверка уязвимостей и secret scanning

## Поддерживаемые сценарии

- Live bridge: Raspberry Pi 5, Linux/arm64, BLE через BlueZ, ANT USB stick через `/dev/ttyUSB0`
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
ftms2ant run --config /etc/ftms2ant/config.yaml
```

## Конфигурация

- Пример файла: `deploy/config/ftms2ant.example.yaml`
- Путь к live config по умолчанию: `/etc/ftms2ant/config.yaml`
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
- systemd unit: `deploy/systemd/ftms2ant.service`
- архитектурные заметки: `docs/architecture_RU.md`

Модель деплоя по умолчанию — выделенный пользователь `ftms2ant` на Raspberry Pi 5 с доступом к
`dialout`, если используется ANT USB stick.

Рекомендуемый порядок деплоя:

1. Собрать Linux/arm64 артефакт на машине разработки:

```bash
make release-artifacts VERSION=1.0.0
```

2. Скопировать бинарник, sample config и systemd unit на Pi:

```bash
scp dist/ftms2ant-linux-arm64 pi:/tmp/ftms2ant
scp deploy/config/ftms2ant.example.yaml pi:/tmp/config.yaml
scp deploy/systemd/ftms2ant.service pi:/tmp/ftms2ant.service
```

3. Установить сервисного пользователя, файлы и unit на Pi:

```bash
sudo groupadd --system ftms2ant || true
sudo useradd --system --gid ftms2ant --groups dialout --home /var/lib/ftms2ant --create-home --shell /usr/sbin/nologin ftms2ant || true
sudo install -d -m 0755 /etc/ftms2ant /var/lib/ftms2ant /var/lib/ftms2ant/reports
sudo chown -R ftms2ant:ftms2ant /var/lib/ftms2ant
sudo install -m 0755 /tmp/ftms2ant /usr/local/bin/ftms2ant
sudo install -m 0644 /tmp/ftms2ant.service /etc/systemd/system/ftms2ant.service
sudo install -m 0644 /tmp/config.yaml /etc/ftms2ant/config.yaml
sudo systemctl daemon-reload
sudo systemctl enable --now ftms2ant
```

4. Для live ANT+ broadcasting положить network key в `/etc/ftms2ant/antplus-network.key`, выставить `ant.mode: "antplus"` и использовать абсолютный `service.report_dir`, например `/var/lib/ftms2ant/reports`.

5. Для обновления заменить `/usr/local/bin/ftms2ant`, затем выполнить:

```bash
sudo systemctl restart ftms2ant
sudo systemctl status ftms2ant --no-pager
journalctl -u ftms2ant -n 50 --no-pager
```

## Безопасность и лицензия

- Политика безопасности: `SECURITY_RU.md`
- Гайд по вкладу: `CONTRIBUTING_RU.md`
- Кодекс поведения: `CODE_OF_CONDUCT_RU.md`
- Лицензия: Apache-2.0
