#!/usr/bin/env python3
"""Generate boxify's default status sounds (short, soft sine tones) as WAV files.

Usage: python3 tools/gensounds.py sounds/
Replace the files with your own sounds if you like (16-bit PCM WAV).
"""
import math, struct, sys, wave
from pathlib import Path

RATE = 44100

# Overall level of all sounds (they play on top of the music, at the
# mixer's full level; 0.6 is about -4.5 dB).
GAIN = 0.6


def tone(freq, ms, vol=0.35):
    n = int(RATE * ms / 1000)
    fade = int(RATE * 0.01)
    out = []
    for i in range(n):
        env = min(1.0, i / fade, (n - i) / fade)
        out.append(vol * env * math.sin(2 * math.pi * freq * i / RATE))
    return out

def silence(ms):
    return [0.0] * int(RATE * ms / 1000)

SOUNDS = {
    # rising three-note chime: ready
    "ready": tone(523, 120) + tone(659, 120) + tone(784, 220),
    # two low notes: unknown card
    "unknown": tone(392, 150) + silence(60) + tone(392, 150),
    # falling: Spotify problem
    "error": tone(523, 180) + tone(415, 180) + tone(330, 320),
    # slow double low: no internet / no Spotify session
    "nointernet": tone(262, 300) + silence(150) + tone(262, 300),
    # up-down-up: setup hotspot is open, connect with a phone
    "setup": tone(440, 140) + tone(659, 140) + tone(440, 140) + tone(659, 260),
    # short click on every card (optional)
    "click": tone(1200, 25, 0.25),
}

def main(outdir):
    out = Path(outdir)
    out.mkdir(parents=True, exist_ok=True)
    for name, samples in SOUNDS.items():
        with wave.open(str(out / f"{name}.wav"), "wb") as w:
            w.setnchannels(2)
            w.setsampwidth(2)
            w.setframerate(RATE)
            frames = b"".join(struct.pack("<hh", int(s * GAIN * 32767), int(s * GAIN * 32767)) for s in samples)
            w.writeframes(frames)
        print(out / f"{name}.wav")

if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "sounds")
