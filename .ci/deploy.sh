#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
TARGETS_FILE="${REPO_ROOT}/deploy/targets.yaml"

usage() {
  cat >&2 <<'EOF'
Usage:
  ./.ci/deploy.sh list
  ./.ci/deploy.sh check --target rpi5 ftms2ant-live
  ./.ci/deploy.sh apply --target rpi5 ftms2ant-live
  ./.ci/deploy.sh verify --target rpi5 ftms2ant-live
  ./.ci/deploy.sh load-image --target rpi5 ftms2ant-live
  ./.ci/deploy.sh stop-host --target rpi5 ftms2ant-live
  ./.ci/deploy.sh backup-host --target rpi5 ftms2ant-live
  CONFIRM_CLEANUP=delete-ftms2ant-host-deploy ./.ci/deploy.sh cleanup-host --target rpi5 ftms2ant-live
EOF
}

die() {
  printf 'ERROR: %s\n' "$*" >&2
  exit 2
}

info() {
  printf 'INFO: %s\n' "$*" >&2
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "missing local command: $1"
}

target_value() {
  local target="$1"
  local key="$2"
  awk -v target="$target" -v key="$key" '
    $0 ~ "^  " target ":" { in_target = 1; next }
    in_target && $0 ~ /^  [A-Za-z0-9_-]+:/ { exit }
    in_target && $0 ~ "^[[:space:]]{4}" key ":" {
      sub("^[[:space:]]*" key ":[[:space:]]*", "")
      gsub(/^"/, "")
      gsub(/"$/, "")
      print
      exit
    }
  ' "$TARGETS_FILE"
}

abs_repo_path() {
  local path="$1"
  case "$path" in
    /*) printf '%s\n' "$path" ;;
    *) printf '%s/%s\n' "$REPO_ROOT" "$path" ;;
  esac
}

load_target() {
  TARGET="${TARGET:-}"
  [[ -n "$TARGET" ]] || die "--target is required"
  [[ -f "$TARGETS_FILE" ]] || die "missing target metadata: $TARGETS_FILE"

  TARGET_TYPE="$(target_value "$TARGET" type)"
  API_SERVER="$(target_value "$TARGET" api_server)"
  SSH_USER="$(target_value "$TARGET" ssh_user)"
  SSH_HOST="$(target_value "$TARGET" ssh_host)"
  NODE_NAME="$(target_value "$TARGET" node_name)"
  OPERATOR_CONTEXT="$(target_value "$TARGET" operator_context)"
  NAMESPACE="$(target_value "$TARGET" namespace)"
  DEPLOY_SERVICE_ACCOUNT="$(target_value "$TARGET" deploy_service_account)"
  STACK_NAME="$(target_value "$TARGET" stack)"
  KUSTOMIZE_APP="$(abs_repo_path "$(target_value "$TARGET" kustomize_app)")"
  STORAGE_CLASS="$(target_value "$TARGET" storage_class)"
  RUNTIME_CONFIG_CONFIGMAP="$(target_value "$TARGET" runtime_config_configmap)"
  ANT_KEY_SECRET="$(target_value "$TARGET" ant_key_secret)"
  REPORTS_PVC="$(target_value "$TARGET" reports_pvc)"
  IMAGE_PULL_SECRET="$(target_value "$TARGET" image_pull_secret)"
  IMAGE_REF="$(target_value "$TARGET" image)"
  DEVICE_RESOURCE="$(target_value "$TARGET" device_resource)"
  ANT_HOST_PATH="$(target_value "$TARGET" ant_host_path)"
  ANT_CONTAINER_PATH="$(target_value "$TARGET" ant_container_path)"
  BLUEZ_DBUS_SOCKET="$(target_value "$TARGET" bluez_dbus_socket)"
  LOCAL_CONFIG_FILE="$(abs_repo_path "$(target_value "$TARGET" local_config_file)")"
  LOCAL_ANT_KEY_FILE="$(abs_repo_path "$(target_value "$TARGET" local_ant_key_file)")"

  [[ "$TARGET_TYPE" == "kubernetes" ]] || die "unsupported target type for $TARGET: ${TARGET_TYPE:-missing}"
  [[ -n "$API_SERVER" && -n "$SSH_USER" && -n "$SSH_HOST" && -n "$NODE_NAME" ]] || die "incomplete host metadata for $TARGET"
  [[ -n "$OPERATOR_CONTEXT" && -n "$NAMESPACE" && -n "$DEPLOY_SERVICE_ACCOUNT" ]] || die "incomplete Kubernetes metadata for $TARGET"
  [[ -n "$STACK_NAME" && -n "$KUSTOMIZE_APP" && -n "$STORAGE_CLASS" ]] || die "incomplete stack metadata for $TARGET"
  [[ -n "$RUNTIME_CONFIG_CONFIGMAP" && -n "$ANT_KEY_SECRET" && -n "$REPORTS_PVC" ]] || die "incomplete runtime input metadata for $TARGET"
  [[ -n "$IMAGE_REF" && -n "$DEVICE_RESOURCE" && -n "$ANT_HOST_PATH" && -n "$ANT_CONTAINER_PATH" && -n "$BLUEZ_DBUS_SOCKET" ]] || die "incomplete device metadata for $TARGET"
  [[ -n "$LOCAL_CONFIG_FILE" && -n "$LOCAL_ANT_KEY_FILE" ]] || die "incomplete local file metadata for $TARGET"
}

require_stack() {
  [[ "${UNIT_OR_SERVICE:-}" == "ftms2ant-live" ]] || die "only ftms2ant-live is supported"
}

kubectl_ctx() {
  kubectl --context "$OPERATOR_CONTEXT" "$@"
}

kubectl_ns() {
  kubectl --context "$OPERATOR_CONTEXT" -n "$NAMESPACE" "$@"
}

ssh_target() {
  printf '%s@%s\n' "$SSH_USER" "$SSH_HOST"
}

ssh_host() {
  ssh -o BatchMode=yes -o ConnectTimeout=10 "$(ssh_target)" "$@"
}

registry_credentials_available() {
  [[ -n "${REGISTRY_USERNAME:-}" && -n "${REGISTRY_PASSWORD:-}" ]] \
    || [[ -n "${GITLAB_REGISTRY_USERNAME:-}" && -n "${GITLAB_REGISTRY_PASSWORD:-}" ]]
}

registry_username() {
  printf '%s\n' "${REGISTRY_USERNAME:-${GITLAB_REGISTRY_USERNAME:-}}"
}

registry_password() {
  printf '%s\n' "${REGISTRY_PASSWORD:-${GITLAB_REGISTRY_PASSWORD:-}}"
}

image_registry_server() {
  local first
  first="${IMAGE_REF%%/*}"
  case "$first" in
    *.*|*:*|localhost) printf '%s\n' "$first" ;;
    *) printf 'docker.io\n' ;;
  esac
}

config_has_real_device_address() {
  awk '
    /^ble:[[:space:]]*$/ { in_ble = 1; next }
    in_ble && /^[^[:space:]]/ { in_ble = 0 }
    in_ble && /^[[:space:]]{2}device_address:[[:space:]]*/ {
      value = $0
      sub(/^[[:space:]]{2}device_address:[[:space:]]*/, "", value)
      gsub(/^"/, "", value)
      gsub(/"$/, "", value)
      if (value != "" && value != "replace-me") found = 1
    }
    END { exit(found ? 0 : 1) }
  ' "$LOCAL_CONFIG_FILE"
}

check_local() {
  need_cmd kubectl
  [[ -f "$LOCAL_CONFIG_FILE" ]] || die "missing local ignored config: $LOCAL_CONFIG_FILE"
  [[ -f "$LOCAL_ANT_KEY_FILE" ]] || die "missing local ignored ANT+ key: $LOCAL_ANT_KEY_FILE"

  grep -Eq 'serial_path:[[:space:]]*"?/dev/ftms2ant-ant"?' "$LOCAL_CONFIG_FILE" \
    || die "config must set ant.serial_path to /dev/ftms2ant-ant"
  grep -Eq 'mode:[[:space:]]*"?antplus"?' "$LOCAL_CONFIG_FILE" \
    || die "config must set ant.mode to antplus for live Kubernetes deploy"
  grep -Eq 'network_key_file:[[:space:]]*"?/etc/ftms2ant/antplus-network\.key"?' "$LOCAL_CONFIG_FILE" \
    || die "config must set ant.network_key_file to /etc/ftms2ant/antplus-network.key"
  grep -Eq 'report_dir:[[:space:]]*"?/var/lib/ftms2ant/reports"?' "$LOCAL_CONFIG_FILE" \
    || die "config must set service.report_dir to /var/lib/ftms2ant/reports"
  config_has_real_device_address \
    || die "config must set ble.device_address for deterministic live deploy"

  kubectl kustomize "$KUSTOMIZE_APP" >/dev/null
}

check_rendered_contract() {
  local rendered
  rendered="$(kubectl kustomize "$KUSTOMIZE_APP")"
  printf '%s\n' "$rendered" | grep -q "$DEVICE_RESOURCE" \
    || die "rendered manifests do not request device resource $DEVICE_RESOURCE"
  printf '%s\n' "$rendered" | grep -q "$ANT_CONTAINER_PATH" \
    || die "rendered manifests do not use ANT container path $ANT_CONTAINER_PATH"
  printf '%s\n' "$rendered" | grep -q "$BLUEZ_DBUS_SOCKET" \
    || die "rendered manifests do not mount BlueZ D-Bus socket $BLUEZ_DBUS_SOCKET"
  printf '%s\n' "$rendered" | grep -q "$IMAGE_REF" \
    || die "rendered manifests do not use image $IMAGE_REF"
}

check_registry_pull_secret_or_credentials() {
  [[ -n "$IMAGE_PULL_SECRET" ]] || return 0
  if kubectl_ns get secret "$IMAGE_PULL_SECRET" >/dev/null 2>&1; then
    return 0
  fi
  if registry_credentials_available; then
    return 0
  fi
  die "missing image pull secret $IMAGE_PULL_SECRET in namespace $NAMESPACE; set REGISTRY_USERNAME and REGISTRY_PASSWORD to create it during apply"
}

check_cluster() {
  need_cmd kubectl
  kubectl config get-contexts "$OPERATOR_CONTEXT" >/dev/null
  kubectl_ctx get namespace "$NAMESPACE" >/dev/null
  kubectl_ns get serviceaccount "$DEPLOY_SERVICE_ACCOUNT" >/dev/null
  kubectl_ctx get storageclass "$STORAGE_CLASS" >/dev/null
  [[ "$(kubectl_ctx auth can-i '*' '*' -n "$NAMESPACE")" == "yes" ]] \
    || die "context $OPERATOR_CONTEXT cannot fully manage namespace $NAMESPACE"
  check_registry_pull_secret_or_credentials
}

check_host() {
  need_cmd ssh
  ssh_host test -e "$ANT_HOST_PATH" \
    || die "host ANT path is missing on $(ssh_target): $ANT_HOST_PATH"
  ssh_host test -S "$BLUEZ_DBUS_SOCKET" \
    || die "host BlueZ D-Bus socket is missing on $(ssh_target): $BLUEZ_DBUS_SOCKET"
  if ssh_host systemctl is-active --quiet ftms2ant; then
    die "legacy host systemd service ftms2ant is still active; run ./.ci/deploy.sh stop-host --target $TARGET ftms2ant-live first"
  fi
}

check_deploy() {
  load_target
  require_stack
  check_local
  check_rendered_contract
  check_cluster
  check_host
  info "Check OK for target $TARGET namespace $NAMESPACE"
}

apply_runtime_inputs() {
  info "Applying runtime ConfigMap and Secret"
  kubectl_ns create configmap "$RUNTIME_CONFIG_CONFIGMAP" \
    --from-file=config.yaml="$LOCAL_CONFIG_FILE" \
    --dry-run=client \
    -o yaml | kubectl_ctx apply -f -

  kubectl_ns create secret generic "$ANT_KEY_SECRET" \
    --from-file=antplus-network.key="$LOCAL_ANT_KEY_FILE" \
    --dry-run=client \
    -o yaml | kubectl_ctx apply -f -

  if [[ -n "$IMAGE_PULL_SECRET" ]] && registry_credentials_available; then
    kubectl_ns create secret docker-registry "$IMAGE_PULL_SECRET" \
      --docker-server="$(image_registry_server)" \
      --docker-username="$(registry_username)" \
      --docker-password="$(registry_password)" \
      --dry-run=client \
      -o yaml | kubectl_ctx apply -f -
  fi
}

load_image() {
  load_target
  require_stack
  need_cmd docker
  need_cmd ssh
  docker image inspect "$IMAGE_REF" >/dev/null \
    || die "missing local image $IMAGE_REF; run make image-build IMAGE_TAG=latest first"
  info "Loading local image $IMAGE_REF into k3s on $(ssh_target)"
  ssh_host sudo k3s ctr images rm "$IMAGE_REF" >/dev/null 2>&1 || true
  docker save "$IMAGE_REF" | ssh_host sudo k3s ctr images import -
}

wait_for_device_resource() {
  local attempt allocatable
  for attempt in $(seq 1 60); do
    allocatable="$(kubectl_ctx get node "$NODE_NAME" -o jsonpath='{.status.allocatable}' 2>/dev/null || true)"
    if printf '%s\n' "$allocatable" | grep -q "$DEVICE_RESOURCE"; then
      info "Node $NODE_NAME exposes $DEVICE_RESOURCE"
      return 0
    fi
    sleep 2
  done
  die "node $NODE_NAME did not expose $DEVICE_RESOURCE after device plugin rollout"
}

apply_deploy() {
  load_target
  require_stack
  check_local
  check_rendered_contract
  check_cluster
  check_host
  apply_runtime_inputs
  info "Applying Kubernetes manifests"
  kubectl kustomize "$KUSTOMIZE_APP" | kubectl_ctx apply -f -
  kubectl_ns rollout status daemonset/ftms2ant-device-plugin --timeout=180s
  wait_for_device_resource
  kubectl_ns rollout status deployment/ftms2ant --timeout=300s
  info "Apply OK for target $TARGET namespace $NAMESPACE"
}

verify_deploy() {
  load_target
  require_stack
  check_rendered_contract
  check_cluster
  kubectl_ns get configmap "$RUNTIME_CONFIG_CONFIGMAP" >/dev/null
  kubectl_ns get secret "$ANT_KEY_SECRET" >/dev/null
  kubectl_ns get pvc "$REPORTS_PVC" >/dev/null
  kubectl_ns rollout status daemonset/ftms2ant-device-plugin --timeout=60s
  wait_for_device_resource
  kubectl_ns rollout status deployment/ftms2ant --timeout=60s
  kubectl_ns get pods -l app.kubernetes.io/part-of=ftms2ant -o wide
  kubectl_ns logs deployment/ftms2ant --tail=80
}

stop_host() {
  load_target
  require_stack
  need_cmd ssh
  info "Stopping legacy host service on $(ssh_target)"
  ssh_host sudo systemctl disable --now ftms2ant
}

backup_host() {
  load_target
  require_stack
  need_cmd ssh
  local backup_dir backup_file
  backup_dir="${REPO_ROOT}/deploy/local/${TARGET}/backup"
  mkdir -p "$backup_dir"
  backup_file="${backup_dir}/ftms2ant-host-backup-$(date -u +%Y%m%dT%H%M%SZ).tgz"
  info "Writing host backup to $backup_file"
  ssh_host sudo tar -C / -czf - etc/ftms2ant var/lib/ftms2ant >"$backup_file"
}

cleanup_host() {
  load_target
  require_stack
  need_cmd ssh
  [[ "${CONFIRM_CLEANUP:-}" == "delete-ftms2ant-host-deploy" ]] \
    || die "refusing destructive cleanup; set CONFIRM_CLEANUP=delete-ftms2ant-host-deploy"
  info "Removing legacy host deploy from $(ssh_target)"
  ssh_host sudo systemctl disable --now ftms2ant || true
  ssh_host sudo rm -f /etc/systemd/system/ftms2ant.service
  ssh_host sudo systemctl daemon-reload
  ssh_host sudo systemctl reset-failed ftms2ant.service || true
  ssh_host sudo rm -f /usr/local/bin/ftms2ant
  ssh_host sudo rm -rf /etc/ftms2ant /var/lib/ftms2ant
  ssh_host "if getent passwd ftms2ant >/dev/null; then sudo userdel ftms2ant; fi"
  ssh_host "if getent group ftms2ant >/dev/null; then sudo groupdel ftms2ant; fi"
  info "Host cleanup OK"
}

list_deploy() {
  cat <<'EOF'
Targets:
  rpi5 (kubernetes context rpi5-admin, namespace ftms2ant)

Units/services:
  ftms2ant-live
EOF
}

parse_target_args() {
  TARGET=""
  UNIT_OR_SERVICE=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --target)
        shift
        TARGET="${1:-}"
        ;;
      --target=*)
        TARGET="${1#--target=}"
        ;;
      -*)
        die "unknown option: $1"
        ;;
      *)
        UNIT_OR_SERVICE="$1"
        ;;
    esac
    shift || true
  done
}

cmd="${1:-}"
shift || true
case "$cmd" in
  list)
    list_deploy
    ;;
  check)
    parse_target_args "$@"
    check_deploy
    ;;
  apply)
    parse_target_args "$@"
    apply_deploy
    ;;
  verify)
    parse_target_args "$@"
    verify_deploy
    ;;
  load-image)
    parse_target_args "$@"
    load_image
    ;;
  stop-host)
    parse_target_args "$@"
    stop_host
    ;;
  backup-host)
    parse_target_args "$@"
    backup_host
    ;;
  cleanup-host)
    parse_target_args "$@"
    cleanup_host
    ;;
  -h|--help|"")
    usage
    ;;
  *)
    usage
    die "unknown command: $cmd"
    ;;
esac
