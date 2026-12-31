# Boot time

Target (SPEC §1): power on → ready sound in ≤ 25 s with a known WLAN.

## Measured (Raspberry Pi 3B, SD image, read-only, 2026-12-31)

Seconds after the kernel starts (the firmware before it adds a few seconds).

| Milestone | Before | After |
|---|---|---|
| systemd queues the boot (generators done) | 11.2 | 7.9 |
| `sysinit.target` | 18.9 | 12.7 |
| NetworkManager up | 26.8 | 15.2 |
| WLAN connected | 29.1 | 17.2 |
| clock synced | 29.2 | 17.4 |
| Spotify login (go-librespot) | 31.4 | 19.4–19.9 |
| **ready sound** | **31.7** | **19.7–20.2** |

What made the difference:

- **netplan (~6 s):** Raspberry Pi OS lets NetworkManager run `netplan generate` at every start, which also reloads systemd. On the read-only system `/run` is empty at every start, so this happened every time. The image keeps its WLANs as NetworkManager keyfiles in `/data/network`, so the first start diverts `netplan generate` to a no-op (only when netplan has no config of its own; the script variant on a plain Raspberry Pi OS keeps netplan, it stores WLANs through it).
- **systemd generators (~2 s, and again at every reload):** `rpi-swap-generator` alone took ~1.3 s. Masked: swap/zram (no swap on the box), cloud-init (after the first start), GPT, TPM, hibernation.
- **Boot partition check (~0.5–2 s in the boot path):** the FAT partition is read-only and only written for moments, so it is no longer checked at every start. `/data` is still checked (power cuts).
- **Smaller ones:** no serial console and `quiet` on the kernel command line; no graphics driver, camera or display probing in `config.txt`; `multi-user.target` instead of `graphical.target` (no udisks2); keyboard/console setup, `e2scrub_reap`, `sshswitch`, `userconfig` off; `boxify-ssh` (developers only) at idle priority.
- **Agent:** checks for the Spotify session every 250 ms (was 2 s) until the first login, so the ready sound follows the login right away.

Not the bottleneck: WLAN (connect + DHCP ~1.5 s), NTP (< 1 s after the WLAN), go-librespot login (~2.5 s on a Pi 3). Tried without a measurable effect: removing NetworkManager's unused device plugins.

## Measuring

```sh
systemd-analyze                       # kernel + userspace until multi-user.target
journalctl -b -o short-monotonic | grep -E 'Activation: successful|Initial clock|authenticated AP|spotify session ready'
systemd-analyze critical-chain go-librespot.service
```
