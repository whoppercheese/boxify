# Hardware

What you need to build a boxify box. Nothing here is exotic: a Raspberry Pi, a way to make sound, a USB RFID reader, some cards and a power supply.

> Status: the software is not released yet. The part list reflects the design in [SPEC.md](SPEC.md) and the reference build below; it will be confirmed during development.

## Parts

| Part | Required | Options | Notes |
|---|---|---|---|
| **Raspberry Pi** | yes | Pi 3B / 3B+, Pi 4, Pi 5, Pi Zero 2 W | 64-bit OS, built-in WLAN. 1 GB RAM is enough. Pi Zero 2 W is the smallest and cheapest; Pi 3B is the reference. Pi 1/2/Zero (v1) are **not** supported (no arm64). |
| **microSD card** | yes | 16–32 GB, A1/A2 rated, from a known brand | The root filesystem is read-only; a small `/data` partition holds settings, login and cache. A second card is handy for upgrades and testing. |
| **Audio output** | yes | see [Audio](#audio) | I²S DAC (e.g. HiFiBerry), I²S amplifier board, USB sound card, or the Pi's headphone jack. |
| **Speaker** | yes | passive speaker + amplifier board, or active speaker | Depends on the audio option. |
| **RFID reader** | yes | USB reader in keyboard mode | See [RFID](#rfid-reader-and-cards). |
| **RFID cards / tags** | yes | cards, key fobs, stickers – matching the reader's frequency | One per album/playlist, plus a few command cards (stop, next, previous, volume). |
| **Power** | yes | official Pi power supply, or a power bank with ≥ 5 V / 2.5 A continuous | Undervoltage causes crashes and dropouts. Many power banks are too weak or switch off at low load. Use a short, thick USB cable. |
| **Case** | – | wooden box, 3D print, toy box | Leave room for the speaker and make sure the reader is close to the surface where cards are placed (a few mm of wood is fine). |
| Buttons | optional | momentary push buttons (e.g. arcade buttons) | Volume, next/previous, play/pause, power – see [Buttons](#buttons). |

## Audio

| Option | Pros | Cons |
|---|---|---|
| **I²S DAC** (e.g. HiFiBerry DAC+ Zero / DAC+ Light, other PCM5102A boards) + active speaker or amplifier | Clean sound, no noise | Needs an amplifier or active speaker. No hardware volume control (boxify uses software volume anyway). |
| **I²S amplifier board** (e.g. HiFiBerry MiniAmp, MAX98357A boards) + passive speaker | Compact, one board drives the speaker directly | Limited power (a few watts), plenty for a kids' box |
| **USB sound card** + active speaker | Cheap, works with any Pi | Another USB device; quality varies |
| **Pi headphone jack** (Pi 3/4) + active speaker | No extra parts | Audible noise/hiss on many boards; Pi 5 and Zero 2 W have no jack |

The I²S options need one line in `/boot/firmware/config.txt` (e.g. `dtoverlay=hifiberry-dac`); the provisioning script will take care of it.

## RFID reader and cards

boxify's first release supports **USB readers that behave like a keyboard**: they "type" the card number followed by Enter. These are cheap, need no drivers or wiring, and are common in Phoniebox builds.

- **Frequency must match the cards.** The two common types:
  - **125 kHz** (EM4100/EM4102 and similar): cards often have the ID printed on them; the reader usually outputs a 10-digit number.
  - **13.56 MHz** (MIFARE Classic, NTAG21x): more variety in form factors (stickers, coins, wristbands).
  - Some readers support both ("ID/IC" readers).
- Buy cards and reader together, or check the reader's supported card types.
- The reader should output a **fixed-length number + Enter**. boxify reads any digits-only ID; very short IDs are rejected as noise.
- Planned for later: RC522 (SPI, 13.56 MHz) and PN532 modules wired to the GPIO header, behind the same reader interface.

**Cards:** plain white cards can be printed or covered with stickers (album cover, picture). Command cards (stop, next, previous, volume up/down, shuffle) are just ordinary cards assigned to a command in the web UI.

## Buttons

Buttons are optional; cards and command cards work without them. Each button is wired between a free GPIO pin and **GND** – no resistors, no extra board (the Pi's internal pull-up is used). Momentary buttons with flat connectors (arcade buttons) plus female jumper wires work without soldering.

The kernel turns each button into a media key (`gpio-key` overlay, debounced by the kernel) and box-agent maps the keys to commands, so the volume limit applies as with cards. Holding a volume button keeps changing the volume.

| Function | Default GPIO | Header pin | Key |
|---|---|---|---|
| `vol_up` – louder | 17 | 11 | `KEY_VOLUMEUP` |
| `vol_down` – quieter | 27 | 13 | `KEY_VOLUMEDOWN` |
| `next` – next track | 22 | 15 | `KEY_NEXTSONG` |
| `prev` – previous track | 23 | 16 | `KEY_PREVIOUSSONG` |
| `play_pause` | 24 | 18 | `KEY_PLAYPAUSE` |
| `stop` | – | – | `KEY_STOPCD` |
| `power` – off, and on again | 3 | 5 | (`gpio-shutdown`) |
| GND | | 6, 9, 14, 20, 25, 30, 34, 39 | |

- **Pins to avoid:** GPIO 18–21 (I²S sound boards), 16 and 26 with a HiFiBerry MiniAmp (mute/shutdown of the power stage, per [HiFiBerry](https://hifiberry.com/?p=64904)), 2 and 3 when something uses I²C, 7–11 when an SPI reader is used later. Free on a Pi with a HiFiBerry DAC/MiniAmp: 4, 5, 6, 12, 13, 17, 22, 23, 24, 25, 27.
- **Power button:** only **GPIO 3** can switch a Pi on again after it was shut down (by the button or by the idle shutdown). Pressing it while the box runs shuts it down cleanly.
- `play_pause` pauses and resumes; when the album has finished it starts the last card again.

**Setup:** set `buttons=` in `boxify.txt` before the first start (SD image), or `BUTTONS=` for `provision.sh`:

```
buttons=default                                   # the default GPIOs above (without power)
buttons=vol_up:17,vol_down:27,next:22,prev:23,power:3
```

This writes one line per button into the boxify block of `/boot/firmware/config.txt`, e.g. `dtoverlay=gpio-key,gpio=17,keycode=115,label=vol_up`; the buttons work after the next reboot. To add buttons to a box that is already set up, run `provision.sh` again with `BUTTONS=…` (e.g. `BUTTONS=default tools/deploy-pi.sh pi@boxify.local`), or add such lines by hand. Runs without `BUTTONS` keep the buttons; `BUTTONS=none` removes them.

**Assigning commands in the web UI:** *Settings → Buttons*. Press a button on the box: it appears in the list and lights up; choose what it does (applies right away). A new button starts with the command of its key from the table above, so `buttons=default` works without the web UI. Commands: those of command cards except "set volume", plus pause and continue, or nothing. Assignments are stored per box on the data partition and are part of the export/backup. *Forget* (trash icon) removes a button; pressed again it starts with its default.

box-agent finds the button devices by itself (input devices with media keys that are not keyboards). The defaults for new buttons can be changed in `agent.yaml` (rarely needed):

```yaml
buttons:
  enabled: true              # default
  keys:                      # defaults for buttons the box hasn't seen yet
    KEY_F1: random_card
    KEY_STOPCD: ""           # "" = does nothing
```

### Parts for buttons

| Part | Notes |
|---|---|
| Momentary push buttons, one per function | Arcade buttons (24 or 30 mm, with microswitch and 2.8 or 4.8 mm flat tabs) are sturdy and easy for small hands. Any normally-open push button works. |
| Wires | One wire per button to its GPIO pin, plus one ground wire chained from button to button. Ready-made cables with flat connectors (often included with arcade button sets, including a "daisy chain" ground cable) avoid crimping. |
| Connection to the Pi | Female jumper wires (Dupont) on the free header pins. A sound board on the header usually covers the pins: then solder the wires to the header pins on the **underside of the Pi**, or use a GPIO header doubler/splitter if there is room. |
| Optional | Heat-shrink tubing; a 5th button on GPIO 3 as power button. |

## Network

The box needs WLAN with internet access (Spotify streaming). Home WLAN, a relative's WLAN or a phone hotspot all work; networks with a login page (hotels, trains) do not. Several networks can be stored; with no known network the box opens a setup WLAN (`boxify-setup`, see [INSTALL.md](INSTALL.md#wlan-away-from-home)).

## Spotify

A **Spotify Premium** account is required. Only one device per account can play at a time, so a box shares its account's playback with phones, computers and other boxes on the same account. A family plan member account per box avoids conflicts.

## Reference build

The box the project is developed on (converted from a Phoniebox):

| Part | Used |
|---|---|
| Raspberry Pi | Raspberry Pi 3 Model B (1 GB) |
| Audio | HiFiBerry MiniAmp (PCM5102A DAC + 2 × 3 W amplifier, overlay `hifiberry-dac`, no hardware mixer) |
| Speaker | the two drivers of a small 10 W stereo PC speaker set (Speedlink TWOXO), taken out of their housings and wired directly to the MiniAmp |
| RFID reader | neuftec USB RFID reader for EM4100 (125 kHz); reports as "SYC ID&IC USB Reader" (USB ID `ffff:0035`), keyboard mode, outputs a 10-digit number + Enter |
| Cards | EM4100 125 kHz cards (ISO card size, 50-pack) |
| Power | power bank inside the case; a USB extension cable (male/female) runs from its charging input to a socket drilled through the case, so it can be charged from outside without opening the box. Current power bank is **too weak** (undervoltage measured) and will be replaced. |
| Case | *to be documented* |

**Power bank tips from the reference build:**
- Charging while playing only works if the power bank supports **pass-through charging**; many switch their output off briefly when the charger is plugged in or out, which reboots the Pi.
- Every extra cable and connector costs voltage. Keep the cable from the power bank to the Pi short and thick; check `vcgencmd get_throttled` (boxify shows undervoltage in the web UI).
