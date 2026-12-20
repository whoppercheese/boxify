#!/bin/bash
# First start of a boxify SD card: grow the data partition, apply
# /boot/firmware/boxify.txt, make the system read-only and reboot.
# Runs once (boxify-firstboot.service, marker /etc/boxify/firstboot).
set -uo pipefail
exec > >(tee -a /data/boxify-firstboot.log) 2>&1
echo "=== boxify first boot $(date -Is)"

CFG=/boot/firmware/boxify.txt
CMDLINE=/boot/firmware/cmdline.txt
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
SSH_KEY="$(get ssh_key)"; SSH_USER="$(get ssh_user)"; SSH_USER="${SSH_USER:-pi}"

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

# 3b. SSH for developers (Raspberry Pi Imager offers no settings for own images)
if [ -n "$SSH_KEY" ]; then
  if ! [[ "$SSH_USER" =~ ^[a-z][a-z0-9-]{0,31}$ ]]; then
    echo "WARNING: invalid ssh_user '$SSH_USER', SSH not set up"
  elif ! [[ "$SSH_KEY" =~ ^(ssh-(ed25519|rsa)|ecdsa-sha2-nistp(256|384|521)|sk-[a-z0-9@.-]+)\ [A-Za-z0-9+/=]+ ]]; then
    echo "WARNING: ssh_key does not look like a public key, SSH not set up"
  else
    groups=""; for g in adm audio video input netdev sudo; do getent group "$g" >/dev/null && groups="$groups${groups:+,}$g"; done
    id "$SSH_USER" >/dev/null 2>&1 || useradd -m -s /bin/bash -G "$groups" "$SSH_USER"
    echo "$SSH_USER ALL=(ALL) NOPASSWD:ALL" > "/etc/sudoers.d/010_boxify-$SSH_USER"; chmod 440 "/etc/sudoers.d/010_boxify-$SSH_USER"
    home="$(getent passwd "$SSH_USER" | cut -d: -f6)"
    install -d -m 700 -o "$SSH_USER" -g "$SSH_USER" "$home/.ssh"
    grep -qxF "$SSH_KEY" "$home/.ssh/authorized_keys" 2>/dev/null || echo "$SSH_KEY" >> "$home/.ssh/authorized_keys"
    chown "$SSH_USER:$SSH_USER" "$home/.ssh/authorized_keys"; chmod 600 "$home/.ssh/authorized_keys"
    # keys only, no passwords
    printf 'PasswordAuthentication no\nKbdInteractiveAuthentication no\n' > /etc/ssh/sshd_config.d/10-boxify.conf
    systemctl enable -q ssh.service
    echo "SSH enabled for $SSH_USER (key login only)"
  fi
fi

# 4. audio, agent config
MODE=firstboot BOX_NAME="$(hostname)" AUDIO="$AUDIO" SETUP_PASSWORD="$SETUP_PASSWORD" \
  /usr/lib/boxify/provision.sh || echo "WARNING: provision failed (exit $?)"

# 5. done with cloud-init; read-only system from the next start
touch /etc/cloud/cloud-init.disabled 2>/dev/null || true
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
