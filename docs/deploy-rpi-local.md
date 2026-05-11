# Local Raspberry Pi Deployment

Russian version: [deploy-rpi-local_RU.md](deploy-rpi-local_RU.md)

This is a simple foreground run mode for development, diagnostics, and one-off local checks on a
Raspberry Pi. It intentionally does not install systemd units, users, or files under `/usr/local/bin`
and `/etc/ftms2ant`.

## Build

From the development machine:

```bash
GOOS=linux GOARCH=arm64 go build -trimpath -o dist/ftms2ant-linux-arm64 ./cmd/ftms2ant
```

Copy the binary and config to a working directory on the Pi:

```bash
ssh orangefruit@192.168.88.157 'mkdir -p ~/ftms2ant-local/reports'
scp dist/ftms2ant-linux-arm64 orangefruit@192.168.88.157:~/ftms2ant-local/ftms2ant
scp deploy/config/ftms2ant.example.yaml orangefruit@192.168.88.157:~/ftms2ant-local/config.yaml
```

## Configure

For direct host execution, use host paths:

```yaml
ant:
  serial_path: "/dev/serial/by-id/usb-Dynastream_Innovations_ANT_USBStick2_054-if00-port0"
  mode: "antplus"
  network_key_file: "./antplus-network.key"

service:
  report_dir: "./reports"
```

Copy `antplus-network.key` into the same working directory when `ant.mode` is `antplus`.

## Run

```bash
cd ~/ftms2ant-local
chmod +x ./ftms2ant
./ftms2ant run --config ./config.yaml
```

Stop with `Ctrl-C`. This mode is not an autostart or production recommendation; use Kubernetes for
the RPi5 live deployment.
