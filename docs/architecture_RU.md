# FTMS2ANT Architecture

English version: [architecture.md](architecture.md)

## Цель

FTMS2ANT — это headless bridge, который подключается к гребному тренажёру по BLE FTMS, нормализует
rowing metrics и передаёт их как `ANT+ fitness_equipment`, чтобы Garmin мог воспринимать сессию
как indoor rowing equipment.

Репозиторий намеренно оформлен как приложение, а не как переиспользуемый Go SDK.

## Runtime Flow

FTMS2ANT разделён на небольшое число внутренних слоёв:

1. `internal/ble`
   Сканирует FTMS service, подключается к выбранному устройству, находит нужные
   characteristics, подписывается на rower data и инициирует control-point startup только при необходимости.

2. `internal/ftms`
   Парсит сырые `2AD1` packets в типизированную модель rowing update и загружает replay fixture из
   `testdata/ftms-replay.log`.

3. `internal/metrics`
   Нормализует FTMS updates в стабильную snapshot model, которую использует остальная часть приложения.

4. `internal/ant`
   Кодирует ANT messages, планирует нужные fitness-equipment pages и пишет их в ANT transport.

5. `internal/app`
   Связывает runtime вместе для live mode и replay mode и формирует dry-run reports.

## Публичная поверхность

Предполагаемая публичная поверхность:

- CLI `ftms2ant`
- YAML-схема конфигурации
- release artifacts
- deployment assets в `deploy/` и `k8s/`

Всё под `internal/` является приватной деталью реализации.

## Команды

- `ftms2ant run`
  Live mode для деплоя на Raspberry Pi
- `ftms2ant replay`
  Детерминированный replay по сохранённому FTMS логу
- `ftms2ant sample-config`
  Печатает полный шаблон конфигурации
- `ftms2ant version`
  Печатает встроенную build metadata

В репозитории также есть `cmd/ftmsscan` — узкая development utility для сканирования BLE FTMS
устройств во время диагностики. Она не считается частью стабильной end-user surface.

## Стратегия тестирования

- Unit tests покрывают FTMS parsing, metrics normalization, ANT encoding/scheduling, replay logic,
  dry-run trace и report generation.
- Канонический replay fixture находится в `testdata/ftms-replay.log`.
- `make verify` запускает проверки форматирования, тесты, linting и vulnerability scanning.
- `make verify-release` добавляет race tests, secret scanning и сборку release artifacts.

## Deployment Defaults

- Live target: Raspberry Pi 5 на Linux/arm64
- BLE stack: BlueZ
- ANT transport в Kubernetes: app-owned device plugin публикует `ftms2ant.orangefruit.dev/ant-usb`
- ANT path в application container: `/dev/ftms2ant-ant`
- Путь к config в application container: `/etc/ftms2ant/config.yaml`
- Service model: Kubernetes Deployment плюс device-plugin DaemonSet

Локальный RPi пример запускает бинарь в foreground и напрямую использует host
`/dev/serial/by-id/...` ANT path. Он не устанавливает systemd service.

## Работа с ANT+ ключом

`dry-run` режим работает без официального ANT+ network key и является рекомендуемым development path.
`antplus` режим требует, чтобы `ant.network_key_file` указывал на валидный key file.
