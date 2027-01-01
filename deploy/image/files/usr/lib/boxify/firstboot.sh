#!/bin/bash
# First start of a boxify SD card: grow the data partition, apply
# /boot/firmware/boxify.txt, make the system read-only and reboot.
# Runs once (boxify-firstboot.service, marker /etc/boxify/firstboot).
set -uo pipefail
exec > >(tee -a /data/boxify-firstboot.log) 2>&1
echo "=== boxify first boot $(date -Is)"

CFG=/boot/firmware/boxify.txt
CMDLINE=/boot/firmware/cmdline.txt
mount -o remount,rw /boot/firmware 2>/dev/null || true # read-only in fstab
get() { # value of key in boxify.txt (no shell evaluation)
  [ -f "$CFG" ] || return 0
  sed -n "s/^[[:space:]]*$1[[:space:]]*=[[:space:]]*//p" "$CFG" | tail -1 | tr -d '\r' | sed 's/[[:space:]]*$//'
}
cmdline_set() { # cmdline_set key value: replace or append key=value
  local line
  line="$(sed "s/[[:space:]]*\b$1=[^[:space:]]*//g" "$CMDLINE" | tr -d '\n')"
  printf '%s %s=%s\n' "$line" "$1" "$2" > "$CMDLINE"
}

COUNTRY="$(get country | tr '[:lower:]' '[:upper:]')"
if [ -z "$COUNTRY" ] && ! grep -q 'ieee80211_regdom=' "$CMDLINE"; then COUNTRY=DE; fi # keep the Imager's country
NAME="$(get name)"
# no name in boxify.txt and none from Raspberry Pi Imager: boxify
if [ -z "$NAME" ] && [ "$(hostname)" = raspberrypi ]; then NAME=boxify; fi
AUDIO="$(get audio)"; AUDIO="${AUDIO:-hifiberry-dac}"
SETUP_PASSWORD="$(get setup_password)"; SETUP_PASSWORD="${SETUP_PASSWORD:-boxify-setup}"
READ_ONLY="$(get read_only)"; READ_ONLY="${READ_ONLY:-yes}"
SERVER="$(get server)"
BUTTONS="$(get buttons)"

# cloud-init (Raspberry Pi Imager settings) may still install packages:
# don't reboot in the middle of that.
for _ in $(seq 1 300); do
  [ "$(systemctl is-active cloud-final.service 2>/dev/null)" = activating ] || break
  sleep 2
done

# 1. data partition fills the card
src="$(findmnt -no SOURCE /data)"
if [ -n "$src" ]; then
  disk="/dev/$(lsblk -no pkname "$src")"
  part="$(cat "/sys/class/block/$(basename "$src")/partition")"
  growpart "$disk" "$part" && resize2fs "$src"
  echo "data partition: $(df -h /data | tail -1)"
else
  echo "WARNING: /data is not mounted"
fi

# 2. WLAN country (the WLAN stays blocked without one)
if [ -z "$COUNTRY" ]; then
  echo "WLAN country from Raspberry Pi Imager: $(grep -o 'ieee80211_regdom=[A-Z]*' "$CMDLINE")"
elif [[ "$COUNTRY" =~ ^[A-Z]{2}$ ]]; then
  cmdline_set cfg80211.ieee80211_regdom "$COUNTRY"
  iw reg set "$COUNTRY" || true
else
  echo "WARNING: invalid country '$COUNTRY'"
fi
rfkill unblock wifi || true

nmcli radio wifi on 2>/dev/null || true # off in Raspberry Pi OS until a country is set

# 3. name
if [ -n "$NAME" ]; then
  if [[ "$NAME" =~ ^[A-Za-z0-9-]{1,63}$ ]]; then
    hostnamectl set-hostname "$NAME"
    sed -i "s/^127\.0\.1\.1.*/127.0.1.1\t$NAME/" /etc/hosts
  else
    echo "WARNING: invalid name '$NAME', keeping $(hostname)"
  fi
fi

# 3b. SSH for developers: boxify-ssh.service applies ssh_key on every start
/usr/lib/boxify/ssh.sh || true # also run here, the service starts after this one

# 4. audio, agent config
MODE=firstboot BOX_NAME="$(hostname)" AUDIO="$AUDIO" SETUP_PASSWORD="$SETUP_PASSWORD" BUTTONS="$BUTTONS" \
  /usr/lib/boxify/provision.sh || echo "WARNING: provision failed (exit $?)"

# 4b. companion server in another network (in the home network the box
# finds it by itself)
if [ -n "$SERVER" ]; then
  if [[ "$SERVER" =~ ^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?/?$ ]] && [ ! -e /data/boxify/companion.json ]; then
    install -d -m 755 /data/boxify
    umask 077
    printf '{"url": "%s"}\n' "${SERVER%/}" > /data/boxify/companion.json
    umask 022
    echo "companion server: ${SERVER%/}"
  else
    echo "WARNING: server '$SERVER' ignored (want http://name:port, or already set)"
  fi
fi

# 5. done with cloud-init; read-only system from the next start
touch /etc/cloud/cloud-init.disabled 2>/dev/null || true
install -d /etc/systemd/system-generators # its generator still runs at every start otherwise
ln -sfn /dev/null /etc/systemd/system-generators/cloud-init-generator
if [ "$READ_ONLY" != no ]; then
  grep -q 'overlayroot=' "$CMDLINE" || sed -i 's/^/overlayroot=tmpfs:recurse=0 /' "$CMDLINE"
  echo "read-only system enabled"
fi
echo "cmdline: $(cat "$CMDLINE")"

rm -f /etc/boxify/firstboot
{ echo "== cloud-init (Raspberry Pi Imager settings)"; cloud-init status --long 2>&1 | head -20
  echo "ssh: $(systemctl is-enabled ssh.service 2>&1) / $(systemctl is-active ssh.service 2>&1); users: $(getent passwd 1000 | cut -d: -f1)"
  grep -E "enable_ssh|Enabling|ssh|WARNING|ERROR" /var/log/cloud-init.log 2>/dev/null | tail -20; } >> /data/boxify-firstboot.log 2>&1
cp /data/boxify-firstboot.log /boot/firmware/boxify-firstboot.log 2>/dev/null || true # readable on any computer
sync
echo "=== first boot done, rebooting"
systemctl reboot
