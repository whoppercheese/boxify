# Companion server (optional)

The companion is a small server for people with a homelab. The boxes work
fully without it; it only collects what they report.

What it does now:

- **Status page** (`http://server:8090/`): every box with its last report –
  Spotify logged in, what is playing, number of cards, WLAN, temperature,
  undervoltage, versions, recent warnings. Problems are listed at the top of
  each box; while a box has one, a badge in the header ("1 box to check")
  leads to it. The tabs show how many boxes and groups there are. The page
  refreshes every minute.
- **Backups**: whenever cards or settings change, the box sends them (the
  same JSON as *System → Backup → Export*). The companion keeps the last 50 per
  box; download one and import it on the box (or a new box) in the web UI.

- **Notifications** (optional): a webhook when a box has a problem – Spotify
  login missing, undervoltage, very warm – repeated while it lasts and a
  message when it is fine again.

- **Several boxes**: boxes find the server and are added with one click;
  a reflashed box gets its cards, settings and Spotify login back. One name
  per box: renamed on the status page, the box takes the name over (host
  name, `name.local`, Spotify); renamed on the box (*System → Name*), the
  server follows – a name another box has is refused.

- **Sync groups**: boxes of a group share their cards – taught on one box,
  known on all; deleted on one, gone everywhere; a trash for 30 days.

Details and design: [MULTIBOX.md](MULTIBOX.md). Later (issue #5): a nightly
playback probe, updates for the agent.

## How it works

- Each box sends a heartbeat every minute while it is switched on, and a
  backup when cards or settings changed. A box that is off simply does not
  report – that is not an error.
- The box never waits for the companion. If it is unreachable, the web page
  of the box says so; playing is not affected.
- Each box has its own token, which it gets when an admin approves it on
  the status page. The companion decides the box's name from the token, not
  from what the box says, and stores only a hash of it (`boxes.json`).
- The token is stored on the box's data partition and never shown, never
  exported and never part of a backup.
- The companion changes nothing on a box, except when an admin restores a
  reflashed box: then the box fetches its own backup and Spotify login.

## Install (Docker Compose)

```sh
git clone https://github.com/whoppercheese/boxify.git
cd boxify/deploy/companion
cp .env.example .env
$EDITOR .env                # optional: password, notifications
docker compose up -d --build
```

Settings in `.env`:

| Variable | Meaning |
|---|---|
| `BOXIFY_BOXES` | optional, the old way: `name=token` per box (taken over into `boxes.json` on start) |
| `BOXIFY_PASSWORD` | optional password for the status page and backup downloads (any user name) |
| `PORT` | port on the host (default 8090) |
| `BOXIFY_KEEP` | backups kept per box (default 50) |
| `BOXIFY_WEBHOOK_URL` | optional: notifications go here as JSON POST |
| `BOXIFY_PAGE_URL` | optional: link to the status page in notifications |
| `BOXIFY_LANG` | language of notifications: `de` or `en` (default `en`) |
| `TZ` | time zone of the status page, e.g. `Europe/Berlin` (default UTC) |
| `BOXIFY_URL` | address boxes should use, announced via mDNS (default `BOXIFY_PAGE_URL`, else the IP address the answer comes from) |
| `BOXIFY_MDNS` | `off`: do not announce the server (boxes need its address typed in) |

Data (status and backups) lives in the Docker volume `data`. The container
uses the host network so that boxes can find it via mDNS (`_boxify._tcp`,
UDP port 5353, works next to avahi).

Without Docker: `go build ./cmd/boxify-companion` and run it with the same
environment variables (`BOXIFY_DATA` sets the data directory).

## Notifications

With `BOXIFY_WEBHOOK_URL` set, the companion sends a JSON POST:

```json
{"title": "boxify: kinderzimmer", "message": "Spotify login missing. …",
 "severity": "warning", "box": "kinderzimmer", "problem": "spotify",
 "state": "problem", "url": "http://homeserver:8090/"}
```

- `problem`: `spotify` (login missing), `undervoltage_now`, `undervoltage`
  (since start), `hot` (75 °C or more).
- A problem must last about 4 minutes (several reports in a row) before it
  is sent – right after a start Spotify is not logged in yet.
- Repeated every 6 hours while it lasts (undervoltage: once a day), and a
  message with `state: resolved` (`severity: info`) when it has been fine
  for 15 minutes (a problem that comes and goes sends nothing in between).
  Undervoltage right now and since the start count as one problem here.
  The state survives restarts of the companion.
- A box that is switched off is not a problem and sends nothing.
- **Send test message** on the status page checks the webhook.

Home Assistant: create an automation with a *Webhook* trigger (POST, local
only) and send it to your phone:

```yaml
triggers:
  - trigger: webhook
    webhook_id: !secret boxify_webhook   # or the generated ID
    allowed_methods: [POST]
    local_only: true
actions:
  - action: notify.mobile_app_YOUR_PHONE
    data:
      title: "{{ trigger.json.title }}"
      message: "{{ trigger.json.message }}"
```

`BOXIFY_WEBHOOK_URL=http://homeassistant.local:8123/api/webhook/<id>`.
Node-RED, ntfy (via a small flow) and others work the same way.

## Connect a box

1. A box without a server looks for one in the home network (after start
   and every 2 minutes). When it finds one it asks to be added and shows a
   4-digit code under **System → Server**. A server in another network: enter
   its address there (e.g. `http://homeserver:8090`) and **Save**.
2. On the server's status page the box appears as *waiting* with the same
   code. Check the code, give the box a name and click **Add** (or
   **Reject** – the box then forgets this server and does not ask again by
   itself).
3. Within seconds the box shows the last contact; from then on it reports
   and sends backups.

A box that was set up again (same Raspberry Pi, new SD card) is recognised
by its serial number: the status page offers *replaces kinderzimmer*, and a
notification is sent. Adding it that way gives it the old name and brings
back its cards and settings (from the latest backup) and – if it was kept –
its Spotify login, so it plays right away without pairing Spotify again. The
old token stops working. The same works for new hardware: choose *replaces
…* when adding.

## Sync groups

Every box is in a group (*all* at first). On the status page under **Sync
groups** switch on *Keep cards in sync* for a group. Its boxes then share one
card library on the server:

- A card taught (or changed) on one box is known on all boxes of the group
  within a minute – the box sends it right away, the others ask every
  minute.
- A deleted card disappears on all boxes. A box that was off at that time
  cannot bring it back; per card the newest change wins.
- Deleted cards stay in the group's **trash** for 30 days and can be
  restored with one click.
- A box joining a group with cards of its own brings them in. If a card
  number already has another content in the group, the status page asks
  which one is right.
- Synced: which card plays what (and command cards). Per box: volume and
  other settings, resume positions, Spotify login, the "does not play" mark.
- Without the server each box keeps playing all cards it knows.

Move a box to another group (or a new one) under **Manage** of the box. Card
times come from the box clocks (set by NTP).

## Spotify login on the server (opt-in)

*System → Server → Keep the Spotify login on the server* (shown once the box
is connected). The box then sends go-librespot's `state.json` (login and
device ID) whenever it changes. The companion keeps it in
`boxes/<name>/spotify.json` (mode 0600): never on the status page, never in
a backup, not downloadable, only sent back to that box when it is restored.
Switching the option off, or removing the box on the status page, deletes
it on the server. The login can always be revoked in the Spotify account
(*Apps / devices*).

One Spotify account plays on one device at a time: the status page warns
when two boxes use the same account.

**Manage → Remove box** on the status page revokes a box's token. Requests
nobody answers expire after 24 hours. **Switch off** on the box removes the
connection and stops the search. The token field under *Token* is only for adding a box the old
way (`BOXIFY_BOXES`).

## Security

- Box → companion: bearer token per box over HTTP. Run it in your LAN, or
  behind a reverse proxy with HTTPS if boxes report from outside.
- The status page shows no secrets, but it can add and remove boxes:
  protect it with `BOXIFY_PASSWORD` if others can reach the server. Its
  forms refuse requests from other web sites.
- A pairing request alone gives nothing: the token is handed out only after
  approval, and only to the box that made the request (it proves this with
  a secret it sent as a hash).
- Backups contain cards (Spotify links) and settings, no Spotify login.
- A kept Spotify login is as sensitive as a password for playing music on
  that account: protect the server's data volume accordingly.
