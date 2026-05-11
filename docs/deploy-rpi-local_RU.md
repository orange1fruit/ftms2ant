# Локальный деплой на Raspberry Pi

English version: [deploy-rpi-local.md](deploy-rpi-local.md)

Это простой foreground-запуск для разработки, диагностики и разовых локальных проверок на Raspberry
Pi. Он намеренно не устанавливает systemd unit, пользователей или файлы в `/usr/local/bin` и
`/etc/ftms2ant`.

## Сборка

На машине разработки:

```bash
GOOS=linux GOARCH=arm64 go build -trimpath -o dist/ftms2ant-linux-arm64 ./cmd/ftms2ant
```

Скопировать бинарь и config в рабочую директорию на Pi:

```bash
ssh orangefruit@192.168.88.157 'mkdir -p ~/ftms2ant-local/reports'
scp dist/ftms2ant-linux-arm64 orangefruit@192.168.88.157:~/ftms2ant-local/ftms2ant
scp deploy/config/ftms2ant.example.yaml orangefruit@192.168.88.157:~/ftms2ant-local/config.yaml
```

## Конфигурация

Для прямого host-запуска используй host paths:

```yaml
ant:
  serial_path: "/dev/serial/by-id/usb-Dynastream_Innovations_ANT_USBStick2_054-if00-port0"
  mode: "antplus"
  network_key_file: "./antplus-network.key"

service:
  report_dir: "./reports"
```

Если `ant.mode` равен `antplus`, положи `antplus-network.key` в ту же рабочую директорию.

## Запуск

```bash
cd ~/ftms2ant-local
chmod +x ./ftms2ant
./ftms2ant run --config ./config.yaml
```

Остановка через `Ctrl-C`. Этот режим не является autostart или production-рекомендацией; для live
деплоя на RPi5 используй Kubernetes.
