#!/usr/bin/env bash
# Build the boxify SD card image from Raspberry Pi OS Lite (64-bit).
#
#   sudo deploy/image/build.sh <boxify-agent linux/arm64 binary> <output dir>
#
# Needs an arm64 Linux host (CI: ubuntu-24.04-arm) with losetup, sfdisk,
# e2fsprogs, xz, jq, curl. Result: <output dir>/boxify-<version>-arm64.img.xz
#
# Layout: 1 boot (FAT, with boxify.txt) | 2 system (ext4, read-only at run
# time via overlayroot) | 3 data (ext4, label boxify-data, mounted at /data,
# grown to the card size on the first start).
set -euo pipefail

BASE_URL="https://downloads.raspberrypi.com/raspios_lite_arm64/images/raspios_lite_arm64-2026-12-18/2026-12-18-raspios-trixie-arm64-lite.img.xz"
BASE_SHA256="f825dceb1d0e3429b920a51cd21fb41a20d806e1f4c13290830c320729cc9ccf"
ROOT_EXTRA_MB=512   # added to the system partition for boxify's packages
DATA_MB=64          # initial data partition (grows on the first start)

AGENT="$(realpath "${1:?boxify-agent binary}")"
OUT="$(realpath -m "${2:?output dir}")"
REPO="$(cd "$(dirname "$0")/../.." && pwd)"
VERSION="${VERSION:-$("$AGENT" version 2>/dev/null || echo dev)}"
WORK="$(mktemp -d)"
R="$WORK/root"
LOOP=""

log() { printf '\033[1m[image]\033[0m %s\n' "$*"; }
trap 'printf "[image] error: line %s: %s\n" "$LINENO" "$BASH_COMMAND" >&2' ERR
[ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }
[ "$(uname -m)" = aarch64 ] || { echo "needs an arm64 host" >&2; exit 1; }

cleanup() {
  set +e
  for m in data boot/firmware dev/pts dev proc sys; do mountpoint -q "$R/$m" && umount "$R/$m"; done
  mountpoint -q "$R" && umount "$R"
  [ -n "$LOOP" ] && losetup -d "$LOOP"
  rm -rf "$WORK"
}
trap cleanup EXIT

# ------------------------------------------------------------------ base image
mkdir -p "$OUT" "$R"
CACHE="${CACHE_DIR:-$WORK}"
mkdir -p "$CACHE"
if ! echo "$BASE_SHA256  $CACHE/base.img.xz" | sha256sum -c --status 2>/dev/null; then
  log "downloading $(basename "$BASE_URL")"
  curl -fsSL -o "$CACHE/base.img.xz" "$BASE_URL"
  echo "$BASE_SHA256  $CACHE/base.img.xz" | sha256sum -c --quiet
fi
IMG="$WORK/boxify.img"
xz -dc "$CACHE/base.img.xz" > "$IMG"

# ------------------------------------------------------------------ partitions
log "partitions"
read -r P2_START P2_SIZE < <(sfdisk -J "$IMG" | jq -r '.partitiontable.partitions[1] | "\(.start) \(.size)"')
P2_SIZE=$(( P2_SIZE + ROOT_EXTRA_MB * 2048 ))
P3_START=$(( (P2_START + P2_SIZE + 2047) / 2048 * 2048 ))
P3_SIZE=$(( DATA_MB * 2048 ))
truncate -s $(( (P3_START + P3_SIZE) * 512 )) "$IMG"
echo ",$P2_SIZE" | sfdisk -q -N 2 "$IMG"
echo "$P3_START,$P3_SIZE,L" | sfdisk -q --append "$IMG"
LOOP="$(losetup -fP --show "$IMG")"
e2fsck -fy "${LOOP}p2" >/dev/null || true
resize2fs -p "${LOOP}p2" >/dev/null
mkfs.ext4 -q -L boxify-data -m 1 "${LOOP}p3"

mount "${LOOP}p2" "$R"
mount "${LOOP}p1" "$R/boot/firmware"
mkdir -p "$R/data"
mount "${LOOP}p3" "$R/data"
for m in dev dev/pts proc sys; do mount --bind "/$m" "$R/$m"; done

# chroot: no service starts, working DNS
printf '#!/bin/sh\nexit 101\n' > "$R/usr/sbin/policy-rc.d"; chmod 755 "$R/usr/sbin/policy-rc.d"
cp -a "$R/etc/resolv.conf" "$WORK/resolv.conf.orig" 2>/dev/null || true
rm -f "$R/etc/resolv.conf"; cat /etc/resolv.conf > "$R/etc/resolv.conf"
in_root() { chroot "$R" /usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin LANG=C.UTF-8 "$@"; }

# ------------------------------------------------------------------ boxify
log "provision (image mode)"
mkdir -p "$R/tmp/boxify/sounds"
install -m 755 "$AGENT" "$R/tmp/boxify/boxify-agent"
install -m 755 "$REPO/deploy/pi/provision.sh" "$REPO/deploy/pi/boxify-hostname" "$R/tmp/boxify/"
cp "$REPO"/sounds/*.wav "$R/tmp/boxify/sounds/"
in_root /usr/bin/env MODE=image /tmp/boxify/provision.sh
rm -rf "$R/tmp/boxify"

log "read-only system, first start"
in_root apt-get install -y -qq --no-install-recommends overlayroot cloud-guest-utils >/dev/null
# all kernels (Pi 3/4: initramfs8, Pi 5: initramfs_2712), not only the newest
in_root update-initramfs -u -k all >/dev/null
# not cp -a: that would hand /etc, /usr … to the CI runner's user
cp -r --preserve=mode,timestamps "$REPO/deploy/image/files/." "$R/"
chown -R root:root "$R/etc" "$R/usr/lib/boxify" "$R/usr/local/sbin"
install -d "$R/usr/lib/boxify"
install -m 755 "$REPO/deploy/pi/provision.sh" "$REPO/deploy/pi/boxify-hostname" "$R/usr/lib/boxify/"
ln -sf /usr/local/bin/boxify-agent "$R/usr/lib/boxify/boxify-agent"
ln -sfn /usr/share/boxify/sounds "$R/usr/lib/boxify/sounds"
touch "$R/etc/boxify/firstboot"
in_root systemctl enable -q boxify-firstboot.service boxify-bootlog.timer boxify-ssh.service

# Raspberry Pi OS ships with NetworkManager's WLAN radio off until a country
# is set in Raspberry Pi Imager; boxify sets the country itself.
nmstate="$R/var/lib/NetworkManager/NetworkManager.state"
mkdir -p "$(dirname "$nmstate")"
if [ -f "$nmstate" ] && grep -q '^WirelessEnabled=' "$nmstate"; then
  sed -i 's/^WirelessEnabled=.*/WirelessEnabled=true/' "$nmstate"
elif [ -f "$nmstate" ]; then
  sed -i '/^\[main\]/a WirelessEnabled=true' "$nmstate"
else
  printf '[main]\nNetworkingEnabled=true\nWirelessEnabled=true\n' > "$nmstate"
fi
log "NetworkManager state: $(tr '\n' ' ' < "$nmstate")"
if find "$R/etc" "$R/usr" -xdev -maxdepth 2 ! -user root -print -quit | grep -q .; then
  log "files not owned by root:"; find "$R/etc" "$R/usr" -xdev -maxdepth 2 ! -user root | head; exit 1
fi
in_root systemctl disable -q rpi-resize.service 2>/dev/null || true

# the data partition takes the space after the system: no root resize
sed -i -E 's/[[:space:]]+resize([[:space:]]|$)/\1/; s/[[:space:]]+init=[^[:space:]]*firstboot[^[:space:]]*//' "$R/boot/firmware/cmdline.txt"
# faster start: no kernel messages on the serial port (115200 baud) and the
# screen, no serial login
sed -i -E 's/(^|[[:space:]])console=serial0,[0-9]+//; s/^[[:space:]]+//' "$R/boot/firmware/cmdline.txt"
grep -qw quiet "$R/boot/firmware/cmdline.txt" || sed -i 's/$/ quiet/' "$R/boot/firmware/cmdline.txt"
grep -q 'LABEL=boxify-data' "$R/etc/fstab" || \
  printf 'LABEL=boxify-data  /data  ext4  defaults,noatime,commit=5  0  2\n' >> "$R/etc/fstab"
echo boxify > "$R/etc/hostname"
sed -i 's/^127\.0\.1\.1.*/127.0.1.1\tboxify/' "$R/etc/hosts"
install -m 644 "$REPO/deploy/image/boot/boxify.txt" "$R/boot/firmware/boxify.txt"
echo "$VERSION" > "$R/etc/boxify/image-version"

# checks
grep -q overlayroot <(in_root lsinitramfs /boot/firmware/initramfs8 2>/dev/null || true) \
  || { echo "overlayroot missing in initramfs8" >&2; exit 1; }
# boot partition read-only (a power cut leaves FAT dirty otherwise); the few
# writers (first start, diagnosis, boxify-rw, provision) remount it briefly
sed -i -E 's#^([^#[:space:]]+[[:space:]]+/boot/firmware[[:space:]]+vfat[[:space:]]+)defaults#\1defaults,ro#' "$R/etc/fstab"
grep -qE '[[:space:]]/boot/firmware[[:space:]]+vfat[[:space:]]+defaults,ro' "$R/etc/fstab" || { log "fstab: /boot/firmware not made read-only"; exit 1; }
# no check of the boot partition at every start (~2 s, in the boot path): it
# is read-only, only written for moments (first start, diagnosis, boxify-rw)
sed -i -E 's#^([^#[:space:]]+[[:space:]]+/boot/firmware[[:space:]]+vfat[[:space:]]+[^[:space:]]+[[:space:]]+[0-9]+[[:space:]]+)[0-9]+#\10#' "$R/etc/fstab"
log "cmdline: $(cat "$R/boot/firmware/cmdline.txt")"
log "rfkill state in image: $(for f in "$R"/var/lib/systemd/rfkill/*; do [ -e "$f" ] && printf '%s=%s ' "$(basename "$f")" "$(cat "$f")"; done)"
log "boot partition: $(find "$R/boot/firmware" -maxdepth 1 \( -name '*.txt' -o -name user-data -o -name meta-data -o -name network-config \) -printf '%f ')"
log "cloud-init defaults: $(grep -hE '^(hostname|users|- name)' "$R/boot/firmware/user-data" 2>/dev/null | tr '\n' ' ')"

# diagnostics: what blocks or configures the WLAN on first boot
{
  echo "== files mentioning rfkill"
  grep -rIl rfkill "$R/usr/lib/raspberrypi-sys-mods" "$R/usr/lib/systemd/system" "$R/etc/systemd" \
    "$R/usr/lib/udev/rules.d" "$R/etc/udev" "$R/etc/profile.d" "$R/usr/lib/python3/dist-packages/cloudinit" \
    "$R/usr/lib/python3/dist-packages/cloudinit/config" "$R/usr/share/initramfs-tools" "$R/etc/NetworkManager" 2>/dev/null | sed "s|^$R||"
  echo "== network-config (boot)"; grep -v '^\s*#' "$R/boot/firmware/network-config" | grep .
  echo "== user-data (boot)"; grep -v '^\s*#' "$R/boot/firmware/user-data" | grep .
  echo "== cloudinit rpi module"; grep -rn -B3 -A8 rfkill "$R"/usr/lib/python3/dist-packages/cloudinit/config/cc_raspberry* 2>/dev/null | head -60
} > "$OUT/image-diag.txt" 2>&1 || true
sed 's/^/[diag] /' "$OUT/image-diag.txt"

# ------------------------------------------------------------------ finish
in_root apt-get clean
rm -rf "$R"/var/lib/apt/lists/* "$R/usr/sbin/policy-rc.d"
rm -f "$R/etc/resolv.conf"
[ -e "$WORK/resolv.conf.orig" ] || [ -L "$WORK/resolv.conf.orig" ] && cp -a "$WORK/resolv.conf.orig" "$R/etc/resolv.conf"
log "system: $(df -h "$R" | tail -1 | awk '{print $3 " used, " $4 " free"}')"
for m in data boot/firmware dev/pts dev proc sys; do umount "$R/$m"; done
umount "$R"
e2fsck -fy "${LOOP}p2" >/dev/null || true
e2fsck -fy "${LOOP}p3" >/dev/null || true
losetup -d "$LOOP"; LOOP=""

NAME="boxify-${VERSION}-arm64.img"
log "compressing $NAME.xz"
xz -T0 -6 -c "$IMG" > "$OUT/$NAME.xz"
(cd "$OUT" && sha256sum "$NAME.xz" > "$NAME.xz.sha256")
log "done: $OUT/$NAME.xz ($(du -h "$OUT/$NAME.xz" | cut -f1))"
