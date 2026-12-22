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
| **Case** | – | wooden box, 3D print ([parametric case](../hardware/case/README.md)), toy box | Leave room for the speaker and make sure the reader is close to the surface where cards are placed (a few mm of wood is fine). |
| Buttons | optional, later | GPIO push buttons | Planned, not in the first release. |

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
| Case | 3D-printed, see [hardware/case](../hardware/case/README.md) (draft) |

**Power bank tips from the reference build:**
- Charging while playing only works if the power bank supports **pass-through charging**; many switch their output off briefly when the charger is plugged in or out, which reboots the Pi.
- Every extra cable and connector costs voltage. Keep the cable from the power bank to the Pi short and thick; check `vcgencmd get_throttled` (boxify shows undervoltage in the web UI).
