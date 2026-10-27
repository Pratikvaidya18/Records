# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Synthetic scanned register pages for the AI evaluation (ai_eval_test.go).

Every name, code and amount is invented. The pages are drawn as printed
tables, then lightly rotated, blurred and speckled so they look like scans.
The expected cell values are written to scans.json next to the images.
PNG files are saved without text chunks (no metadata).

Run: python3 -I make_scans.py <output directory>
"""

import json
import random
import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageFont

FONT = "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf"
BOLD = "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf"

PAGES = [
    {
        "file": "scan1_workmen.png",
        "title": "FORM XIII - Register of Workmen employed by Contractor (synthetic)",
        "headers": ["Sl", "Emp Code", "Name", "Designation", "Date of Joining"],
        "rows": [
            ["1", "SYN001", "Kiran Shetty", "Helper", "01-04-2024"],
            ["2", "SYN002", "Meena Das", "Packer", "15-06-2024"],
            ["3", "SYN003", "Arjun Nair", "Loader", "02-01-2025"],
            ["4", "SYN004", "Farah Khan", "Supervisor", "10-03-2023"],
            ["5", "SYN005", "Ravi Kumar", "Driver", "21-11-2025"],
            ["6", "SYN006", "Lata Joshi", "Helper", "05-08-2026"],
        ],
        "angle": 0.6,
    },
    {
        "file": "scan2_wages.png",
        "title": "Register of Wages - August 2026 - Bengaluru site (synthetic)",
        "headers": ["Emp Code", "Name", "Days", "Basic", "DA", "HRA", "Gross", "PF", "Net"],
        "rows": [
            ["SYN001", "Kiran Shetty", "26", "12000", "1500", "2400", "15900", "1440", "14460"],
            ["SYN002", "Meena Das", "24", "11076", "1385", "2215", "14676", "1329", "13347"],
            ["SYN003", "Arjun Nair", "26", "13300", "1600", "2660", "17560", "1596", "15964"],
            ["SYN004", "Farah Khan", "25", "18000", "2000", "3600", "23600", "2160", "21440"],
            ["SYN005", "Ravi Kumar", "22", "10154", "1269", "2031", "13454", "1218", "12236"],
        ],
        "angle": -0.8,
    },
    {
        "file": "scan3_attendance.png",
        "title": "Attendance summary - September 2026 (synthetic)",
        "headers": ["Emp Code", "Name", "Present", "Absent", "Leave", "OT Hours"],
        "rows": [
            ["SYN001", "Kiran Shetty", "24", "1", "1", "6"],
            ["SYN002", "Meena Das", "22", "2", "2", "0"],
            ["SYN003", "Arjun Nair", "25", "0", "1", "12"],
            ["SYN004", "Farah Khan", "26", "0", "0", "4"],
            ["SYN006", "Lata Joshi", "20", "4", "2", "0"],
        ],
        "angle": 1.2,
    },
]


def draw_page(page, rng):
    font = ImageFont.truetype(FONT, 22)
    bold = ImageFont.truetype(BOLD, 22)
    title_font = ImageFont.truetype(BOLD, 26)
    cols = page["headers"]
    widths = []
    for i, h in enumerate(cols):
        cells = [h] + [r[i] for r in page["rows"]]
        widths.append(max(int(font.getlength(c)) for c in cells) + 36)
    width = sum(widths) + 120
    row_h = 46
    height = 220 + row_h * (len(page["rows"]) + 1)
    img = Image.new("L", (max(width, 900), height), 250)
    d = ImageDraw.Draw(img)
    d.text((60, 50), page["title"], font=title_font, fill=20)
    x0, y0 = 60, 130
    x = x0
    for i, h in enumerate(cols):
        d.rectangle([x, y0, x + widths[i], y0 + row_h], outline=30, width=2)
        d.text((x + 14, y0 + 11), h, font=bold, fill=15)
        x += widths[i]
    for r, row in enumerate(page["rows"]):
        y = y0 + row_h * (r + 1)
        x = x0
        for i, v in enumerate(row):
            d.rectangle([x, y, x + widths[i], y + row_h], outline=60, width=1)
            d.text((x + 14, y + 11), v, font=font, fill=rng.randint(10, 45))
            x += widths[i]
    img = img.rotate(page["angle"], resample=Image.BICUBIC, expand=True, fillcolor=250)
    img = img.filter(ImageFilter.GaussianBlur(0.6))
    px = img.load()
    w, h = img.size
    for _ in range(w * h // 400):
        px[rng.randrange(w), rng.randrange(h)] = rng.randint(120, 200)
    return img


def main(out):
    out = Path(out)
    out.mkdir(parents=True, exist_ok=True)
    rng = random.Random(20261020)
    expected = []
    for page in PAGES:
        draw_page(page, rng).save(out / page["file"], format="PNG", optimize=True)
        expected.append({"file": page["file"], "headers": page["headers"], "rows": page["rows"]})
    (out / "scans.json").write_text(json.dumps(expected, indent=1, ensure_ascii=False) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else ".")
