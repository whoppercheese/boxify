# Install on a Raspberry Pi

> A ready-made SD card image is planned. Until then, a box is set up from a standard Raspberry Pi OS with one script.

## 1. Flash Raspberry Pi OS

With [Raspberry Pi Imager](https://www.raspberrypi.com/software/):

1. Device: your Pi model. OS: **Raspberry Pi OS (other) → Raspberry Pi OS Lite (64-bit)**.
2. In the customisation step:
   - hostname `boxify` (the web UI will be at `http://boxify.local/`)
   - user `pi` (any password)
   - your WLAN and its country
   - time zone and keyboard
   - **SSH on, public key only**, with the key of the computer you set the box up from
3. Write the card, put it in the Pi, power on, wait a few minutes for the first boot.

## 2. Provision

From a computer with Go and the repository checked out:

```sh
tools/deploy-pi.sh pi@boxify.local
```

This builds `boxify-agent` for arm64, copies it with the sounds to the Pi and runs [`deploy/pi/provision.sh`](../deploy/pi/provision.sh), which

- installs go-librespot (pinned release) and the agent as services,
- configures audio (default: HiFiBerry DAC/MiniAmp; `AUDIO=usb` or `AUDIO=headphones`) with a mixer so status sounds play over music,
- finds the USB RFID reader,
- makes go-librespot wait for the clock (no RTC on the Pi),
- turns off what a music box doesn't need (Bluetooth, swap, apt timers, …),
- prepares the setup hotspot.

Options are environment variables, e.g. `AUDIO=usb READER_DEVICE=/dev/input/by-id/… tools/deploy-pi.sh pi@boxify.local`. Running it again updates the box. Reboot once after the first run (`REBOOT=1`).

## 3. Connect Spotify

Open `http://boxify.local/` → **More** → Spotify. Open the link, log in with the Spotify **Premium** account of the box and confirm the code. Done – the login is stored on the box.

## 4. Cards

Put a card on the box. The web UI shows "New card detected" → **Assign** → search Spotify or paste a share link → save. Put the card on again: it plays.

Coming from a Phoniebox? See [DEVELOPMENT.md](DEVELOPMENT.md#importing-from-a-phoniebox) or use **More → Import from Phoniebox**.

## WLAN away from home

Add more networks (grandparents, your phone's hotspot) under **More → WLAN** while at home.

If the box finds no known WLAN for 45 seconds, it opens its own WLAN **`boxify-setup`** (password `boxify-setup`) and plays a setup sound. Join it with a phone: the setup page opens by itself (otherwise open `http://10.42.0.1/`). Pick the WLAN, enter the password – the box connects and plays the ready sound.

While nobody uses the setup page, the box tries its saved networks every 3 minutes, so it finds its way back by itself when e.g. the router at home was only restarting.

Networks with a login page (hotels, trains) don't work; use a phone hotspot instead.
