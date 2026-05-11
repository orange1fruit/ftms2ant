# Kubernetes Deployment

Russian version: [deploy-kubernetes_RU.md](deploy-kubernetes_RU.md)

This is the primary production deployment model for Raspberry Pi 5.

The application repository owns the runtime manifests, image build, device plugin, and deploy
script. The infra repository owns the k3s baseline: namespace, deploy ServiceAccount, RBAC, and
storage class.

## Runtime Contract

- Namespace: `ftms2ant`
- Image: `ghcr.io/orange1fruit/ftms2ant:latest`
- ConfigMap: `ftms2ant-config`
- ANT+ key Secret: `ftms2ant-antplus-network-key`
- Reports PVC: `ftms2ant-reports`
- ANT resource: `ftms2ant.orangefruit.dev/ant-usb`
- ANT path inside the app container: `/dev/ftms2ant-ant`
- BlueZ D-Bus socket: `/run/dbus/system_bus_socket`

ANT is exclusive. Do not run multiple Pods that request the same stick. BLE is shared through host
BlueZ D-Bus, so another Bluetooth user can coexist, but runtime scan/connect conflicts are still
possible at the BlueZ layer.

## Local Runtime Inputs

Create ignored live inputs:

```bash
mkdir -p deploy/local/rpi5
cp deploy/config/ftms2ant.example.yaml deploy/local/rpi5/config.yaml
```

Set these live values in `deploy/local/rpi5/config.yaml`:

```yaml
ant:
  serial_path: "/dev/ftms2ant-ant"
  mode: "antplus"
  network_key_file: "/etc/ftms2ant/antplus-network.key"

service:
  report_dir: "/var/lib/ftms2ant/reports"
```

Put the ANT+ network key at:

```bash
deploy/local/rpi5/antplus-network.key
```

## Build And Publish

```bash
make image-build IMAGE_TAG=latest
make image-push IMAGE_TAG=latest
```

The Docker runtime image uses `scratch`; both binaries are built with `CGO_ENABLED=0`.

For a private or not-yet-published image, load the locally built image directly into k3s:

```bash
./.ci/deploy.sh load-image --target rpi5 ftms2ant-live
```

## Deploy

Stop the old host service before the first Kubernetes apply:

```bash
./.ci/deploy.sh stop-host --target rpi5 ftms2ant-live
```

Check and apply:

```bash
./.ci/deploy.sh check --target rpi5 ftms2ant-live
./.ci/deploy.sh apply --target rpi5 ftms2ant-live
./.ci/deploy.sh verify --target rpi5 ftms2ant-live
```

## Legacy Host Cleanup

After the Kubernetes Pod is verified and the watch sees ANT+, save a backup and remove old host
artifacts:

```bash
./.ci/deploy.sh backup-host --target rpi5 ftms2ant-live
CONFIRM_CLEANUP=delete-ftms2ant-host-deploy ./.ci/deploy.sh cleanup-host --target rpi5 ftms2ant-live
```

The cleanup removes only the old host deployment: systemd unit, `/usr/local/bin/ftms2ant`,
`/etc/ftms2ant`, `/var/lib/ftms2ant`, and the `ftms2ant` user/group. It does not remove k3s,
BlueZ, D-Bus, serial devices, or `dialout`.
