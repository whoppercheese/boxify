#!/usr/bin/env bash
# Boot the image twice in an emulated Raspberry Pi 3 (QEMU raspi3b) and keep
# the serial console logs: first start (boxify-firstboot, reboots) and the
# read-only start after it (the image itself has no serial console; the test
# adds one). No WLAN, sound or USB reader in the emulator –
# this checks that the system comes up and boxify starts.
#
#   sudo deploy/image/boot-test.sh <image.img.xz> <log dir>
set -euo pipefail
IMG_XZ="$(realpath "${1:?image.img.xz}")"
LOGS="$(realpath -m "${2:?log dir}")"
WORK="$(mktemp -d)"
LOOP=""
log() { printf '\033[1m[boot-test]\033[0m %s\n' "$*"; }
cleanup() { set +e; mountpoint -q "$WORK/boot" && umount "$WORK/boot"; [ -n "$LOOP" ] && losetup -d "$LOOP"; rm -rf "$WORK"; }
trap cleanup EXIT
mkdir -p "$LOGS" "$WORK/boot"

IMG="$WORK/sd.img"
xz -dc "$IMG_XZ" > "$IMG"
qemu-img resize -q -f raw "$IMG" 8G # the emulated SD card needs a power-of-two size

bootfiles() { # copy kernel, dtb, initramfs and cmdline from the boot partition
  LOOP="$(losetup -fP --show "$IMG")"
  mount -o ro "${LOOP}p1" "$WORK/boot"
  cp "$WORK/boot/kernel8.img" "$WORK/boot/bcm2710-rpi-3-b.dtb" "$WORK/boot/initramfs8" "$WORK/"
  CMDLINE="$(tr -d '\n' < "$WORK/boot/cmdline.txt")"
  umount "$WORK/boot"; losetup -d "$LOOP"; LOOP=""
}

run() { # run <name> <seconds>
  log "boot $1: $CMDLINE"
  timeout --foreground "$2" qemu-system-aarch64 -M raspi3b -m 1G -smp 4 -nographic -no-reboot \
    -kernel "$WORK/kernel8.img" -dtb "$WORK/bcm2710-rpi-3-b.dtb" -initrd "$WORK/initramfs8" \
    -drive "file=$IMG,if=sd,format=raw" \
    -append "$CMDLINE console=ttyAMA0,115200 loglevel=6 earlycon=pl011,0x3f201000 systemd.journald.forward_to_console=1 systemd.log_color=0" \
    -serial "file:$LOGS/$1.log" -serial "file:$LOGS/$1.uart1.log" -monitor none </dev/null 2> "$LOGS/$1.qemu.txt" || true
  log "boot $1 ended ($(wc -l < "$LOGS/$1.log") lines, uart1 $(wc -l < "$LOGS/$1.uart1.log") lines)"
  if [ -s "$LOGS/$1.qemu.txt" ]; then log "qemu: $(head -c 2000 "$LOGS/$1.qemu.txt")"; fi
  file "$WORK/kernel8.img" || true
}

bootfiles
run first 1500
grep -q "first boot done" "$LOGS/first.log" || { log "FAIL: first start did not finish"; tail -60 "$LOGS/first.log"; exit 1; }

bootfiles
case "$CMDLINE" in *overlayroot=tmpfs*) ;; *) log "FAIL: read-only system not enabled"; exit 1 ;; esac
run second 480

ok=1
check() { if grep -qE "$2" "$LOGS/second.log"; then log "ok: $1"; else log "FAIL: $1"; ok=0; fi; }
check "boxify-agent started" 'boxify-agent started'
check "data partition mounted" 'Mounted data\.mount|Mounted .*/data'
check "go-librespot running" 'go-librespot.*(running|api server listening)|Started go-librespot'
if grep -qE 'emergency mode|Dependency failed|Failed to mount|Kernel panic' "$LOGS/second.log"; then
  log "FAIL: errors during boot"; ok=0
fi
grep -nE 'emergency|Dependency failed|Failed|overlayroot|boxify|data\.mount|wlan|NetworkManager.*(error|warn)' "$LOGS/second.log" | head -80
[ "$ok" = 1 ] || exit 1
log "passed"
