#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
"""Turn the Relay Beacon (scripts/beacon.svg, the WaypointMU mark) into wpmu's startup art.

usage: python3 scripts/beacon_art.py > internal/client/startup_art.txt

It reads the SVG's own shapes (paths of M, L and A commands, circles, a group rotate, round dots
from stroke-dasharray "0 n"), samples them onto a pixel grid two pixels per terminal cell (one
upper-half block holds two), and writes the grid with its palette. internal/client/startupart.go
draws it in 24-bit, 256 or 16 colours, or as plain ASCII. Standard library only.

The output format: "P <key> <r> <g> <b> <ansi16> <ascii>" lines name the palette (ansi16 is the
0..15 colour used on 16-colour terminals, ascii the character of the plain fallback), then "G" and
one line per pixel row, '.' for transparent.
"""
import math
import os
import re
import sys
import xml.etree.ElementTree as ET

HERE = os.path.dirname(os.path.abspath(__file__))
SVG = os.path.join(HERE, "beacon.svg")
SCALE = 1.75  # SVG units per pixel: the 64 box becomes about 36 pixels; cropped, 32 x 30 (15 rows)
SS = 4  # samples per pixel, per axis
CUTOFF = 0.38  # coverage that lights a pixel
THIN = {"bm-arcs": 0.5, "bm-diamond": 0.7}  # stroke width factors for the terminal

# palette: the beacon's gradient in four steps, the core, the route
BEAM = [(0x2E, 0xE6, 0xD6), (0x27, 0xD3, 0xD3), (0x20, 0xBD, 0xD0), (0x19, 0xA7, 0xCE)]
PALETTE = [
    ("a", BEAM[0], 14, "#"),
    ("b", BEAM[1], 14, "#"),
    ("c", BEAM[2], 6, "#"),
    ("d", BEAM[3], 6, "#"),
    ("o", (0xFF, 0xB5, 0x47), 11, "@"),
    ("r", (0x6F, 0x8D, 0xA8), 8, "."),
]


def colour_of(el, parent_style):
    """The paint of an element: 'beam' (the gradient), 'core', 'route' or None."""
    s = (el.get("style", "") + ";" + el.get("stroke", "") + ";" + el.get("fill", "") + ";" + parent_style)
    if "beam" in s:
        return "beam"
    if "--brand-core" in s:
        return "core"
    if "--brand-route" in s:
        return "route"
    return None


def arc_points(x1, y1, rx, ry, phi, large, sweep, x2, y2, n=48):
    """SVG endpoint arc to points (the SVG spec's centre parameterisation, F.6.5)."""
    phi = math.radians(phi)
    c, s = math.cos(phi), math.sin(phi)
    dx, dy = (x1 - x2) / 2, (y1 - y2) / 2
    x1p, y1p = c * dx + s * dy, -s * dx + c * dy
    lam = (x1p * x1p) / (rx * rx) + (y1p * y1p) / (ry * ry)
    if lam > 1:
        rx, ry = rx * math.sqrt(lam), ry * math.sqrt(lam)
    num = rx * rx * ry * ry - rx * rx * y1p * y1p - ry * ry * x1p * x1p
    den = rx * rx * y1p * y1p + ry * ry * x1p * x1p
    k = math.sqrt(max(0.0, num / den)) * (-1 if large == sweep else 1)
    cxp, cyp = k * rx * y1p / ry, -k * ry * x1p / rx
    cx, cy = c * cxp - s * cyp + (x1 + x2) / 2, s * cxp + c * cyp + (y1 + y2) / 2

    def ang(ux, uy, vx, vy):
        a = math.atan2(ux * vy - uy * vx, ux * vx + uy * vy)
        return a

    t1 = ang(1, 0, (x1p - cxp) / rx, (y1p - cyp) / ry)
    dt = ang((x1p - cxp) / rx, (y1p - cyp) / ry, (-x1p - cxp) / rx, (-y1p - cyp) / ry)
    if not sweep and dt > 0:
        dt -= 2 * math.pi
    elif sweep and dt < 0:
        dt += 2 * math.pi
    pts = []
    for i in range(n + 1):
        t = t1 + dt * i / n
        px, py = rx * math.cos(t), ry * math.sin(t)
        pts.append((c * px - s * py + cx, s * px + c * py + cy))
    return pts


def path_polylines(d):
    toks = re.findall(r"[MLA]|-?\d*\.?\d+", d)
    lines, cur, i, cmd = [], [], 0, None
    while i < len(toks):
        if toks[i] in "MLA":
            cmd = toks[i]
            i += 1
        if cmd == "M":
            if len(cur) > 1:
                lines.append(cur)
            cur = [(float(toks[i]), float(toks[i + 1]))]
            i += 2
        elif cmd == "L":
            cur.append((float(toks[i]), float(toks[i + 1])))
            i += 2
        elif cmd == "A":
            rx, ry, phi, large, sweep, x, y = (float(t) for t in toks[i : i + 7])
            x1, y1 = cur[-1]
            cur.extend(arc_points(x1, y1, rx, ry, phi, int(large), int(sweep), x, y)[1:])
            i += 7
    if len(cur) > 1:
        lines.append(cur)
    return lines


def rotate(pts, a, cx, cy):
    c, s = math.cos(math.radians(a)), math.sin(math.radians(a))
    return [(c * (x - cx) - s * (y - cy) + cx, s * (x - cx) + c * (y - cy) + cy) for x, y in pts]


def seg_dist(px, py, a, b):
    (x1, y1), (x2, y2) = a, b
    vx, vy = x2 - x1, y2 - y1
    L = vx * vx + vy * vy
    t = 0 if L == 0 else max(0, min(1, ((px - x1) * vx + (py - y1) * vy) / L))
    return math.hypot(px - x1 - t * vx, py - y1 - t * vy)


def shapes():
    """Everything drawn, in painting order: (kind, paint, data)."""
    ns = {"s": "http://www.w3.org/2000/svg"}
    root = ET.parse(SVG).getroot()
    out = []

    def walk(el, style, width, dash, rot):
        tag = el.tag.split("}")[-1]
        style = el.get("style", "") + ";" + el.get("stroke", "") + ";" + style
        width = float(el.get("stroke-width", width))
        dash = el.get("stroke-dasharray", dash)
        m = re.match(r"rotate\(([-\d.]+) ([-\d.]+) ([-\d.]+)\)", el.get("transform", ""))
        if m:
            rot = tuple(float(v) for v in m.groups())
        if tag == "defs" or "glow" in el.get("class", "") or float(el.get("opacity", "1")) < 0.9:
            return
        if tag == "path":
            paint = colour_of(el, style)
            # thinner strokes than the vector mark: at two pixels per cell the arcs would run together
            width = width * THIN.get(el.get("class", ""), 1.0)
            for pl in path_polylines(el.get("d")):
                if rot:
                    pl = rotate(pl, *rot)
                if dash and dash.split()[0] == "0":
                    step, dots, carry = float(dash.split()[1]), [], 0.0
                    dots.append(pl[0])
                    for a, b in zip(pl, pl[1:]):
                        seg = math.dist(a, b)
                        t = step - carry
                        while t <= seg:
                            dots.append((a[0] + (b[0] - a[0]) * t / seg, a[1] + (b[1] - a[1]) * t / seg))
                            t += step
                        carry = seg - (t - step)
                    out.append(("dots", paint, (dots, width / 2)))
                else:
                    out.append(("line", paint, (pl, width / 2)))
        elif tag == "circle":
            paint = colour_of(el, "") or colour_of(el, style)
            cx, cy = float(el.get("cx")), float(el.get("cy"))
            if rot:
                (cx, cy), = rotate([(cx, cy)], *rot)
            out.append(("disc", paint, ((cx, cy), float(el.get("r")))))
        for ch in el:
            walk(ch, style, width, dash, rot)

    walk(root, "", 1.0, None, None)
    return out


def covered(kind, data, x, y):
    if kind == "disc":
        (cx, cy), r = data
        return math.hypot(x - cx, y - cy) <= r
    if kind == "dots":
        pts, r = data
        return any(math.hypot(x - px, y - py) <= r for px, py in pts)
    pl, r = data
    return any(seg_dist(x, y, a, b) <= r for a, b in zip(pl, pl[1:]))


def main():
    sh = shapes()
    n = int(64 / SCALE)
    grid = [["." for _ in range(n)] for _ in range(n)]
    for j in range(n):
        for i in range(n):
            for kind, paint, data in sh:
                hits = sum(
                    covered(kind, data, (i + (a + 0.5) / SS) * SCALE, (j + (b + 0.5) / SS) * SCALE)
                    for a in range(SS)
                    for b in range(SS)
                )
                if hits / (SS * SS) >= CUTOFF and paint:
                    if paint == "beam":  # the gradient runs from the top left to the bottom right
                        t = min(3, max(0, int(((i + j) / (2 * n)) * 4)))
                        grid[j][i] = "abcd"[t]
                    else:
                        grid[j][i] = "o" if paint == "core" else "r"
    # crop to what is drawn, keeping an even number of rows
    rows = [j for j in range(n) if any(c != "." for c in grid[j])]
    cols = [i for i in range(n) if any(grid[j][i] != "." for j in range(n))]
    top, bot = rows[0], rows[-1] + 1
    if (bot - top) % 2:
        bot += 1
    out = sys.stdout
    out.write("# wpmu startup art: generated by scripts/beacon_art.py from scripts/beacon.svg; do not edit\n")
    for key, (r, g, b), a16, asc in PALETTE:
        out.write(f"P {key} {r} {g} {b} {a16} {asc}\n")
    out.write("G\n")
    for j in range(top, bot):
        out.write("".join(grid[j][cols[0] : cols[-1] + 1]) + "\n")


if __name__ == "__main__":
    main()
