# Деплой в Kubernetes

English version: [deploy-kubernetes.md](deploy-kubernetes.md)

Это основной production-сценарий для Raspberry Pi 5.

Репозиторий приложения владеет runtime-манифестами, сборкой image, device plugin и deploy script.
Инфра-репозиторий владеет k3s baseline: namespace, deploy ServiceAccount, RBAC и storage class.

## Runtime Contract

- Namespace: `ftms2ant`
- Image: `ghcr.io/orange1fruit/ftms2ant:latest`
- ConfigMap: `ftms2ant-config`
- Secret с ANT+ key: `ftms2ant-antplus-network-key`
- PVC для reports: `ftms2ant-reports`
- ANT resource: `ftms2ant.orangefruit.dev/ant-usb`
- ANT path внутри app container: `/dev/ftms2ant-ant`
- BlueZ D-Bus socket: `/run/dbus/system_bus_socket`

ANT stick выдаётся эксклюзивно. Не запускай несколько Pod, которые одновременно требуют один и тот
же stick. BLE шарится через host BlueZ D-Bus, поэтому другой Bluetooth Pod может сосуществовать, но
scan/connect конфликты всё равно возможны на уровне BlueZ.

## Локальные runtime inputs

Создай ignored live inputs:

```bash
mkdir -p deploy/local/rpi5
cp deploy/config/ftms2ant.example.yaml deploy/local/rpi5/config.yaml
```

В `deploy/local/rpi5/config.yaml` выставь live values:

```yaml
ant:
  serial_path: "/dev/ftms2ant-ant"
  mode: "antplus"
  network_key_file: "/etc/ftms2ant/antplus-network.key"

service:
  report_dir: "/var/lib/ftms2ant/reports"
```

ANT+ network key положи сюда:

```bash
deploy/local/rpi5/antplus-network.key
```

## Сборка и публикация

```bash
make image-build IMAGE_TAG=latest
make image-push IMAGE_TAG=latest
```

Runtime Docker image использует `scratch`; оба бинаря собираются с `CGO_ENABLED=0`.

Если image приватный или ещё не опубликован, загрузи локально собранный image напрямую в k3s:

```bash
./.ci/deploy.sh load-image --target rpi5 ftms2ant-live
```

## Деплой

Перед первым Kubernetes apply останови старый host service:

```bash
./.ci/deploy.sh stop-host --target rpi5 ftms2ant-live
```

Проверка и apply:

```bash
./.ci/deploy.sh check --target rpi5 ftms2ant-live
./.ci/deploy.sh apply --target rpi5 ftms2ant-live
./.ci/deploy.sh verify --target rpi5 ftms2ant-live
```

## Чистка старого host-деплоя

После успешной проверки Kubernetes Pod и ANT+ на часах сохрани backup и удали старые host-артефакты:

```bash
./.ci/deploy.sh backup-host --target rpi5 ftms2ant-live
CONFIRM_CLEANUP=delete-ftms2ant-host-deploy ./.ci/deploy.sh cleanup-host --target rpi5 ftms2ant-live
```

Cleanup удаляет только старый host deployment: systemd unit, `/usr/local/bin/ftms2ant`,
`/etc/ftms2ant`, `/var/lib/ftms2ant` и user/group `ftms2ant`. Он не удаляет k3s, BlueZ, D-Bus,
serial devices или `dialout`.
