# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Synthetic scanned salary sheets for the OCR benchmark (workstream U).

Writes, for each sheet, a printed, a skewed and a handwriting-style PNG, an
image-only PDF of the printed one, and the truth as CSV. Synthetic data only.

    python3 -I tools/ocr_bench/make_scans.py OUT_DIR [SHEETS]
"""

import csv
import math
import random
import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageFont

FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
HAND = "/usr/share/fonts/truetype/liberation/LiberationSerif-Italic.ttf"
COLS = ["Emp Code", "Name", "Designation", "Days", "Basic", "HRA", "Gross", "PF", "Net Pay"]
FIRST = ["Asha", "Ravi", "Meena", "Kiran", "Suresh", "Lata", "Imran", "Divya", "Arun", "Neha", "Vijay", "Pooja"]
LAST = ["Rao", "Kumar", "Patil", "Singh", "Nair", "Shah", "Das", "Iyer", "Khan", "Gupta", "Joshi", "Reddy"]
DESIG = ["Operator", "Helper", "Fitter", "Clerk", "Driver", "Supervisor", "Packer", "Welder"]
WIDTHS = [190, 300, 260, 110, 170, 150, 170, 140, 180]


def sheet_rows(rng, n=12):
    rows = [COLS]
    for i in range(n):
        basic = rng.randrange(9000, 30000)
        hra = basic * 40 // 100
        gross = basic + hra
        pf = min(basic, 15000) * 12 // 100
        rows.append([f"SYN{1000 + i}", f"{rng.choice(FIRST)} {rng.choice(LAST)}", rng.choice(DESIG), str(rng.randrange(20, 27)),
                     str(basic), str(hra), str(gross), str(pf), str(gross - pf)])
    return rows


def draw_printed(rows):
    img = Image.new("L", (2480, 300 + 70 * len(rows)), 255)
    d = ImageDraw.Draw(img)
    font = ImageFont.truetype(FONT, 30)
    d.text((60, 60), "SYNTHETIC SALARY REGISTER - SEPTEMBER 2026", font=font, fill=0)
    y = 160
    for r in rows:
        x = 60
        for v, w in zip(r, WIDTHS):
            d.text((x, y), v, font=font, fill=0)
            x += w
        y += 70
    return img


def draw_hand(rows, rng):
    img = Image.new("L", (2480, 300 + 80 * len(rows)), 250)
    y = 160
    for r in rows:
        x = 60
        for v, w in zip(r, WIDTHS):
            cx = x
            for ch in v:
                size = rng.randrange(30, 38)
                font = ImageFont.truetype(HAND, size)
                glyph = Image.new("L", (size * 2, size * 2), 0)
                ImageDraw.Draw(glyph).text((size // 3, size // 4), ch, font=font, fill=rng.randrange(170, 255))
                glyph = glyph.rotate(rng.uniform(-8, 8), resample=Image.BICUBIC)
                img.paste(0, (cx, y + rng.randrange(-4, 5)), glyph)
                cx += int(font.getlength(ch)) + rng.randrange(0, 4)
            x += w + 20
        y += 80
    return add_noise(img, rng, 0.02).filter(ImageFilter.GaussianBlur(0.6))


def add_noise(img, rng, amount):
    px = img.load()
    for _ in range(int(img.width * img.height * amount)):
        px[rng.randrange(img.width), rng.randrange(img.height)] = rng.randrange(0, 256)
    return img


def skew(img, rng):
    out = img.rotate(rng.choice([-1, 1]) * rng.uniform(1.5, 3.0), resample=Image.BICUBIC, expand=True, fillcolor=255)
    return add_noise(out, rng, 0.01).filter(ImageFilter.GaussianBlur(0.8))


def main():
    out = Path(sys.argv[1])
    n = int(sys.argv[2]) if len(sys.argv) > 2 else 3
    out.mkdir(parents=True, exist_ok=True)
    for s in range(n):
        rng = random.Random(1000 + s)
        rows = sheet_rows(rng)
        with open(out / f"sheet{s}.truth.csv", "w", newline="", encoding="utf-8") as f:
            csv.writer(f).writerows(rows)
        printed = draw_printed(rows)
        printed.save(out / f"sheet{s}.printed.png", dpi=(300, 300))
        printed.save(out / f"sheet{s}.printed.pdf", resolution=300)
        skew(printed.copy(), rng).save(out / f"sheet{s}.skewed.png", dpi=(300, 300))
        draw_hand(rows, rng).save(out / f"sheet{s}.handwritten.png", dpi=(300, 300))
    print(f"{n} synthetic sheets in {out} ({math.prod([n, 4])} images and PDFs)")


if __name__ == "__main__":
    main()
