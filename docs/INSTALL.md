# Install on a Raspberry Pi

Two ways:

- **A – SD card image (recommended):** write the boxify image to a card, done. The system is read-only, so pulling the plug can't damage it.
- **B – script:** turn a standard Raspberry Pi OS into a box over SSH (for development; the system stays writable).

## A. SD card image

1. Download `boxify-<version>-arm64.img.xz` from the [releases](https://github.com/whoppercheese/boxify/releases) (64-bit; tested on a Pi 3B, meant to run on Pi 4/5 and Zero 2 W too).
2. Write it with [Raspberry Pi Imager](https://www.raspberrypi.com/software/) → *Choose OS* → *Use custom*. No customisation needed: the Imager offers none for own images, the WLAN is set up from the phone. For SSH access (developers) put your public key into `ssh_key=` in `boxify.txt` (next step; read on every start, so it can be added later too).
3. Optional: open the small `bootfs` partition of the card (any computer can) and edit **`boxify.txt`**: WLAN country (default `DE`), box name (default `boxify`), sound output (default HiFiBerry DAC/MiniAmp), setup WLAN password, GPIO buttons (`buttons=`, see [HARDWARE.md](HARDWARE.md#buttons)), `ssh_key` for SSH access. Country and name set in Raspberry Pi Imager are kept unless set here.
4. Put the card into the box and switch it on. The first start takes about two minutes and restarts once: the data partition grows to the card size, the settings are applied, the system becomes read-only.
5. The box plays the **setup sound** and opens the WLAN **`boxify-setup`** (password `boxify-setup`). Join it with a phone, the setup page opens by itself – add your WLAN. Then put the phone back into your WLAN and open **`http://boxify.local/`**.
6. Continue with [Connect Spotify](#3-connect-spotify).

Cards, settings, saved WLANs and the Spotify login live on the data partition and survive restarts. Updates: a new image, or – for developers – `sudo boxify-rw on` (writable, reboots), update, `sudo boxify-rw off`.

## B. Script

### 1. Flash Raspberry Pi OS

With [Raspberry Pi Imager](https://www.raspberrypi.com/software/):

1. Device: your Pi model. OS: **Raspberry Pi OS (other) → Raspberry Pi OS Lite (64-bit)**.
2. In the customisation step:
   - hostname `boxify` (the web UI will be at `http://boxify.local/`)
   - user `pi` (any password)
   - your WLAN and its country
   - time zone and keyboard
   - **SSH on, public key only**, with the key of the computer you set the box up from
3. Write the card, put it in the Pi, power on, wait a few minutes for the first boot.

### 2. Provision

From a computer with Go and the repository checked out:

```sh
tools/deploy-pi.sh pi@boxify.local
```

This builds `boxify-agent` for arm64, copies it with the sounds to the Pi and runs [`deploy/pi/provision.sh`](../deploy/pi/provision.sh), which

- installs go-librespot (pinned release) and the agent as services,
- configures audio (default: HiFiBerry DAC/MiniAmp; `AUDIO=usb` or `AUDIO=headphones`) with a mixer so status sounds play over music,
- finds the USB RFID reader,
- sets up optional GPIO buttons (`BUTTONS=default`, see [HARDWARE.md](HARDWARE.md#buttons)),
- makes go-librespot wait for the clock (no RTC on the Pi),
- turns off what a music box doesn't need (Bluetooth, swap, apt timers, desktop target, …) for a short boot ([BOOT.md](BOOT.md)),
- prepares the setup hotspot.

Options are environment variables, e.g. `AUDIO=usb READER_DEVICE=/dev/input/by-id/… tools/deploy-pi.sh pi@boxify.local`. Running it again updates the box. Reboot once after the first run (`REBOOT=1`).

## 3. Connect Spotify

Open `http://boxify.local/` → **System** → Spotify. Open the link, log in with the Spotify **Premium** account of the box and confirm the code. Done – the login is stored on the box.

## 4. Cards

Put a card on the box. The web UI shows "New card detected" → **Assign** → search Spotify or paste a share link → save. Put the card on again: it plays.

Coming from a Phoniebox? See [DEVELOPMENT.md](DEVELOPMENT.md#importing-from-a-phoniebox) or use **System → Import from Phoniebox**.

## Several boxes: names

Each box has one name: its address in the home network (`name.local`), its
name in the Spotify app and on the server. Give each box its own name –
either `name=` in `boxify.txt` before the first start, or later under
**System → Name** (music stops for a moment; the box is then reached at the
new address). With a server, the server follows; renaming a box on the
server's status page renames the box too. Two boxes with the same name both
work, but the second one gets an address like `boxify-2.local`.

## With a boxify server (optional)

With a [companion server](COMPANION.md) in the home network the box finds it
by itself and asks to be added: approve it on the server's status page (the
box shows the same 4-digit code under **System → Server**). For a server in
another network put its address into `server=` in `boxify.txt`.

**Setting up a box again** (new SD card, same Pi): flash, start, set up the
WLAN as above – the server recognises the box, sends a notification, and
after one click on *Add* (preselected: *replaces <name>*) the box has its
cards, settings and – if *Keep the Spotify login on the server* was on – its
Spotify login back. No pairing with Spotify needed.

## WLAN away from home

Add more networks (grandparents, your phone's hotspot) under **System → WLAN** while at home.

If the box finds no known WLAN for 45 seconds, it opens its own WLAN **`boxify-setup`** (password `boxify-setup`) and plays a setup sound. Join it with a phone: the setup page opens by itself (otherwise open `http://10.42.0.1/`). Type the WLAN name (exactly as the phone shows it) and the password – the box connects and plays the ready sound.

While nobody uses the setup page, the box tries its saved networks every 3 minutes, so it finds its way back by itself when e.g. the router at home was only restarting.

Networks with a login page (hotels, trains) don't work; use a phone hotspot instead.
