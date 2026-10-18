#!/usr/bin/env python3
"""Assemble the product walkthrough MP4 from a Playwright run.

Run the journeys first with video on, for example:
  RECORDS_E2E_VIDEO=1 RECORDS_E2E_SLOWMO=200 RECORDS_E2E_CAPTION_MS=2600 \
  RECORDS_E2E_BUILD=<commit> RECORDS_E2E_ARTIFACTS=<dir>/artifacts \
  npx playwright test e2e/product-journey.spec.js --output <dir>/results
then:
  python3 -I qa/make_product_video.py <dir> <build-id>

Builds <dir>/records-product-walkthrough.mp4 with a title card, one card per
scenario, every recorded browser segment in order, and chapters taken from
the on-screen captions (each caption records which video file it belongs to).
Nothing is synthesised: every frame after the title cards is a recording of
the real application.
"""
import json, os, subprocess, sys, datetime

out, build = sys.argv[1], sys.argv[2]
font = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'backend', 'render', 'fonts', 'LiberationSans-Regular.ttf')
caps = [json.loads(l) for l in open(os.path.join(out, 'artifacts', 'captions.jsonl'), encoding='utf-8')]
results = os.path.join(out, 'results')

# Locate every webm by basename.
webm = {}
for root, _, files in os.walk(results):
    for f in files:
        if f.endswith('.webm'):
            webm[f] = os.path.join(root, f)

# Order scenarios and their segments by first caption.
order, segs, titles = [], {}, {}
for c in caps:
    t = c['test']
    if t not in segs:
        order.append(t)
        segs[t] = []
        titles[t] = c.get('title', t)
    if c.get('video') and c['video'] not in segs[t]:
        segs[t].append(c['video'])
# Playwright renames each test's own page recording to video.webm in that
# test's output directory once the test ends; only extra contexts keep their
# page@<hash>.webm name. Resolve a renamed recording through the test's
# output directory (logged as "dir"; older runs: matched by scenario id).
dirs = {}
for c in caps:
    if c.get('dir'):
        dirs.setdefault(c['test'], c['dir'])
for t in order:
    if t not in dirs:
        hits = [os.path.join(results, d) for d in os.listdir(results) if ('-%s-' % t) in d]
        if len(hits) == 1:
            dirs[t] = hits[0]
    renamed = os.path.join(dirs.get(t, ''), 'video.webm')
    for v in segs[t]:
        if v not in webm and os.path.exists(renamed):
            webm[v] = renamed
missing = [v for t in order for v in segs[t] if v not in webm]
if missing:
    sys.exit('video files not found: %s' % missing)


def run(*a):
    subprocess.run(a, check=True)


def card(path, secs, lines, size=34):
    draw, y = [], 330 - 30 * len(lines)
    for line in lines:
        line = line.replace('\\', '').replace(':', r'\:').replace("'", '’').replace('%', r'\%')
        draw.append(f"drawtext=fontfile={font}:text='{line}':fontcolor=white:fontsize={size}:x=(w-text_w)/2:y={y}")
        y += int(size * 1.7)
    draw.append("drawbox=x=0:y=0:w=iw:h=8:color=0xE6671A:t=fill")
    run('ffmpeg', '-loglevel', 'error', '-y', '-f', 'lavfi', '-i', f'color=c=0x1F2328:s=1440x900:d={secs}:r=30',
        '-vf', ','.join(draw), '-c:v', 'libx264', '-pix_fmt', 'yuv420p', path)


def dur(p):
    return float(subprocess.run(['ffprobe', '-v', 'error', '-show_entries', 'format=duration', '-of', 'csv=p=0', p],
                                capture_output=True, text=True, check=True).stdout)


stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y-%m-%d %H:%M UTC')
parts, chapters, t0 = [], [], 0.0
title = os.path.join(out, 'p000-title.mp4')
card(title, 6, ['Records by Karma — product walkthrough', f'Build {build}   |   recorded {stamp}',
                'Synthetic demo company. Outputs are not legally certified.',
                'Real UI, API, compliance engine and renderer. Payment is TEST MODE.'])
parts.append(title)
chapters.append((0.0, 'Title, build and date'))
t0 += dur(title)
for i, t in enumerate(order, 1):
    c = os.path.join(out, f'p{i:03d}-card.mp4')
    name = titles[t]
    head, _, rest = name.partition(' ')
    card(c, 3, [head, rest[:70], rest[70:140]] if len(rest) > 70 else [head, rest], 36)
    parts.append(c)
    chapters.append((t0, name))
    t0 += dur(c)
    for j, v in enumerate(segs[t]):
        seg = os.path.join(out, f'p{i:03d}-{j}.mp4')
        run('ffmpeg', '-loglevel', 'error', '-y', '-i', webm[v], '-vf',
            'scale=1440:900:force_original_aspect_ratio=decrease,pad=1440:900:(ow-iw)/2:(oh-ih)/2,fps=30',
            '-c:v', 'libx264', '-preset', 'medium', '-crf', '21', '-pix_fmt', 'yuv420p', seg)
        for cap in caps:
            if cap['test'] == t and cap.get('video') == v:
                chapters.append((t0 + cap['ms'] / 1000.0, f"{t}: {cap['text']}"))
        parts.append(seg)
        t0 += dur(seg)

lst = os.path.join(out, 'concat.txt')
with open(lst, 'w') as f:
    for p in parts:
        f.write(f"file '{p}'\n")
joined = os.path.join(out, 'joined.mp4')
run('ffmpeg', '-loglevel', 'error', '-y', '-f', 'concat', '-safe', '0', '-i', lst, '-c', 'copy', joined)
total = dur(joined)
chapters.sort()
meta = [';FFMETADATA1', 'title=Records by Karma — product walkthrough (build %s)' % build]
md = ['# Video chapters — build %s, recorded %s' % (build, stamp), '', '| Time | Chapter |', '|---|---|']
for k, (s, text) in enumerate(chapters):
    e = chapters[k + 1][0] if k + 1 < len(chapters) else total
    meta += ['[CHAPTER]', 'TIMEBASE=1/1000', f'START={int(s * 1000)}', f'END={int(e * 1000)}',
             'title=' + text.replace('=', r'\=').replace(';', r'\;').replace('#', r'\#')]
    md.append(f'| {int(s) // 60:02d}:{int(s) % 60:02d} | {text} |')
open(os.path.join(out, 'chapters.ffmeta'), 'w', encoding='utf-8').write('\n'.join(meta) + '\n')
open(os.path.join(out, 'CHAPTERS.md'), 'w', encoding='utf-8').write('\n'.join(md) + '\n')
final = os.path.join(out, 'records-product-walkthrough.mp4')
run('ffmpeg', '-loglevel', 'error', '-y', '-i', joined, '-i', os.path.join(out, 'chapters.ffmeta'),
    '-map_metadata', '1', '-map_chapters', '1', '-c', 'copy', '-movflags', '+faststart', final)
for p in parts + [joined, lst]:
    os.remove(p)
print(final, '%.1fs' % total, len(chapters), 'chapters')
