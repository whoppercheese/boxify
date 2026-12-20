#!/usr/bin/env bash
# Build boxify-agent for the Pi and provision a box over SSH.
#   tools/deploy-pi.sh pi@boxify.local            # provision / update
#   AUDIO=usb tools/deploy-pi.sh pi@boxify.local  # environment is passed on (see deploy/pi/provision.sh)
set -euo pipefail
host="${1:?usage: tools/deploy-pi.sh user@host}"
root="$(cd "$(dirname "$0")/.." && pwd)"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

make -C "$root" build-arm64 >/dev/null
cp "$root/dist/boxify-agent-linux-arm64" "$stage/boxify-agent"
cp "$root/deploy/pi/provision.sh" "$stage/"
cp -r "$root/sounds" "$stage/"

envs=()
for v in BOX_NAME AUDIO ALSA_CARD READER_DEVICE GO_LIBRESPOT_VERSION DATA_DIR REBOOT; do
  [ -n "${!v:-}" ] && envs+=("$v=$(printf %q "${!v}")")
done

ssh "$host" 'rm -rf /tmp/boxify-provision && mkdir -p /tmp/boxify-provision'
scp -q -r "$stage"/. "$host:/tmp/boxify-provision/"
# shellcheck disable=SC2029 # values are quoted with %q above
ssh "$host" "sudo ${envs[*]:-} bash /tmp/boxify-provision/provision.sh"
