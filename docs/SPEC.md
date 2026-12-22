# boxify – RFID music box for kids (specification)

*Draft 2026-12-20. Nothing implemented yet. License: MIT.*

## 1. Goal

A Raspberry Pi music box for kids: put a card on it, it plays an album or playlist from Spotify. It is a successor to Phoniebox-style boxes, built around three ideas:

1. **The box plays on its own.** Anywhere with internet: home WLAN, grandparents' WLAN, a phone hotspot. No server, no VPN needed.
2. **Few moving parts.** One Spotify login (go-librespot), one small agent, no Mopidy/MPD/PHP.
3. **Optional companion server** for people with a homelab: nightly playback probe, notifications, central updates and Spotify login, status. The box works fully without it.

**Targets (acceptance in §11):**

| | Target |
|---|---|
| Power on → "ready" sound (known WLAN) | ≤ 25 s |
| Card → audio | ≤ 3 s |
| Box unused for months | first card plays, no manual repair |
| Spotify breaks something (with companion) | admin notified before a kid notices (nightly probe) |
| Power pulled during playback | no SD card damage |

**Non-goals (first release):**
- Offline playback (no internet). The architecture should allow cached favourites later (§12).
- Local MP3s, podcasts, radio streams.
- Multi-room.
- Captive-portal WLANs (hotels, trains). Use a phone hotspot.

## 2. Architecture

```
 Box (Raspberry Pi)                                     Companion (optional, Docker)
┌──────────────────────────────────────────────┐      ┌────────────────────────────┐
│ RFID reader ─► box-agent ─REST/WS─► go-librespot ─► ALSA ─► DAC                  │
│                 ├ cards, settings (JSON)   │ ◄────┤ updates (agent, librespot) │
│                 ├ web UI http://<box>.local  │ ────►│ status, config backup      │
│                 ├ sounds (ALSA dmix)         │      │ notifications (webhook)    │
│                 └ setup AP if no WLAN        │      │ probe (own go-librespot)   │
│                                              │      │ central login (spike)      │
└──────────────────────────────────────────────┘      └────────────────────────────┘
```

- The box is the **single source of truth** for cards and settings. The companion never edits cards; it only backs them up.
- The box talks to the companion only if `server_url` is configured, and never waits for it.

## 3. Hardware

Details, options and the reference build: [HARDWARE.md](HARDWARE.md).

- Raspberry Pi 3B/3B+/4/5/Zero 2 W (arm64).
- Audio: any ALSA output (HifiBerry DAC, USB sound card, headphone jack).
- RFID: first release supports readers that act as a USB keyboard (most cheap 125 kHz/13.56 MHz USB readers). RC522 via SPI later, behind the same reader interface.
- Optional: GPIO buttons (volume, next/previous, play/pause, power), turned into media keys by the `gpio-key` overlay; see [HARDWARE.md](HARDWARE.md#buttons).
- Power: a supply/power bank with at least 5 V / 2.5 A continuous. The box reports undervoltage.

## 4. Box software

### 4.1 System
- Raspberry Pi OS Lite (64 bit). Provisioning script in the repo (later: prebuilt SD image via CI).
- **Read-only root filesystem** (overlayfs). Persistent data on a small separate partition `/data` (ext4, `data=journal`, `commit=1`): go-librespot state (credentials), `boxify.json` (cards, settings, resume positions; atomic writes), cache. Writes are rare and small.
- Updates via maintenance mode (overlay off → update → overlay on), triggered from the web UI or the companion.
- Everything not needed is disabled (Bluetooth, triggerhappy, apt timers, swap, ...).

### 4.2 Time
TLS to Spotify needs a correct clock, and the Pi has no RTC. Rule: **nothing that needs TLS starts before the clock is synced.**
- `systemd-timesyncd` (NTP is plain UDP, works in any WLAN/hotspot). go-librespot starts `After=time-sync.target` with `systemd-time-wait-sync`.
- go-librespot and box-agent retry connections indefinitely; a failed start never needs a reboot.
- The "ready" sound is played only when go-librespot is logged in.

### 4.3 Network
- NetworkManager with a list of known WLANs (home, phone hotspots, relatives). Order by priority.
- **Setup mode:** no known WLAN within 45 s → the box opens its own WLAN `boxify-setup` with a page to pick a network and enter the password, then connects to it (or reopens the hotspot). Plays a "setup mode" sound. Own small implementation on NetworkManager (`internal/network`).
- mDNS name `<box>.local` for the web UI (avahi, started late, not in the boot path).
- DHCP everywhere; no static IP needed.

### 4.4 go-librespot
- Pinned release binary (arm64), updated deliberately.
- Config (excerpt):
  ```yaml
  device_name: boxify
  device_type: speaker
  credentials: { type: interactive }   # or device_auth / stored, see §6
  zeroconf_enabled: false
  server: { enabled: true, address: 127.0.0.1, port: 3678 }   # localhost only
  audio_backend: alsa
  audio_device: default                # dmix, so sounds can play in parallel
  external_volume: false
  initial_volume: 5
  volume_steps: 100
  disable_autoplay: true
  cache: { enabled: true, size_limit: 1GB }   # on /data
  ```
- API on localhost only (it could change the account's playlists).

### 4.5 box-agent
One Go binary (static, arm64), systemd service.

**a) Reader:** interface with implementations `evdev` (grabs the device exclusively, reads digits until Enter) and `fake` (CLI/HTTP, for development and tests). Ignore input that doesn't look like a card ID; debounce the same card within 1 s.

**b) Card logic:**
1. Unknown card → remember as "last seen" (for teaching in the web UI), play "unknown card" sound.
2. Command card → run the command (table below).
3. Same content as currently active, outside the lock time (default 2 s) → toggle pause/resume. Inside the lock time → ignore.
4. Other content → set shuffle/repeat per card, `POST /player/play` with the URI; with `resume=true` continue at the stored track and position.
5. Errors → "Spotify problem" sound; the card is marked in the web UI.

| Command | Effect |
|---|---|
| `stop` | pause (position kept) |
| `play_pause` | pause / resume; stopped: start the last card again |
| `next` / `prev` | next/previous track |
| `vol_up` / `vol_down` | volume ± step, capped at `max_volume` |
| `vol_set:<n>` | volume n %, capped |
| `shuffle_toggle` | toggle shuffle |
| `random_card` | play a random content card |

**c) Volume limits:** `max_volume` (default 50), `startup_volume` (15), `volume_step` (5). Every change goes through the cap; changes from outside (Spotify app via Connect, if enabled) are detected via the event stream and pulled back to `max_volume`.

**d) Resume:** per card. The agent listens to go-librespot events and stores track URI + position on pause, stop and card change.

**e) Sounds:** short WAVs, played via ALSA dmix: ready, setup mode, no internet, unknown card, Spotify problem, optional click on every card.

**f) Idle shutdown:** after `idle_shutdown_minutes` (default 15) without playback and without cards → `poweroff`.

**g) Web UI** at `http://<box>.local` (LAN only, optional PIN):
- Status: Spotify logged in, current track with cover, volume, WLAN, undervoltage, versions.
- Cards: list, teach ("use last seen card"), edit, delete; search Spotify (go-librespot `/search/*`) or paste a link/URI; title, cover and track list via go-librespot.
- Command cards; prevents double assignment.
- Settings: volumes, lock time, idle time, sounds on/off.
- WLANs: add/remove known networks.
- Spotify login: shows link + code while go-librespot waits for a login.
- Remote control: play/pause, next/prev, volume (for parents and testing).
- Import/export (JSON); importer for Phoniebox v2 (§9).

**h) Companion client** (only with `server_url`): heartbeat when online (versions, throttling, temperature, WLAN, last errors), config backup after changes, check for updates at boot and offer/apply them, fetch credentials if central login is enabled (§6).

### 4.6 Local API (used by the web UI and for scripting)
`GET /api/v1/state`, `POST /api/v1/card` (simulate a card), `GET/PUT /api/v1/cards…`, `GET/PUT /api/v1/settings`, `POST /api/v1/player/{play,pause,next,prev,volume}`. Protected by the same optional PIN.

## 5. Companion (optional)

One Docker Compose project, small (1 vCPU, 512 MB):
- **Probe:** own go-librespot instance with the same account and pinned version. Nightly (e.g. 04:00), if no box reports playback: start a short track at volume 0, wait for `playing`, stop. Failure → notification. Detects Spotify-side breakage while the box is switched off.
- **Notifications:** generic webhook (works with Home Assistant, ntfy, Gotify, …). Repeat at most every 6 h per problem.
- **Updates:** hosts the approved box-agent and go-librespot versions; boxes fetch them when they are online.
- **Status page:** boxes, last heartbeat, versions, problems, config backups (read-only, no card editing).
- **Central Spotify login (to be validated in the spike):** the companion keeps the login fresh and hands stored credentials to the box. If that does not work reliably, each box keeps its own login and the companion only reports problems.
- Box ↔ companion: static token per box (Bearer), in `.env` / box config, never in the repo.

## 6. Spotify login

- go-librespot stores credentials in its state file on `/data`. The account must be Premium.
- First login via the box web UI (link + code). Spike: `device_auth` vs. `interactive`; behaviour after weeks/months without use; whether credentials from the companion work on the box.
- When the login breaks: "Spotify problem" sound on cards, web UI shows a new code, companion notifies (if present).
- Only one device per account can play at a time; the probe skips when a box is playing.

## 7. Error behaviour

| Case | Behaviour |
|---|---|
| No known WLAN | setup mode after 45 s, setup sound |
| WLAN but no internet / no time sync | "no internet" sound after 60 s; cards play the sound again |
| Spotify login invalid | "Spotify problem" sound, code in web UI, notification via companion |
| Content no longer available | "Spotify problem" sound, card marked in the web UI |
| Companion unreachable | no effect on playback or web UI |
| Power cut | no damage (read-only root, journaled `/data`) |

## 8. Security and privacy
- No credentials in the repo, logs or exports. go-librespot state only on `/data`.
- go-librespot API bound to localhost.
- Web UI LAN only; optional PIN. Volume cap enforced in the agent, not only in the UI.
- Companion token per box; `.env.example` in the repo.

## 9. Migration from Phoniebox v2
Importer (CLI and web UI upload of a tarball/SSH):
- `shared/shortcuts/<card>` → folder; `shared/audiofolders/<folder>/spotify.txt` → URI; `folder.conf` → shuffle/resume/loop.
- `settings/rfid_trigger_play.conf` → command cards; report double assignments instead of importing them.
- `Max_Volume_Limit`, `Startup_Volume`, `Audio_Volume_Change_Step`, `Second_Swipe_Pause`, `Idle_Time_Before_Shutdown` → settings.

## 10. Development and testing

- **Mock go-librespot** (small HTTP/WS fake) for unit and integration tests; CI never needs Spotify credentials.
- **Dev client in an LXC/VM (amd64):** real go-librespot (amd64 build), box-agent with the `fake` reader, audio via `pipe` into a real-time sink (`tools/pacedsink`; **not** ALSA `null`, see [SPIKE.md](SPIKE.md)), optionally a stream to listen in the browser. Covers card logic, commands, volume, resume, idle, web UI, import, login, companion.
- **Companion in its own LXC/container.**
- **Real hardware** (second SD card or spare Pi): boot time, read-only, WLAN switching and setup mode, hotspot, real reader, DAC, power.
- CI (GitHub Actions): lint, tests, arm64/amd64 builds, releases; later SD image.

## 11. Acceptance
- Power on → ready sound ≤ 25 s (mean of 5, known WLAN).
- Card → audio ≤ 3 s (mean of 10, content not cached).
- Phone hotspot: box connects (pre-configured), card plays; unknown WLAN set up via setup mode.
- Box clock set back months (simulated long storage) → first card plays.
- Companion stopped → box fully usable (play, teach cards, settings).
- Login removed on purpose → sound on card, notification ≤ 24 h (nightly probe) or at next heartbeat, re-login via web UI works.
- Volume cannot exceed `max_volume` via card, web UI or Spotify app.
- 30 min playback without dropouts, no undervoltage.
- Pull power 20× during playback → box boots normally every time.
- All cards and command cards from the Phoniebox import work.

## 12. Later
- Offline favourites (cached content on the box).
- Local MP3s.
- RC522 reader.
- Prebuilt SD image with first-run wizard.
- Several boxes per companion (already keyed by box name).

## 13. Phases
0. **Spike** (dev LXC, then on the existing Pi with Mopidy stopped): go-librespot login variants, play by URI via REST, events, volume, credentials transfer from companion, phone hotspot.
1. **box-agent core** (reader interface, card logic, commands, volume, resume, sounds, local API) + mock + CI.
2. **Web UI** on the box + importer.
3. **Box system:** provisioning, read-only + `/data`, time handling, WLAN list + setup mode, boot time.
4. **Companion:** status and backups ([COMPANION.md](COMPANION.md)), then notifications, probe, updates, central login if the spike says yes.
5. **Switch-over** of the real box on a second SD card; old card stays as fallback.

## 14. Risks and open questions
- **go-librespot is unofficial.** Spotify can break it; mitigation: pinned version, nightly probe, central updates. Fallback: librespot (Rust) + Web API.
- **Login longevity** after months without use: unknown; spike + probe.
- **Credentials transfer** companion → box: unknown; spike.
- **Setup mode** implementation (comitup/wifi-connect vs. own): decide in phase 3.
- **dmix + go-librespot ALSA** on the Pi 3 (latency, CPU): measure in the spike.

