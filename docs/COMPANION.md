# Companion server (optional)

The companion is a small server for people with a homelab. The boxes work
fully without it; it only collects what they report.

What it does now:

- **Status page** (`http://server:8090/`): every box with its last report –
  Spotify logged in, what is playing, number of cards, WLAN, temperature,
  undervoltage, versions, recent warnings. Problems are listed at the top of
  each box. The page refreshes every minute.
- **Backups**: whenever cards or settings change, the box sends them (the
  same JSON as *More → Backup → Export*). The companion keeps the last 50 per
  box; download one and import it on the box (or a new box) in the web UI.

- **Notifications** (optional): a webhook when a box has a problem – Spotify
  login missing, undervoltage, very warm – repeated while it lasts and a
  message when it is fine again.

Planned: adding boxes without tokens, restoring a reflashed box with one
tap, Spotify login backup and cards in sync across boxes – see
[MULTIBOX.md](MULTIBOX.md). Later (issue #5): a nightly playback probe,
updates for the agent.

## How it works

- Each box sends a heartbeat every 5 minutes while it is switched on, and a
  backup when cards or settings changed. A box that is off simply does not
  report – that is not an error.
- The box never waits for the companion. If it is unreachable, the web page
  of the box says so; playing is not affected.
- Each box has its own token. The companion decides the box's name from the
  token, not from what the box says.
- The token is stored on the box's data partition and never shown again,
  never exported and never part of a backup.
- The companion never changes anything on a box.

## Install (Docker Compose)

```sh
git clone https://github.com/whoppercheese/boxify.git
cd boxify/deploy/companion
cp .env.example .env
openssl rand -hex 24        # one token per box
$EDITOR .env                # BOXIFY_BOXES=kinderzimmer=<token>,oma=<token2>
docker compose up -d --build
```

Settings in `.env`:

| Variable | Meaning |
|---|---|
| `BOXIFY_BOXES` | `name=token` per box, comma separated (token: 16+ characters) |
| `BOXIFY_PASSWORD` | optional password for the status page and backup downloads (any user name) |
| `PORT` | port on the host (default 8090) |
| `BOXIFY_KEEP` | backups kept per box (default 50) |
| `BOXIFY_WEBHOOK_URL` | optional: notifications go here as JSON POST |
| `BOXIFY_PAGE_URL` | optional: link to the status page in notifications |
| `BOXIFY_LANG` | language of notifications: `de` or `en` (default `en`) |

Data (status and backups) lives in the Docker volume `data`.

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
- A problem must show up in two reports in a row (about 5 minutes) before it
  is sent – right after a start Spotify is not logged in yet.
- Repeated every 6 hours while it lasts (undervoltage: once a day), and a
  message with `state: resolved` (`severity: info`) when it is fine again.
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

On the box's web page: **More → Server**, enter the server address (e.g.
`http://homeserver:8090`) and the box's token, **Save**. The section then
shows the last contact and the last backup. **Switch off** removes the
connection.

## Security

- Box → companion: bearer token per box over HTTP. Run it in your LAN, or
  behind a reverse proxy with HTTPS if boxes report from outside.
- The status page shows no secrets; protect it with `BOXIFY_PASSWORD` if
  others can reach the server.
- Backups contain cards (Spotify links) and settings, no Spotify login.
