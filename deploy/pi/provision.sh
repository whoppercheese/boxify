#!/usr/bin/env bash
# Turn a fresh Raspberry Pi OS Lite (64-bit) into a boxify box.
#
# Run as root on the Pi, from a directory that contains:
#   boxify-agent        (linux/arm64 build)
#   sounds/*.wav
#   provision.sh        (this file)
#
# Safe to run again (idempotent). Settings via environment variables:
#   MODE              live      on a running Pi (default)
#                     image     inside the SD image build (chroot): no service
#                               (re)starts, cloud-init stays for the first boot
#                     firstboot on the box's first boot: offline, only configs
#   BOX_NAME          device name in Spotify / logs         (default: hostname)
#   AUDIO             hifiberry-dac | usb | headphones       (default: hifiberry-dac)
#   ALSA_CARD         ALSA card name for AUDIO=usb          (default: detected)
#   BUTTONS           GPIO buttons, e.g. "vol_up:17,vol_down:27,next:22",
#                     "default" or "none" (see docs/HARDWARE.md#buttons)
#                                                            (default: keep the current ones)
#   READER_DEVICE     /dev/input/by-id/...-event-kbd         (default: auto, found by the agent)
#   SETUP_PASSWORD    password of the setup WLAN, 8+ chars   (default: boxify-setup)
#   GO_LIBRESPOT_VERSION                                     (default: below)
#   DATA_DIR          persistent data                        (default: /data)
#   REBOOT=1          reboot at the end if needed (live)
set -euo pipefail

MODE="${MODE:-live}"
GO_LIBRESPOT_VERSION="${GO_LIBRESPOT_VERSION:-0.10.8}"
if [ "$MODE" = image ]; then BOX_NAME="${BOX_NAME:-boxify}"; else BOX_NAME="${BOX_NAME:-$(hostname)}"; fi
SETUP_PASSWORD="${SETUP_PASSWORD:-boxify-setup}"
READER_DEVICE="${READER_DEVICE:-auto}"
AUDIO="${AUDIO:-hifiberry-dac}"
BUTTONS="${BUTTONS:-}"
DATA_DIR="${DATA_DIR:-/data}"
SRC="$(cd "$(dirname "$0")" && pwd)"
CONFIG_TXT=/boot/firmware/config.txt
# the boxify image mounts the boot partition read-only
if [ "$MODE" = live ] && findmnt -no OPTIONS /boot/firmware 2>/dev/null | grep -qE '(^|,)ro(,|$)'; then
  mount -o remount,rw /boot/firmware && trap 'mount -o remount,ro /boot/firmware 2>/dev/null || true' EXIT
fi
NEEDS_REBOOT=0

log() { printf '\033[1m[boxify]\033[0m %s\n' "$*"; }
trap 'printf "[boxify] error: line %s: %s\n" "$LINENO" "$BASH_COMMAND" >&2' ERR
die() { printf '[boxify] error: %s\n' "$*" >&2; exit 1; }

case "$MODE" in live|image|firstboot) ;; *) die "unknown MODE=$MODE" ;; esac
if [ ${#SETUP_PASSWORD} -lt 8 ] || [ ${#SETUP_PASSWORD} -gt 63 ]; then die "SETUP_PASSWORD needs 8..63 characters"; fi
case "$BOX_NAME" in *[!A-Za-z0-9-]*|"") die "BOX_NAME may only contain letters, digits and -" ;; esac
[ "$(id -u)" = 0 ] || die "run as root"
[ "$(uname -m)" = aarch64 ] || die "needs a 64-bit OS (uname -m = $(uname -m))"
[ -x "$SRC/boxify-agent" ] || die "boxify-agent binary missing next to provision.sh"
[ -f "$SRC/boxify-hostname" ] || die "boxify-hostname missing next to provision.sh"
[ -f "$CONFIG_TXT" ] || CONFIG_TXT=/boot/config.txt

# --------------------------------------------------------------- packages
# Restarting go-librespot stops the music: only do it when its binary,
# config, unit or the audio config changed.
librespot_fingerprint() { # missing files (fresh install) must not abort
  { cat /usr/local/bin/go-librespot "$DATA_DIR/go-librespot/config.yml" \
        /etc/systemd/system/go-librespot.service /etc/asound.conf 2>/dev/null || true; } | sha256sum
}
LIBRESPOT_BEFORE="$(librespot_fingerprint)"

if [ "$MODE" != firstboot ]; then
  log "packages"
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  pkgs=(alsa-utils curl ca-certificates libvorbis0a libvorbisfile3 libogg0 avahi-daemon network-manager dnsmasq-base iw rfkill)
  if apt-cache show libasound2t64 >/dev/null 2>&1; then pkgs+=(libasound2t64); else pkgs+=(libasound2); fi
  apt-get install -y -qq --no-install-recommends "${pkgs[@]}" >/dev/null
fi

# --------------------------------------------------------------- users and dirs
id boxify >/dev/null 2>&1 || useradd --system --home-dir "$DATA_DIR/go-librespot" --shell /usr/sbin/nologin --groups audio boxify
install -d -m 755 "$DATA_DIR"
install -d -m 750 -o boxify -g boxify "$DATA_DIR/go-librespot" "$DATA_DIR/go-librespot/cache"
install -d -m 755 "$DATA_DIR/boxify" /etc/boxify /usr/share/boxify/sounds

# --------------------------------------------------------------- go-librespot
current="$(/usr/local/bin/go-librespot --version 2>/dev/null || true)"
if [ "$MODE" != firstboot ] && ! printf '%s' "$current" | grep -q "$GO_LIBRESPOT_VERSION"; then
  log "go-librespot $GO_LIBRESPOT_VERSION"
  tmp="$(mktemp -d)"
  curl -fsSL -o "$tmp/gl.tgz" "https://github.com/devgianlu/go-librespot/releases/download/v${GO_LIBRESPOT_VERSION}/go-librespot_linux_arm64.tar.gz"
  tar -xzf "$tmp/gl.tgz" -C "$tmp"
  install -m 755 "$tmp/go-librespot" /usr/local/bin/go-librespot
  rm -rf "$tmp"
fi
if ldd /usr/local/bin/go-librespot | grep -q "not found"; then
  ldd /usr/local/bin/go-librespot | grep "not found" >&2
  die "go-librespot is missing libraries"
fi

cat > "$DATA_DIR/go-librespot/config.yml" <<EOF
# managed by boxify provision.sh – changes are overwritten
device_name: ${BOX_NAME}
device_type: speaker
log_level: info
zeroconf_enabled: false
credentials:
  type: device_auth
server:
  enabled: true
  address: 127.0.0.1
  port: 3678
audio_backend: alsa
audio_device: default
bitrate: 160
external_volume: false
initial_volume: 5
volume_steps: 100
disable_autoplay: true
prefer_firewall_friendly_ports: true
cache:
  enabled: true
  dir: ${DATA_DIR}/go-librespot/cache
  size_limit: 1GB
search:
  enabled: true
metadata:
  enabled: true
EOF
chown boxify:boxify "$DATA_DIR/go-librespot/config.yml"

# --------------------------------------------------------------- buttons
# Each button becomes a media key (gpio-key overlay); the agent maps the keys
# to commands. A bad entry is skipped, so a typo in boxify.txt can't stop the
# first boot.
BUTTON_LINES=""
case "$BUTTONS" in
  "") # keep the buttons of an earlier run (an update without BUTTONS= must not remove them)
    BUTTON_LINES="$(sed -n '/^# boxify begin$/,/^# boxify end$/{/^dtoverlay=gpio-\(key\|shutdown\),/p}' "$CONFIG_TXT" 2>/dev/null || true)"
    [ -z "$BUTTON_LINES" ] || BUTTON_LINES=$'\n'"$BUTTON_LINES"
    ;;
  none) BUTTONS="" ;;
  default) BUTTONS="vol_up:17,vol_down:27,next:22,prev:23,play_pause:24" ;;
esac
IFS=', ' read -r -a button_list <<< "$BUTTONS"
for b in "${button_list[@]}"; do
  [ -n "$b" ] || continue
  name="${b%%:*}" pin="${b#*:}"
  case "$name" in
    vol_up) code=115 ;; vol_down) code=114 ;; next) code=163 ;; prev) code=165 ;;
    play_pause) code=164 ;; stop) code=166 ;; power) code="" ;;
    *) log "WARNING: buttons: unknown function '$name' (skipped)"; continue ;;
  esac
  if ! [[ "$pin" =~ ^[0-9]+$ ]] || [ "$pin" -lt 2 ] || [ "$pin" -gt 27 ]; then
    log "WARNING: buttons: '$b' needs a GPIO number 2..27 (skipped)"; continue
  fi
  if [ "$AUDIO" = hifiberry-dac ] && [[ " 18 19 20 21 " == *" $pin "* ]]; then
    log "WARNING: buttons: GPIO $pin is used by the sound board (skipped)"; continue
  fi
  if [ "$name" = power ]; then
    [ "$pin" = 3 ] || log "WARNING: buttons: only a power button on GPIO 3 can switch the box on again"
    BUTTON_LINES+=$'\n'"dtoverlay=gpio-shutdown,gpio_pin=$pin"
  else
    BUTTON_LINES+=$'\n'"dtoverlay=gpio-key,gpio=$pin,keycode=$code,label=$name"
  fi
  log "button: $name on GPIO $pin"
done

# --------------------------------------------------------------- audio
log "audio: $AUDIO"
set_block() { # replace the boxify block in config.txt
  local body="$1" tmp
  tmp="$(mktemp)"
  sed '/^# boxify begin$/,/^# boxify end$/d' "$CONFIG_TXT" > "$tmp"
  printf '# boxify begin\n%s%s\n# boxify end\n' "$body" "$BUTTON_LINES" >> "$tmp"
  if ! cmp -s "$tmp" "$CONFIG_TXT"; then
    cp "$CONFIG_TXT" "$CONFIG_TXT.bak-boxify"
    cat "$tmp" > "$CONFIG_TXT"
    NEEDS_REBOOT=1
  fi
  rm -f "$tmp"
}
boot_opts=$'[all]\nboot_delay=0\ndisable_splash=1\ndtoverlay=disable-bt'
case "$AUDIO" in
  hifiberry-dac)
    set_block "$boot_opts"$'\ndtparam=audio=off\ndtoverlay=hifiberry-dac'
    ALSA_CARD="${ALSA_CARD:-sndrpihifiberry}"
    # the overlay must not be overridden by the default onboard audio line
    sed -i 's/^dtparam=audio=on/#dtparam=audio=on (disabled by boxify)/' "$CONFIG_TXT"
    ;;
  usb)
    set_block "$boot_opts"$'\ndtparam=audio=off'
    usb_card() { aplay -l 2>/dev/null | sed -n 's/^card [0-9]*: \([^ ]*\) .*USB.*/\1/p' | head -1; }
    if [ -z "${ALSA_CARD:-}" ]; then
      for _ in 1 2 3 4 5 6 7 8 9 10; do ALSA_CARD="$(usb_card)"; [ -n "$ALSA_CARD" ] && break; sleep 1; done
    fi
    [ -n "$ALSA_CARD" ] || die "no USB sound card found (set ALSA_CARD)"
    ;;
  headphones)
    set_block "$boot_opts"
    ALSA_CARD="${ALSA_CARD:-Headphones}"
    ;;
  *) die "unknown AUDIO=$AUDIO" ;;
esac
# headless: no graphics driver, no camera/display probing at boot
config_before="$(sha256sum < "$CONFIG_TXT")"
sed -i -E 's/^(dtoverlay=vc4-kms-v3d.*|max_framebuffers=.*)$/#\1 (disabled by boxify)/; s/^(camera_auto_detect|display_auto_detect)=1$/\1=0/' "$CONFIG_TXT"
[ "$(sha256sum < "$CONFIG_TXT")" = "$config_before" ] || NEEDS_REBOOT=1

# dmix: go-librespot and the status sounds share the device
cat > /etc/asound.conf <<EOF
# managed by boxify provision.sh
pcm.!default {
  type plug
  slave.pcm "boxifymix"
}
pcm.boxifymix {
  type dmix
  ipc_key 4711
  ipc_perm 0666
  slave {
    pcm "hw:CARD=${ALSA_CARD},DEV=0"
    rate 44100
    format S16_LE
    channels 2
    period_size 1024
    buffer_size 8192
  }
}
ctl.!default {
  type hw
  card ${ALSA_CARD}
}
EOF

# --------------------------------------------------------------- network
# Setup hotspot: answer every DNS name with the box, so phones show the
# setup page by themselves after joining "boxify-setup".
install -d /etc/NetworkManager/dnsmasq-shared.d
echo "address=/#/10.42.0.1" > /etc/NetworkManager/dnsmasq-shared.d/boxify-captive.conf

# timesyncd backs off while there is no network and may wait half a minute
# after the WLAN is up. Kick it as soon as a connection comes up, so
# go-librespot (which waits for the clock) starts right away.
install -d /etc/NetworkManager/dispatcher.d
cat > /etc/NetworkManager/dispatcher.d/50-boxify-timesync <<'EOF'
#!/bin/sh
case "$2" in
  up|connectivity-change)
    if [ "$(timedatectl show -p NTPSynchronized --value)" != "yes" ]; then
      systemctl restart systemd-timesyncd
    fi ;;
esac
EOF
chmod 755 /etc/NetworkManager/dispatcher.d/50-boxify-timesync

# --------------------------------------------------------------- reader
# "auto": the agent finds the USB reader itself and keeps looking, so it may
# also be plugged in later.
log "rfid reader: $READER_DEVICE"

# --------------------------------------------------------------- boxify-agent
log "boxify-agent $("$SRC/boxify-agent" version)"
# (on the image, SRC=/usr/lib/boxify links to the installed files)
cmp -s "$SRC/boxify-agent" /usr/local/bin/boxify-agent || install -m 755 "$SRC/boxify-agent" /usr/local/bin/boxify-agent
if [ "$(realpath "$SRC/sounds")" != /usr/share/boxify/sounds ]; then cp "$SRC"/sounds/*.wav /usr/share/boxify/sounds/; fi
if [ ! -f /etc/boxify/agent.yaml ] || grep -q '^# managed by boxify' /etc/boxify/agent.yaml; then
  cat > /etc/boxify/agent.yaml <<EOF
# managed by boxify provision.sh – remove this line to keep local changes
box_name: ${BOX_NAME}
data_dir: ${DATA_DIR}/boxify
listen: ":80"
librespot:
  url: http://127.0.0.1:3678
  state_file: ${DATA_DIR}/go-librespot/state.json
  state_owner: boxify
  restart_command: [systemctl, restart, go-librespot]
reader:
  type: evdev
  device: ${READER_DEVICE}
sounds:
  dir: /usr/share/boxify/sounds
  command: [aplay, -q, -D, default]
shutdown_command: [systemctl, poweroff]
rename_command: [/usr/local/sbin/boxify-hostname]
network:
  enabled: true
  interface: wlan0
  setup_ssid: boxify-setup
  setup_password: ${SETUP_PASSWORD}
  grace_seconds: 45
EOF
fi

# --------------------------------------------------------------- services
log "services"
cat > /etc/systemd/system/go-librespot.service <<EOF
[Unit]
Description=go-librespot (Spotify) for boxify
# TLS needs a correct clock: the Pi has no RTC, so wait for NTP.
After=time-sync.target sound.target
Wants=time-sync.target

[Service]
User=boxify
Group=audio
Environment=HOME=${DATA_DIR}/go-librespot
ExecStart=/usr/local/bin/go-librespot --config_dir ${DATA_DIR}/go-librespot
Restart=always
RestartSec=3
Nice=-5

[Install]
WantedBy=multi-user.target
EOF
# Renaming in the web UI: the name lives on the data partition and is
# applied early at every start (the system may be read-only).
sed "s#^DATA_DIR=.*#DATA_DIR=\"\${DATA_DIR:-$DATA_DIR}\"#" "$SRC/boxify-hostname" > /usr/local/sbin/boxify-hostname.new
chmod 755 /usr/local/sbin/boxify-hostname.new && mv /usr/local/sbin/boxify-hostname.new /usr/local/sbin/boxify-hostname
cat > /etc/systemd/system/boxify-hostname.service <<EOF
[Unit]
Description=boxify: apply the box name kept on the data partition
DefaultDependencies=no
After=local-fs.target
Before=network-pre.target avahi-daemon.service NetworkManager.service go-librespot.service boxify-agent.service
Wants=network-pre.target
ConditionPathExists=${DATA_DIR}/boxify/hostname

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/boxify-hostname --boot

[Install]
WantedBy=sysinit.target
EOF
cat > /etc/systemd/system/boxify-agent.service <<EOF
[Unit]
Description=boxify agent (RFID cards, playback control, web UI)
After=sound.target NetworkManager.service
Wants=go-librespot.service

[Service]
ExecStart=/usr/local/bin/boxify-agent -config /etc/boxify/agent.yaml
Restart=always
RestartSec=2

[Install]
WantedBy=multi-user.target
EOF
# Raspberry Pi OS applies the Imager settings with cloud-init on the first
# boot. Afterwards it only costs boot time. (The image keeps it for the first
# boot; boxify-firstboot turns it off.)
if [ "$MODE" = live ] && [ -d /etc/cloud ] && [ ! -e /etc/cloud/cloud-init.disabled ]; then
  touch /etc/cloud/cloud-init.disabled
  log "disabled cloud-init (first boot is done)"
fi
if [ -e /etc/cloud/cloud-init.disabled ]; then
  install -d /etc/systemd/system-generators
  ln -sfn /dev/null /etc/systemd/system-generators/cloud-init-generator
fi

[ "$MODE" = image ] || systemctl daemon-reload
systemctl enable -q systemd-timesyncd systemd-time-wait-sync go-librespot boxify-agent avahi-daemon boxify-hostname

# Not needed on a music box; each saves boot time or SD writes.
systemctl set-default multi-user.target >/dev/null 2>&1 || true # no desktop target (udisks2 …)
for unit in bluetooth.service hciuart.service triggerhappy.service triggerhappy.socket \
            keyboard-setup.service console-setup.service e2scrub_reap.service \
            sshswitch.service userconfig.service udisks2.service \
            ModemManager.service NetworkManager-wait-online.service dphys-swapfile.service \
            apt-daily.timer apt-daily-upgrade.timer man-db.timer e2scrub_all.timer \
            rpi-eeprom-update.service cups.service cups-browsed.service; do
  if systemctl list-unit-files "$unit" >/dev/null 2>&1 && systemctl is-enabled -q "$unit" 2>/dev/null; then
    if [ "$MODE" = live ]; then systemctl disable -q --now "$unit" 2>/dev/null || true; else systemctl disable -q "$unit" 2>/dev/null || true; fi
    log "disabled $unit"
  fi
done

# systemd generators run at every start (and at every reload): these only
# cost time here – swap (none on a read-only box), GPT, TPM, hibernation.
install -d /etc/systemd/system-generators
for g in rpi-swap-generator zram-generator systemd-gpt-auto-generator \
         systemd-tpm2-generator systemd-hibernate-resume-generator; do
  ln -sfn /dev/null "/etc/systemd/system-generators/$g"
done

# NetworkManager in Raspberry Pi OS runs "netplan generate" at every start,
# which also reloads systemd: ~6 s on a Pi 3. The image keeps its WLANs as
# NetworkManager keyfiles in /data/network, so netplan isn't needed there –
# unless it has a config of its own (e.g. a WLAN from cloud-init). The script
# variant on a plain Raspberry Pi OS stores WLANs through netplan: keep it.
if [ "$MODE" = firstboot ] && grep -qs '^path=/data/network' /etc/NetworkManager/conf.d/boxify.conf \
   && [ -x /usr/sbin/netplan ] && ! ls /etc/netplan/*.yaml >/dev/null 2>&1; then
  divert() { # divert <file> <replacement script>: the original stays as <file>.boxify-orig
    [ -e "$1" ] || [ -e "$1.boxify-orig" ] || return 0
    dpkg-divert --quiet --local --rename --divert "$1.boxify-orig" --add "$1"
    printf '%s\n' "$2" > "$1"; chmod 755 "$1"
  }
  # the systemd generator (a link to it) and what NetworkManager calls
  divert /usr/libexec/netplan/generate $'#!/bin/sh\n# boxify: netplan is not used (NetworkManager keyfiles in /data/network)\nexit 0'
  divert /usr/sbin/netplan $'#!/bin/sh\n# boxify: skip "netplan generate" (NetworkManager runs it at every start)\n[ "$1" = generate ] && exit 0\nexec /usr/sbin/netplan.boxify-orig "$@"'
  log "netplan skipped (WLANs are NetworkManager keyfiles)"
fi

if [ "$MODE" != live ]; then
  log "done ($MODE)"
  exit 0
fi

if [ "$(librespot_fingerprint)" != "$LIBRESPOT_BEFORE" ] || ! systemctl is-active -q go-librespot; then
  systemctl restart go-librespot
else
  log "go-librespot unchanged, keeps playing"
fi
systemctl restart boxify-agent

log "done. Web UI: http://${BOX_NAME}.local/"
if [ "$NEEDS_REBOOT" = 1 ]; then
  log "boot config changed – reboot needed"
  [ "${REBOOT:-0}" = 1 ] && systemctl reboot
fi
exit 0
