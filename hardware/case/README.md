# boxify case

A parametric 3D-printable case for the [reference build](../../docs/HARDWARE.md#reference-build) (Raspberry Pi 3B + HiFiBerry MiniAmp, two small drivers, desktop USB RFID reader, power bank). It is written in [OpenSCAD](https://openscad.org); every dimension is a variable at the top of [`boxify-case.scad`](boxify-case.scad).

> Status: **draft v1, not printed yet.** The component sizes are typical values, not measurements, so measure your parts and adjust the parameters before you print.

![front](img/front.png)

Outer size with the default parameters: **174 × 112 × 66 mm** (fits a 210 × 210 mm bed).

## Layout

| Level | What | Why |
|---|---|---|
| floor | power bank, lying flat at the back | heaviest part lowest, so the box is hard to tip over |
| deck | Pi + MiniAmp on a carrier plate over the power bank | |
| top | RFID reader right under a 2 mm top skin | the card outline and note are grooved into the top |
| front | two drivers behind vertical slot grilles (2.4 mm) | too narrow for fingers; no bridges when printing |
| right side | charge socket (panel-mount USB extension) and a slotted window for the power bank's charge LEDs | charge and check the battery without opening |
| left side | SD card slot | swap the card without opening |
| top right | free space for 1–3 arcade buttons (`buttons = 1..3`) | GPIO buttons are planned |

![cutaway](img/cutaway.png) ![inside](img/inside.png)

## Parts

Render each part with `openscad -o <part>.stl -D 'part="<part>"' boxify-case.scad`. Ready-made STLs for the default parameters are in [`stl/`](stl).

| Part | Count | Print orientation | Notes |
|---|---|---|---|
| `shell` | 1 | top face on the bed (as exported) | no supports; brim recommended |
| `bottom` | 1 | as exported | pillars for the deck and a cradle for the power bank |
| `deck` | 1 | as exported | Pi carrier |
| `clamp` | 1 | as exported | holds the reader against the top |
| `spkring` | 2 | as exported | clamps a driver against the front wall |

Material: PETG (tougher, survives drops) or PLA+/PLA. 0.2 mm layers, 4 perimeters, 20 % infill. The shell and bottom can be printed in different colours.

## Hardware

- 4 × M3 heat-set inserts (Ø 4 mm) in the shell corners + 4 × M3 × 8 countersunk screws. To skip the inserts, set the corner holes to 2.6 mm and use self-tapping screws.
- About 20 × M2.5 × 6 self-tapping screws (Pi to deck, deck to pillars, reader clamp, speaker rings)
- 4 × 10 mm self-adhesive rubber feet
- A short angled micro-USB cable from the power bank to the Pi

Kids can't open the box without a screwdriver; there are no loose small parts on the outside.

## Assembly

1. Press the heat-set inserts into the four corner bosses of the shell.
2. Put the reader into the pocket under the top and screw on the clamp bar.
3. Put the drivers into the collars behind the grilles and screw on the rings.
4. Screw the Pi with the MiniAmp onto the deck.
5. Put the power bank into the cradle on the bottom plate (ports facing right), plug in the Pi cable and the charge extension, then screw the deck onto the pillars.
6. Connect the reader and the speakers, then close the box with the four bottom screws.

## Parameters to check first

| Parameter | Default | Measure |
|---|---|---|
| `bank` | 140 × 70 × 16 | power bank L × W × H |
| `led_win_y`, `led_win_w` | 35, 26 | where the charge LEDs are |
| `chg_hole`, `chg_y` | 12.5 × 6.5, 18 | the panel-mount socket of your charge extension |
| `spk_d`, `spk_dep` | 50, 28 | driver diameter and depth |
| `reader` | 104 × 68 × 12 | reader housing |
| `pi_stack` | 21 | height from the Pi board to the top of the HAT |
