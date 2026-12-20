# Spike results (phase 0)

Issue #1. Findings that shape the implementation.

## Dev client (amd64 LXC, 2026-12-20)

Setup: Debian 13, go-librespot v0.10.8 release binary (`linux_x86_64`), API on `127.0.0.1:3678`, `search.enabled` and `metadata.enabled` on.

### Login
- `credentials.type: device_auth` works: go-librespot logs a `https://spotify.com/pair?code=…` link and serves it at `GET /auth/code`. After approval in the browser it picks up the credentials by itself, nothing to copy. The pairing page may show the code as "expired" right after approval; the login still succeeded.
- Credentials survive a restart (`state.json` in the config dir); no new approval needed.

### Playback API
| Check | Result |
|---|---|
| `POST /player/play {"uri": album}` → `playing` event | ~0.15 s on the dev client |
| `pause`, `resume`, `playpause`, `next`, `prev`, `stop` | ok |
| `POST /player/volume` absolute and `relative` | ok, emits `volume` event |
| `seek` | ok, emits `seek` event |
| `shuffle_context` before `play` | ok, playlist starts on a random track |
| Resume: `play` with `skip_to_uri` + `position` | ok, one call (no separate seek needed) |
| `GET /context/tracks?uri=…` | full track list with names and covers; may return `ready:false`/empty on the first call while the metadata cache fills – retry |
| `GET /search/albums`, `/search/playlists` | ok (needs `search.enabled`); returns name, artists, cover, URI → the web UI can offer search without the Spotify Web API |

Event stream (`/events`, WebSocket, `{"type","data"}`): `will_play`, `metadata`, `playing`, `paused`, `not_playing`, `seek`, `volume`, `shuffle_context`, `queue`, `playback_error`, `stopped`, `inactive`. Enough for resume positions, the volume cap and error sounds.

### Pitfall: audio output must run in real time
With ALSA `null` the samples are discarded as fast as possible: each track "played" in ~0.4 s and go-librespot loaded the next one immediately. After ~15 tracks Spotify refused audio keys (`failed retrieving aes key with code 2`) – throttling caused by the unnatural load rate. It recovered within minutes.

Consequences:
- **Dev client:** use `audio_backend: pipe` and a sink that reads at real-time speed (`tools/pacedsink`, 44.1 kHz × 4 bytes/s). Never test with ALSA `null`.
- **Box:** a real DAC paces itself; no issue.
- **Companion probe:** keep it to one short track per run.
- **box-agent:** treat repeated `playback_error` within a short time as "Spotify problem" (sound + report), don't keep skipping.

### Resources (amd64)
go-librespot ≈ 40–50 MB RSS, low CPU while playing.

## Open (needs the real Pi)
- ALSA output on the Pi 3 with the HiFiBerry MiniAmp, dmix for parallel status sounds, CPU load.
- Phone hotspot.
- Credentials created on one host used on another (central login via companion).
- Login after weeks/months without use.
