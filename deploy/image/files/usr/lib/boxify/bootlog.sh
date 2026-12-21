#!/bin/bash
# Write a diagnosis to the boot partition (readable on any computer) when the
# box is not online – then SSH and the web UI can't be used to look inside –
# or when debug=yes is set in boxify.txt. Runs ~2.5 min after each start.
CFG=/boot/firmware/boxify.txt
OUT=/boot/firmware/boxify-log.txt
debug="$(sed -n 's/^[[:space:]]*debug[[:space:]]*=[[:space:]]*//p' "$CFG" 2>/dev/null | tail -1 | tr -d '\r ')"
state="$(nmcli -t -f DEVICE,STATE,CONNECTION device status 2>/dev/null | grep '^wlan0:' | cut -d: -f2-)"
case "$state" in connected:*) [ "$state" != connected:boxify-setup ] && [ "$debug" != yes ] && exit 0 ;; esac
{
  echo "boxify diagnosis $(date -Is), image $(cat /etc/boxify/image-version 2>/dev/null), up $(cut -d' ' -f1 /proc/uptime)s"
  echo "cmdline: $(cat /proc/cmdline)"
  echo; echo "== mounts"; for m in / /data /boot/firmware; do findmnt -no TARGET,SOURCE,FSTYPE,OPTIONS "$m"; done; df -h / /data
  echo; echo "== network"; nmcli device status; nmcli -t -f NAME,TYPE,AUTOCONNECT,ACTIVE connection show; nmcli radio; rfkill list; iw reg get | head -3
  echo; echo "== failed units"; systemctl --failed --no-legend
  echo; echo "== boxify-agent, NetworkManager"
  journalctl -b --no-pager -o short-monotonic -u boxify-agent -u NetworkManager -u go-librespot -u boxify-firstboot | tail -250
  echo; echo "== whole boot (errors and warnings)"
  journalctl -b --no-pager -o short-monotonic -p warning | tail -150
} > /run/boxify-log.txt 2>&1
mount -o remount,rw /boot/firmware || exit 1 # read-only in fstab
cp /run/boxify-log.txt "$OUT"
sync
mount -o remount,ro /boot/firmware
