# Several boxes, one server

Goal: running several boxes with the companion needs no tokens typed by
hand, a reflashed box is back to its old state with one tap, and boxes can
share their cards. The boxes keep working without the server – everything
here is a convenience on top.

Status: implemented; step 6 (test with a reflashed box) is open.

## 1. The box finds the server

- The companion announces itself in the home network via mDNS
  (`_boxify._tcp`, the same mechanism as `boxify.local`). In Docker it needs
  `network_mode: host` for that.
- A box without a server looks for one after start and every few minutes.
  Found: it asks to be added (section 2). Nothing is sent before an admin
  approves.
- A server in another network: enter its address in the web UI of the box
  (*System → Server*) or as `server=` in `boxify.txt` before flashing.

## 2. Adding a box: approve, no token

1. The box sends a pairing request: its serial number (Raspberry Pi serial,
   survives reflashing), host name, agent version, a random 4-digit code and
   the hash of a random secret only the box knows.
2. The status page shows *"New box waiting: boxify – code 4711"*. The web UI
   of the box shows the same code, so the admin can check it is really this
   box.
3. The admin picks a name (and a sync group) and clicks *Add*. The server
   creates a token, stores only its hash, and hands the token to the box the
   next time it asks (proving it knows the secret). The token is never shown.
4. *Reject* drops the request. Requests expire after 24 hours; at most 20 are
   kept; a new request from the same serial replaces the old one.

The list of boxes and their token hashes lives in `boxes.json` in the data
directory. Boxes from `BOXIFY_BOXES` (the old way) are taken over on start
and keep their tokens.

Admin actions on the status page are POST forms, protected by the page
password (if set) and a same-origin check.

## 3. A reflashed box comes back with one tap

- The server remembers the serial number of each box. A request from a
  known serial is shown as *"kinderzimmer was set up again – restore?"* and
  sent as a notification (webhook) with a link to the status page.
- *Restore* gives the box a new token (the old one stops working) and marks
  it for restoring. The box then fetches:
  - the latest backup of cards and settings,
  - its Spotify login (section 5), if one was stored,
  - its name: the box takes over the name it has on the server (host
    name, `name.local`, Spotify app).
- The serial number only says which box this probably is. It is not a secret
  (any device can claim it), so restoring always needs the tap. An option to
  restore known boxes automatically may come later; it is off by default.
- **New hardware for an existing box**: when adding, choose *replaces
  kinderzimmer* – same as restoring, the new serial is stored.

## 4. Several boxes, several Spotify accounts

- Each box is its own Spotify device with its own device ID and login; logins
  are never copied from one box to another.
- One Spotify account plays on one device at a time. Two boxes with the same
  account stop each other. The status page warns when two boxes report the
  same Spotify user. Separate accounts (e.g. Spotify Family) avoid it.

## 5. Spotify login backup (opt-in per box)

- With *Keep Spotify login on the server* switched on (web UI of the box),
  the box sends go-librespot's `state.json` (login and device ID) to the
  server whenever it changes.
- The server keeps it in its own file per box (mode 0600), never in card
  backups, never on the status page, never downloadable.
- Only a restore (section 3) sends it back, and only to that box.
- Revoke: Spotify account → *Apps / devices*, or switch the option off (the
  server deletes its copy).

## 6. Sync groups: one card library for several boxes

- Every box is in a **group**. There is a default group *all*; new boxes join
  it. Each group has a switch *keep cards in sync*.
- In a synced group a card taught on one box is known on all of them within a
  minute; a deleted card disappears everywhere.
- What is synced: which card plays what (URI, title, cover, shuffle/repeat/
  resume, command cards). What stays per box: settings (volume …), resume
  positions, Spotify login, the broken flag.
- **How**: the server keeps the group's library. Each card carries the time
  of its last change; a deletion is kept as a *tombstone* with its time.
  - A box sends its changes right away and asks for news every minute (while
    sync is on, like the heartbeat).
  - Per card the newest change wins. Because deletions are kept with their
    time, a box that was off cannot bring a deleted card back.
  - A box that joins a group with cards of its own is **merged**: cards only
    on the box are added to the group. Cards with the same ID but different
    content are listed on the status page; the admin picks one once.
- **Trash**: deleted cards stay restorable on the status page for 30 days
  (also when a child deletes one by accident). All backups are kept as now.
- Without the server each box plays all cards it knows and catches up when
  the server is back.

## 7. Later

- `wifi_ssid` / `wifi_password` in `boxify.txt`: a reflashed box would be
  back without the setup hotspot at all.
- Pairing by code entered on the box (instead of approving on the server).

## Steps

1. Test that a restored `state.json` logs a reflashed box in (hardware).
2. Box registry, pairing with code, approve on the status page; takes over
   `BOXIFY_BOXES`.
3. mDNS: the server announces itself, the box finds it.
4. Restore: serial recognition, notification, cards/settings/name back;
   Spotify login backup (opt-in).
5. Sync groups with tombstones, merge on join, trash.
6. New image, `server=` in `boxify.txt`, test: reflash → tap on the phone →
   the box is back.
