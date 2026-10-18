#!/usr/bin/env bash
# Records a walkthrough MP4 by running the real Playwright journeys (no mocks)
# against an already running synthetic API (chromium PDF engine) and Vite.
# Usage: qa/make_walkthrough_video.sh OUTPUT_DIR
# Env: RECORDS_E2E_CHROMIUM (browser for Playwright), optional RECORDS_E2E_BUILD.
set -euo pipefail
out="$(realpath -m "${1:?output directory}")"
repo="$(cd "$(dirname "$0")/.." && pwd)"
font="$repo/backend/render/fonts/LiberationSans-Regular.ttf"
build="${RECORDS_E2E_BUILD:-$(git -C "$repo" rev-parse --short HEAD)$(git -C "$repo" diff --quiet || echo '+dirty')}"
stamp="$(date -u +%Y-%m-%dT%H:%MZ)"
rm -rf "$out" && mkdir -p "$out/artifacts"

cd "$repo/frontend"
rm -rf test-results
RECORDS_E2E_VIDEO=1 RECORDS_E2E_SLOWMO="${RECORDS_E2E_SLOWMO:-250}" RECORDS_E2E_CAPTION_MS="${RECORDS_E2E_CAPTION_MS:-2600}" \
RECORDS_E2E_BUILD="$build" RECORDS_E2E_ARTIFACTS="$out/artifacts" RECORDS_E2E_REPORT="$out/e2e-report.json" \
  npx playwright test | tee "$out/e2e-run.txt"

# One video per test, in test order (PJ-01 then PJ-02).
mapfile -t videos < <(for t in PJ-01 PJ-02; do find test-results -path "*${t}*" -name '*.webm' | head -1; done)
[ "${#videos[@]}" -eq 2 ] && [ -n "${videos[0]}" ] && [ -n "${videos[1]}" ] || { echo "expected two journey videos" >&2; exit 1; }

title() { # $1 file, $2 seconds, $3.. lines
  local f=$1 secs=$2; shift 2; local draw="" y=300
  for line in "$@"; do
    line=${line//:/\\:}; line=${line//\'/}
    draw+="drawtext=fontfile=$font:text='$line':fontcolor=white:fontsize=34:x=(w-text_w)/2:y=$y,"; y=$((y+60))
  done
  ffmpeg -loglevel error -y -f lavfi -i "color=c=0x15283f:s=1440x900:d=$secs:r=30" -vf "${draw%,}" -c:v libx264 -pix_fmt yuv420p "$f"
}
title "$out/00-title.mp4" 5 "Records pilot walkthrough (milestone 1, bounded pilot)" "Build $build  |  recorded $stamp" \
  "Synthetic data only. Draft outputs are legally unqualified." "Real UI, real API, real renderer. Nothing simulated."
title "$out/02-title.mp4" 3 "PJ-02  Missing-data path" "A blank DA value must block the Form XVII draft"
for i in 0 1; do
  ffmpeg -loglevel error -y -i "${videos[$i]}" -vf "scale=1440:900:force_original_aspect_ratio=decrease,pad=1440:900:(ow-iw)/2:(oh-ih)/2,fps=30" \
    -c:v libx264 -preset medium -crf 20 -pix_fmt yuv420p "$out/journey-$i.mp4"
done
printf "file '%s'\n" "$out/00-title.mp4" "$out/journey-0.mp4" "$out/02-title.mp4" "$out/journey-1.mp4" > "$out/concat.txt"
ffmpeg -loglevel error -y -f concat -safe 0 -i "$out/concat.txt" -c copy "$out/joined.mp4"

# Chapters from the caption log (offsets: title card, then PJ-01, then card 2).
dur() { ffprobe -v error -show_entries format=duration -of csv=p=0 "$1"; }
python3 -I - "$out" "$(dur "$out/00-title.mp4")" "$(dur "$out/journey-0.mp4")" "$(dur "$out/02-title.mp4")" "$(dur "$out/joined.mp4")" <<'PY'
import json, sys
out, t0, j0, t2, total = sys.argv[1], *map(float, sys.argv[2:])
rows = [json.loads(l) for l in open(f'{out}/artifacts/captions.jsonl', encoding='utf-8')]
marks = [(0.0, 'Title and build identifier')]
for r in rows:
    base = t0 if r['test'] == 'PJ-01' else t0 + j0 + t2
    marks.append((base + r['ms'] / 1000, f"{r['test']}: {r['text']}"))
marks.sort()
meta = [';FFMETADATA1', 'title=Records pilot walkthrough']
md = ['| Time | Chapter |', '|---|---|']
for i, (start, text) in enumerate(marks):
    end = marks[i + 1][0] if i + 1 < len(marks) else total
    meta += ['[CHAPTER]', 'TIMEBASE=1/1000', f'START={int(start*1000)}', f'END={int(end*1000)}', 'title=' + text.replace('=', '\\=').replace(';', '\\;')]
    md.append(f'| {int(start)//60:02d}:{int(start)%60:02d} | {text} |')
open(f'{out}/chapters.ffmeta', 'w', encoding='utf-8').write('\n'.join(meta) + '\n')
open(f'{out}/CHAPTERS.md', 'w', encoding='utf-8').write('\n'.join(md) + '\n')
PY
ffmpeg -loglevel error -y -i "$out/joined.mp4" -i "$out/chapters.ffmeta" -map_metadata 1 -map_chapters 1 -c copy -movflags +faststart "$out/records-pilot-walkthrough.mp4"
rm -f "$out/joined.mp4" "$out/journey-"*.mp4 "$out/0"*-title.mp4 "$out/concat.txt"
echo "build=$build recorded=$stamp" > "$out/BUILD.txt"
ffprobe -v error -show_entries format=duration:stream=codec_name,width,height,pix_fmt -of default=nw=1 "$out/records-pilot-walkthrough.mp4"
