# Development

## Layout

| Path | What |
|---|---|
| `cmd/boxify-agent` | the agent binary (`run`, `card <id>`, `version`) |
| `internal/agent` | box logic: cards, second swipe, commands, volume cap, resume, error handling, idle shutdown |
| `internal/librespot` | client for the go-librespot REST API and event stream |
| `internal/librespot/mock` | fake go-librespot for tests |
| `internal/reader` | RFID readers (`evdev` for USB keyboard-mode readers) |
| `internal/store` | cards, settings, resume positions in one JSON file (atomic writes) |
| `internal/api` | local HTTP API |
| `internal/web` | web UI (plain HTML/CSS/JS, embedded, German/English) |
| `internal/phoniebox` | importer for Phoniebox v2 cards and settings |
| `internal/spotifyuri` | share links → Spotify URIs |
| `internal/network` | WLAN via NetworkManager (`nmcli`), setup hotspot |
| `deploy/pi/provision.sh` | turns Raspberry Pi OS Lite into a box (see [INSTALL.md](INSTALL.md)) |
| `tools/deploy-pi.sh` | build + copy + provision over SSH |
| `internal/sound` | status sounds via an external player (`aplay`) |
| `deploy/` | example configs and systemd unit |
| `sounds/` | default status sounds (`tools/gensounds.py`) |
| `tools/pacedsink` | real-time audio sink for dev clients without a sound card |

## Build and test

```sh
make test          # go vet + go test -race
make build         # dist/boxify-agent for this machine
make build-arm64   # dist/boxify-agent-linux-arm64 for the Pi
```

No cgo: the binaries are static and need nothing installed on the Pi.

## Dev client without hardware

Any Linux machine/VM/container works:

1. Install go-librespot (release binary) with `audio_backend: pipe` and run `tools/pacedsink` on the pipe. **Don't use ALSA `null`** – it plays at unlimited speed and Spotify starts refusing audio keys (see [SPIKE.md](SPIKE.md)).
2. Run the agent with [`deploy/agent.dev.yaml`](../deploy/agent.dev.yaml) (`reader.type: none`, no sounds, no shutdown).
3. Simulate cards: `boxify-agent card 0012345678`.

## Local API

| Method | Path | |
|---|---|---|
| `GET` | `/api/v1/state` | player and box state |
| `POST` | `/api/v1/card` | `{"card_id": "…"}` – simulate a card |
| `GET` | `/api/v1/cards` | all cards + last unknown card |
| `PUT` | `/api/v1/cards/{id}` | create/update: `{"kind":"content","uri":"spotify:album:…","title":"…","shuffle":false,"repeat":false,"resume":true}` or `{"kind":"command","command":"next"}` |
| `DELETE` | `/api/v1/cards/{id}` | |
| `GET` | `/api/v1/buttons` | buttons seen by the box, possible commands, last pressed button |
| `PUT` | `/api/v1/buttons/{code}` | `{"command": "next"}` (`""` = nothing) |
| `DELETE` | `/api/v1/buttons/{code}` | forget a button |
| `GET`/`PUT` | `/api/v1/settings` | volume limits, swipe lock, idle shutdown, sounds |
| `POST` | `/api/v1/player/{cmd}` | `pause`, `resume`, `play_pause`, `stop`, `next`, `prev`, `vol_up`, `vol_down`, `shuffle_toggle`, `random_card`, `volume` (`{"volume": n}`) |
| `GET` | `/api/v1/spotify/auth` | pairing link while go-librespot waits for a login |
| `GET` | `/api/v1/spotify/search?type=albums&q=…` | search (`albums`, `playlists`, `shows`, `artists`) via go-librespot |
| `GET` | `/api/v1/spotify/resolve?link=…` | share link or URI → URI, title (albums), cover, first tracks |
| `GET` | `/api/v1/export` | cards + settings as JSON |
| `POST` | `/api/v1/import` | `{"cards": […], "settings": {…}, "replace": false}` |
| `POST` | `/api/v1/import/phoniebox` | body: `.tar`/`.tar.gz` of a Phoniebox → preview (apply with `/import`) |
| `GET` | `/api/v1/wifi` | WLAN status, saved networks, setup mode |
| `GET` | `/api/v1/wifi/scan` | visible networks |
| `POST` | `/api/v1/wifi` | `{"ssid": "…", "password": "…"}` – save (in setup mode: leave the hotspot and connect) |
| `DELETE` | `/api/v1/wifi/{name}` | forget a saved network |
| `GET` | `/healthz` | |

With `pin` set in the config, send it as `X-Boxify-Pin` (the web UI asks for it).

Command cards: `stop`, `play_pause`, `next`, `prev`, `vol_up`, `vol_down`, `vol_set` (with `arg`), `shuffle_toggle`, `random_card`.

Buttons: [HARDWARE.md](HARDWARE.md#buttons). Without GPIO buttons, `evemu-play` or a USB keyboard's media keys can stand in for them (`internal/buttons` picks up any non-keyboard input device with media keys).

## Importing from a Phoniebox

On the box itself or any machine with a copy of `RPi-Jukebox-RFID`:

```sh
boxify-agent import-phoniebox /home/pi/RPi-Jukebox-RFID            # preview
boxify-agent import-phoniebox /home/pi/RPi-Jukebox-RFID -apply     # import into the running agent
```

Or upload an archive in the web UI (System → Import from Phoniebox). Only Spotify folders are imported; cards assigned to several commands are reported and skipped.
