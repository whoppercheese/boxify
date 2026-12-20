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
| `GET`/`PUT` | `/api/v1/settings` | volume limits, swipe lock, idle shutdown, sounds |
| `POST` | `/api/v1/player/{cmd}` | `pause`, `resume`, `stop`, `next`, `prev`, `vol_up`, `vol_down`, `shuffle_toggle`, `random_card`, `volume` (`{"volume": n}`) |
| `GET` | `/api/v1/spotify/auth` | pairing link while go-librespot waits for a login |
| `GET` | `/healthz` | |

With `pin` set in the config, send it as `X-Boxify-Pin`.

Command cards: `stop`, `next`, `prev`, `vol_up`, `vol_down`, `vol_set` (with `arg`), `shuffle_toggle`, `random_card`.
