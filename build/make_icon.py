"""Render the application icon.

Draws a rounded square with a padlock on it, at four times the target size
and then downsamples, which is how the edges stay smooth without any image
library. The same drawing routine produces the tray icon and the large
source image that the Windows executable resource is built from.
"""

import math
import struct
import sys
import zlib

# The accent colour of the interface, so the window and the app agree.
TOP = (92, 124, 250)
BOTTOM = (59, 91, 219)
SS = 4  # supersampling factor


def rounded_rect(x, y, w, h, r):
    """Return True when the point is inside a rounded rectangle."""
    if not (x <= x + w and y <= y + h):
        return False
    cx = min(max(x, x + r), x + w - r)
    cy = min(max(y, y + r), y + h - r)
    dx, dy = x - cx, y - cy
    return dx * dx + dy * dy <= r * r


def draw(size):
    """Render the icon at the given size and return the pixel rows."""
    big = size * SS
    rows = []

    # Geometry, in fractions of the canvas. The padlock takes up a good
    # part of the canvas, because a title bar shows it at sixteen pixels.
    shackle_cx, shackle_cy = 0.5, 0.36
    shackle_out, shackle_in = 0.185, 0.112
    body_x0, body_x1 = 0.275, 0.725
    body_y0, body_y1 = 0.34, 0.70
    body_r = 0.055
    hole_cx, hole_cy, hole_r = 0.5, 0.475, 0.048
    slot_x0, slot_x1 = 0.468, 0.532
    slot_y1 = 0.60
    plate_r = 0.215

    for by in range(big):
        y = (by + 0.5) / big
        row = []
        for bx in range(big):
            x = (bx + 0.5) / big

            # The plate.
            if not rounded_rect(x, y, 1.0, 1.0, plate_r):
                row.append((0, 0, 0, 0))
                continue

            # Vertical gradient for the plate.
            t = min(max(y, 0.0), 1.0)
            plate = (
                int(TOP[0] + (BOTTOM[0] - TOP[0]) * t),
                int(TOP[1] + (BOTTOM[1] - TOP[1]) * t),
                int(TOP[2] + (BOTTOM[2] - TOP[2]) * t),
            )

            # The shackle, the upper half of a ring.
            dx, dy = x - shackle_cx, y - shackle_cy
            dist = math.hypot(dx, dy)
            if shackle_in <= dist <= shackle_out and y <= shackle_cy:
                plate = (255, 255, 255)

            # The body.
            if rounded_rect(x - body_x0, y - body_y0,
                            body_x1 - body_x0, body_y1 - body_y0, body_r):
                plate = (255, 255, 255)

            # The keyhole, punched back out to the plate colour.
            if math.hypot(x - hole_cx, y - hole_cy) <= hole_r:
                plate = (TOP[0], TOP[1], TOP[2])
            if slot_x0 <= x <= slot_x1 and hole_cy <= y <= slot_y1:
                plate = (TOP[0], TOP[1], TOP[2])

            row.append((plate[0], plate[1], plate[2], 255))
        rows.append(row)

    # Downsample, averaging the colour weighted by the coverage.
    out = []
    for y in range(size):
        row = []
        for x in range(size):
            r = g = b = a = 0
            for sy in range(SS):
                for sx in range(SS):
                    pr, pg, pb, pa = rows[y * SS + sy][x * SS + sx]
                    r += pr * pa
                    g += pg * pa
                    b += pb * pa
                    a += pa
            n = SS * SS
            if a == 0:
                row.append((0, 0, 0, 0))
            else:
                row.append((r // a, g // a, b // a, a // n))
        out.append(row)
    return out


def write_png(path, rows):
    height = len(rows)
    width = len(rows[0])
    raw = b""
    for row in rows:
        raw += b"\x00" + b"".join(struct.pack("BBBB", *px) for px in row)

    def chunk(tag, data):
        body = tag + data
        return (struct.pack(">I", len(data)) + body
                + struct.pack(">I", zlib.crc32(body) & 0xffffffff))

    png = b"\x89PNG\r\n\x1a\n"
    png += chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0))
    png += chunk(b"IDAT", zlib.compress(raw, 9))
    png += chunk(b"IEND", b"")
    with open(path, "wb") as f:
        f.write(png)
    return len(png)


if __name__ == "__main__":
    for target, out in ((256, "build/appicon.png"), (32, "trayicon.png")):
        size = write_png(out, draw(target))
        print(f"{out}: {target}x{target}, {size} bytes")
    sys.exit(0)
