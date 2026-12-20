#!/bin/bash -eu
# Make sure a golden image of a Harvester release exists, then restore the
# cluster from it. Release counterpart of golden-prepare.sh, which covers
# artifact server builds that publish a <version>/latest timestamp.
#
# A release ISO never changes, so an existing golden image with meta.yaml
# is reused as is.

TOP_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )/.." &> /dev/null && pwd )"
source "$TOP_DIR/op/lib.sh"
# The tasks below always use the config.yaml in the repo root.
CONFIG_FILE="$TOP_DIR/config.yaml"

usage() {
  cat <<EOF
Usage: $(basename "$0") [--release-server URL] [--release-prefix NAME]
       [--proxy|--proxy-insecure] [--node-count N] [--name NAME]
       [--result-file PATH] VERSION

Create a golden image of a Harvester release if it is missing, then
restore the cluster from it.

Options:
  --release-server URL  Release server base URL
                        (default: .harvester_release_url in config.yaml)
  --release-prefix NAME File name prefix, e.g. suse-virtualization
                        (default: .harvester_release_prefix in config.yaml,
                        or harvester)
  --proxy               Fetch the release files through the artifact server
                        proxy
  --proxy-insecure      Like --proxy, but accept self-signed certificates
  --node-count N        Node count of a new golden image
                        (default: .node_count in config.yaml)
  --name NAME           Golden image name
                        (default: [PREFIX-]VERSION-Nn, without the prefix
                        when it is harvester, e.g. v1.9.1-3n)
  --result-file PATH    Write name=, version=, node_count= and created=
                        lines to PATH at the end
  -h, --help            Show this help

VERSION is a release version such as v1.9.1 or v1.9.1-rc1.

Examples:
  $(basename "$0") --proxy --node-count 1 v1.9.1
  $(basename "$0") --release-server http://10.10.0.100/suse-virtualization \\
    --release-prefix suse-virtualization --proxy v1.9.1
EOF
}

msg() { echo "[golden-release-prepare] $*" >&2; }
fail() { msg "ERROR: $*"; exit 1; }

# Check that option $1 has a value ($2 is the number of arguments left).
need_value() {
  [[ "$2" -ge 2 ]] || fail "$1 requires a value"
}

RELEASE_SERVER=""
RELEASE_PREFIX=""
PROXY_FLAG=""
NODE_COUNT=""
NAME=""
RESULT_FILE=""
VERSION=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --release-server) need_value "$1" $#; RELEASE_SERVER="$2"; shift 2 ;;
    --release-prefix) need_value "$1" $#; RELEASE_PREFIX="$2"; shift 2 ;;
    --proxy|--proxy-insecure)
      [[ -z "$PROXY_FLAG" || "$PROXY_FLAG" == "$1" ]] \
        || fail "--proxy and --proxy-insecure are mutually exclusive"
      PROXY_FLAG="$1"
      shift
      ;;
    --node-count) need_value "$1" $#; NODE_COUNT="$2"; shift 2 ;;
    --name) need_value "$1" $#; NAME="$2"; shift 2 ;;
    --result-file) need_value "$1" $#; RESULT_FILE="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    -*) usage >&2; fail "unknown option: $1" ;;
    *)
      [[ -z "$VERSION" ]] || { usage >&2; fail "unexpected argument: $1"; }
      VERSION="$1"
      shift
      ;;
  esac
done

[[ -n "$VERSION" ]] || { usage >&2; fail "VERSION is required"; }

# Inputs come from CI: accept only values that are safe in file names,
# URLs, sed replacements and the result file.
[[ "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc[0-9]+)?$ ]] \
  || fail "VERSION must look like v1.9.1 or v1.9.1-rc1: $VERSION"

# Defaults as select-install-remote-iso.sh sets them.
if [[ -z "$RELEASE_SERVER" ]]; then
  RELEASE_SERVER=$(yq -e '.harvester_release_url' "$CONFIG_FILE") \
    || fail ".harvester_release_url is not set in config.yaml; pass --release-server"
fi
RELEASE_SERVER="${RELEASE_SERVER%/}"
[[ "$RELEASE_SERVER" =~ ^https?://[A-Za-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9._~-]+)*$ ]] \
  || fail "release server must be an http(s) URL without query or special characters: $RELEASE_SERVER"

if [[ -z "$RELEASE_PREFIX" ]]; then
  RELEASE_PREFIX=$(yq -e '.harvester_release_prefix // "harvester"' "$CONFIG_FILE")
fi
[[ "$RELEASE_PREFIX" =~ ^[a-z0-9][a-z0-9-]*$ ]] \
  || fail "release prefix may only contain lowercase letters, digits and '-': $RELEASE_PREFIX"

if [[ -z "$NODE_COUNT" ]]; then
  NODE_COUNT=$(yq -e '.node_count' "$CONFIG_FILE") \
    || fail ".node_count is not set in config.yaml; pass --node-count"
fi
[[ "$NODE_COUNT" =~ ^[1-9][0-9]*$ ]] \
  || fail "node count must be a positive integer: $NODE_COUNT"

if [[ -z "$NAME" ]]; then
  NAME="${VERSION}-${NODE_COUNT}n"
  [[ "$RELEASE_PREFIX" == "harvester" ]] || NAME="${RELEASE_PREFIX}-${NAME}"
fi
# The first character must not be '.' or '-': the name is a directory
# under the golden base dir and an argument of the golden tasks.
[[ "$NAME" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]] \
  || fail "golden name may only contain letters, digits, '.', '_' and '-', and must start with a letter or digit: $NAME"

if [[ -n "$RESULT_FILE" ]]; then
  # Fail now rather than after a long create and restore.
  result_dir=$(dirname "$RESULT_FILE")
  [[ -d "$result_dir" && -w "$result_dir" ]] \
    || fail "result file directory is not writable: ${result_dir}"
fi

SELECT_ARGS=(--release-server "$RELEASE_SERVER" --release-prefix "$RELEASE_PREFIX")
[[ -z "$PROXY_FLAG" ]] || SELECT_ARGS+=("$PROXY_FLAG")

GOLDEN_DIR=$(golden_dir "$NAME")
META=$(golden_meta_path "$NAME")

msg "release: ${RELEASE_SERVER} ${RELEASE_PREFIX}-${VERSION}${PROXY_FLAG:+ ($PROXY_FLAG)}"
msg "golden image: ${NAME} (${GOLDEN_DIR})"

cd "$TOP_DIR"

# task clean runs terraform destroy, which fails on a fresh clone that
# was never initialized. init is a no-op once terraform is initialized.
task init

if [[ -d "$GOLDEN_DIR" && ! -f "$META" ]]; then
  fail "golden directory ${GOLDEN_DIR} has no meta.yaml, it may be incomplete; remove it with 'task op:nodes-golden-clean -- --force ${NAME}' and retry"
fi

CREATED=false
if [[ -f "$META" ]]; then
  msg "golden image ${NAME} exists, skipping creation"
else
  msg "golden image ${NAME} is missing, creating it with ${NODE_COUNT} node(s)"
  task select-install-remote-iso -- "${SELECT_ARGS[@]}" "$VERSION"
  task clean -- --force
  task node-count -- "$NODE_COUNT"
  task up
  if [[ "$(yq '(.harvester.registry_mirrors // []) | length > 0' "$CONFIG_FILE")" == "true" ]]; then
    msg "configuring registry mirrors before creating the golden image"
    task op:harvester-configure-registries
  fi
  task op:nodes-golden-create -- "$NAME"
  [[ -f "$META" ]] || fail "golden metadata was not written: ${META}"
  CREATED=true
  msg "golden image ${NAME} created"
fi

GOLDEN_COUNT=$(yq -e '.node_count' "$META") || fail "node_count missing in ${META}"
[[ "$GOLDEN_COUNT" =~ ^[1-9][0-9]*$ ]] || fail "invalid node_count in ${META}: ${GOLDEN_COUNT}"

config_mirrors=$(registry_mirrors_json "$CONFIG_FILE" .harvester.registry_mirrors)
golden_mirrors=$(registry_mirrors_json "$META" .registry_mirrors)
if [[ "$config_mirrors" != "$golden_mirrors" ]]; then
  msg "WARNING: registry mirrors differ, the restored cluster uses the golden ones: config=${config_mirrors} golden=${golden_mirrors}"
fi

msg "restoring golden image ${NAME} with ${GOLDEN_COUNT} node(s)"
task select-install-remote-iso -- "${SELECT_ARGS[@]}" "$VERSION"
# Terraform creates the node domains from node_count, so set it before
# the infra is rebuilt.
task node-count -- "$GOLDEN_COUNT"
# Rebuild the infra without installing Harvester: the same as
# x:init-golden-infra, which lives in the optional extra/ include.
# This also recreates the Rancher VM when rancher.enabled is true.
task clean -- --force
task admin-up
task op:nodes-destroy
task op:nodes-golden-restore-and-boot -- "$NAME"
msg "cluster restored from golden image ${NAME}"

if [[ -n "$RESULT_FILE" ]]; then
  {
    echo "name=${NAME}"
    echo "version=${VERSION}"
    echo "node_count=${GOLDEN_COUNT}"
    echo "created=${CREATED}"
  } > "$RESULT_FILE"
  msg "result written to ${RESULT_FILE}"
fi
