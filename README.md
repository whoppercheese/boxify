# boxify

**RFID music box for kids, built on a Raspberry Pi.** Put a card on the box and it plays an album, audiobook or playlist from Spotify. Put it on again to pause. That's it.

> **Status: in development.** Nothing is released yet. The design is in [docs/SPEC.md](docs/SPEC.md).

## Why

Boxes like the Phoniebox work, but Spotify support tends to break: several logins, outdated players, a wrong clock after months in a drawer. boxify keeps it small:

- **Plays on its own, anywhere with internet.** Home WLAN, grandparents' WLAN, a phone hotspot. No server or VPN needed.
- **One Spotify login** via [go-librespot](https://github.com/devgianlu/go-librespot), no Mopidy/MPD/PHP.
- **Survives long breaks and power cuts.** Waits for a correct clock before talking to Spotify; read-only root filesystem.
- **Fast:** target ≤ 25 s from power-on to "ready", ≤ 3 s from card to music.
- **Parent-friendly:** web UI on the box (`http://boxify.local`) to teach cards, set a volume limit and change WLANs.
- **Optional companion server** for homelab users: nightly playback check, notifications, updates, config backup.

## Install

See [docs/INSTALL.md](docs/INSTALL.md).

Optional for homelabs: a small [companion server](docs/COMPANION.md) (Docker) that shows the status of your boxes and keeps backups of their cards.

## What you need

A Raspberry Pi (3B or newer, or Zero 2 W), a DAC or amplifier and a speaker, a USB RFID reader, RFID cards, a decent power supply, and a Spotify Premium account. Details and options: [docs/HARDWARE.md](docs/HARDWARE.md).

## How it works

```
RFID reader ─► box-agent ─► go-librespot ─► ALSA ─► speaker
                  │
                  ├─ cards & settings, web UI
                  └─ (optional) companion server
```

- **box-agent** (Go): reads cards, decides what to play, enforces the volume limit, plays status sounds, serves the web UI.
- **go-librespot**: Spotify client, controlled through its local API.
- **Companion** (optional, Docker): watches over the Spotify login and box health.

## Migrating from Phoniebox

boxify imports Phoniebox v2 card assignments, Spotify folders, command cards and volume settings – from the web UI (upload an archive) or with `boxify-agent import-phoniebox`. See [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md#importing-from-a-phoniebox).

## Disclaimer

boxify is not affiliated with Spotify. It uses go-librespot, an unofficial Spotify client; Spotify may change its service in ways that break it. A Spotify Premium account is required.

## License

[MIT](LICENSE)
