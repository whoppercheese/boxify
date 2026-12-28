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
cp "$root/deploy/pi/provision.sh" "$root/deploy/pi/boxify-hostname" "$stage/"
cp -r "$root/sounds" "$stage/"

envs=()
for v in BOX_NAME AUDIO ALSA_CARD READER_DEVICE BUTTONS SETUP_PASSWORD GO_LIBRESPOT_VERSION DATA_DIR REBOOT; do
  [ -n "${!v:-}" ] && envs+=("$v=$(printf %q "${!v}")")
done

# A box from the SD image runs read-only: changes would be gone after a restart.
if ssh "$host" 'grep -q overlayroot=tmpfs /proc/cmdline'; then
  echo "The box runs read-only (SD image). Make it writable first, then deploy, then back:" >&2
  echo "  ssh $host sudo boxify-rw on    # reboots" >&2
  echo "  tools/deploy-pi.sh $host" >&2
  echo "  ssh $host sudo boxify-rw off   # reboots" >&2
  exit 1
fi

ssh "$host" 'rm -rf /tmp/boxify-provision && mkdir -p /tmp/boxify-provision'
scp -q -r "$stage"/. "$host:/tmp/boxify-provision/"
# shellcheck disable=SC2029 # values are quoted with %q above
ssh "$host" "sudo ${envs[*]:-} bash /tmp/boxify-provision/provision.sh"
