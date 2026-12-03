#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Render the /restart portal's frames (PORTAL_FRAMES=<dir> go test -run TestPortalFrames ./internal/client)
as a frame strip PNG per tier, drawing block, quadrant and sextant cells geometrically (so the strip does not
depend on a font having them). Needs Pillow.

usage: python3 scripts/portal_strip.py <dir>     writes <dir>/<tier>.png
"""
import json
import os
import sys

from PIL import Image, ImageDraw, ImageFont

CW, CH = 8, 16
QUAD = {' ': 0, '▘': 1, '▝': 2, '▀': 3, '▖': 4, '▌': 5, '▞': 6, '▛': 7, '▗': 8, '▚': 9, '▐': 10, '▜': 11, '▄': 12, '▙': 13, '▟': 14, '█': 15}


def sextant_bits(cp):
    v = cp - 0x1FB00 + 1
    if v >= 21:
        v += 1
    if v >= 42:
        v += 1
    return v


def font():
    for p in ("/System/Library/Fonts/Menlo.ttc", "/System/Library/Fonts/Monaco.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"):
        if os.path.exists(p):
            return ImageFont.truetype(p, 13)
    return ImageFont.load_default()


def draw_frame(grid, fnt):
    rows, cols = len(grid), len(grid[0])
    im = Image.new("RGB", (cols * CW, rows * CH))
    d = ImageDraw.Draw(im)
    for j, row in enumerate(grid):
        for i, c in enumerate(row):
            x, y = i * CW, j * CH
            fg, bg, ch = tuple(c["fg"]), tuple(c["bg"]), c["c"]
            d.rectangle([x, y, x + CW - 1, y + CH - 1], fill=bg)
            cp = ord(ch)
            if ch in QUAD:
                b = QUAD[ch]
                for k, (dx, dy) in enumerate([(0, 0), (1, 0), (0, 1), (1, 1)]):
                    if b >> k & 1:
                        d.rectangle([x + dx * CW // 2, y + dy * CH // 2, x + (dx + 1) * CW // 2 - 1, y + (dy + 1) * CH // 2 - 1], fill=fg)
            elif 0x1FB00 <= cp <= 0x1FB3B:
                b = sextant_bits(cp)
                for k in range(6):
                    if b >> k & 1:
                        dx, dy = k % 2, k // 2
                        d.rectangle([x + dx * CW // 2, y + dy * CH // 3, x + (dx + 1) * CW // 2 - 1, y + (dy + 1) * CH // 3 - 1], fill=fg)
            elif ch.strip():
                d.text((x, y + 1), ch, fill=fg, font=fnt)
    return im


def main():
    src = sys.argv[1]
    fnt = font()
    for name in sorted(os.listdir(src)):
        if not name.endswith(".json"):
            continue
        data = json.load(open(os.path.join(src, name)))
        frames = [draw_frame(g, fnt) for g in data["frames"]]
        w, h = frames[0].size
        per = (len(frames) + 1) // 2
        strip = Image.new("RGB", (per * (w + 8) + 8, 2 * (h + 28) + 8), (40, 40, 48))
        sd = ImageDraw.Draw(strip)
        for k, (f, lab) in enumerate(zip(frames, data["labels"])):
            r, c = (0, k) if k < per else (1, k - per)
            x, y = 8 + c * (w + 8), 8 + r * (h + 28)
            strip.paste(f, (x, y + 20))
            sd.text((x, y), lab, fill=(230, 230, 230), font=fnt)
        strip.save(os.path.join(src, name[:-5] + ".png"))
        print("wrote", name[:-5] + ".png")


if __name__ == "__main__":
    main()
