// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Register Editor visual canvas: pure state logic (no DOM) so it is unit
// tested. Positions are millimetres from the sheet's top-left corner and are
// stored on draft.entry.canvas (backend workforce.Canvas).

export const PAPERS = {A4: [210, 297], A3: [297, 420], Letter: [215.9, 279.4]};
export const HEADER_KINDS = [
  ['title', 'Title'], ['act_rule', 'Act / Rule'], ['establishment', 'Establishment name'], ['period', 'Period'], ['signature', 'Signature / footer'],
];
export const MIN_MM = 4;

export function paperSize(c) {
  const [w, h] = PAPERS[c?.paper] || PAPERS.A4;
  return c?.orientation === 'portrait' ? [w, h] : [h, w];
}
const r1 = v => Math.round(v * 10) / 10;
export function snap(v, grid, on = true) { return on && grid > 0 ? r1(Math.round(v / grid) * grid) : r1(v); }
export function clamp(v, lo, hi) { return Math.min(Math.max(v, lo), Math.max(lo, hi)); }

// autoLayout places every block as the automatic renderer would: centred
// title and Act line, establishment and period side by side, columns in one
// strip in structured order (widths by heading length), signature bottom right.
export function autoLayout(entry, opts = {}) {
  const c = {enabled: true, paper: opts.paper || 'A4', orientation: opts.orientation || entry?.orientation || 'landscape', margin_mm: 10, grid_mm: 5, snap: true, blocks: []};
  const [pw, ph] = paperSize(c);
  const m = c.margin_mm, inner = pw - 2 * m;
  c.blocks.push({id: 'title', kind: 'title', label: 'Title', x: r1(m + inner * 0.15), y: m, w: r1(inner * 0.7), h: 14});
  c.blocks.push({id: 'act_rule', kind: 'act_rule', label: 'Act / Rule', x: r1(m + inner * 0.15), y: m + 15, w: r1(inner * 0.7), h: 8});
  c.blocks.push({id: 'establishment', kind: 'establishment', label: 'Establishment name', x: m, y: m + 26, w: r1(inner * 0.48), h: 10});
  c.blocks.push({id: 'period', kind: 'period', label: 'Period', x: r1(m + inner * 0.52), y: m + 26, w: r1(inner * 0.48), h: 10});
  const cols = entry?.columns || [];
  const weights = cols.map(col => Math.min(Math.max(String(col.label || '').length, 3), 30));
  const total = weights.reduce((a, b) => a + b, 0) || 1;
  let x = m;
  cols.forEach((col, i) => {
    const w = i === cols.length - 1 ? r1(pw - m - x) : r1(inner * weights[i] / total);
    c.blocks.push({id: 'col-' + col.key, kind: 'column', ref: col.key, label: col.label || col.key, x: r1(x), y: m + 42, w: Math.max(w, 1), h: 14});
    x += w;
  });
  c.blocks.push({id: 'signature', kind: 'signature', label: 'Signature / footer', x: r1(pw - m - inner * 0.35), y: r1(ph - m - 16), w: r1(inner * 0.35), h: 14});
  return c;
}

export function findBlock(c, id) { return c?.blocks?.find(b => b.id === id); }

// moveBlock moves a block by (dx, dy) mm, snapped and kept on the sheet.
export function moveBlock(c, id, dx, dy, from) {
  const b = findBlock(c, id); if (!b) return null;
  const [pw, ph] = paperSize(c);
  const o = from || b;
  b.x = clamp(snap(o.x + dx, c.grid_mm, c.snap), 0, pw - b.w);
  b.y = clamp(snap(o.y + dy, c.grid_mm, c.snap), 0, ph - b.h);
  return b;
}

// resizeBlock drags an edge or corner handle (n, s, e, w, ne, nw, se, sw).
export function resizeBlock(c, id, handle, dx, dy, from) {
  const b = findBlock(c, id); if (!b) return null;
  const [pw, ph] = paperSize(c);
  const o = from || {...b};
  let {x, y, w, h} = o;
  const s = v => snap(v, c.grid_mm, c.snap);
  if (handle.includes('e')) w = s(o.x + o.w + dx) - x;
  if (handle.includes('s')) h = s(o.y + o.h + dy) - y;
  if (handle.includes('w')) { const nx = clamp(s(o.x + dx), 0, o.x + o.w - MIN_MM); w = o.x + o.w - nx; x = nx; }
  if (handle.includes('n')) { const ny = clamp(s(o.y + dy), 0, o.y + o.h - MIN_MM); h = o.y + o.h - ny; y = ny; }
  w = clamp(r1(w), MIN_MM, pw - x); h = clamp(r1(h), MIN_MM, ph - y);
  Object.assign(b, {x: r1(x), y: r1(y), w, h});
  return b;
}

// syncColumns adds blocks for new columns (to the right of the strip),
// drops blocks of removed columns and refreshes labels.
export function syncColumns(c, columns) {
  const keys = new Set(columns.map(col => col.key));
  c.blocks = c.blocks.filter(b => b.kind !== 'column' || keys.has(b.ref));
  const [pw] = paperSize(c);
  const m = c.margin_mm || 10;
  for (const col of columns) {
    const b = c.blocks.find(x => x.kind === 'column' && x.ref === col.key);
    if (b) { b.label = col.label || col.key; continue; }
    const strip = c.blocks.filter(x => x.kind === 'column');
    const right = strip.reduce((a, x) => Math.max(a, x.x + x.w), m);
    const y = strip[0]?.y ?? m + 42;
    const w = 20;
    c.blocks.push({id: 'col-' + col.key, kind: 'column', ref: col.key, label: col.label || col.key, x: r1(Math.min(right, pw - m - w)), y, w, h: 14});
  }
  return c;
}

// columnOrder returns the column keys left to right as drawn.
export function columnOrder(c) {
  return c.blocks.filter(b => b.kind === 'column').slice().sort((a, b) => a.x - b.x || a.y - b.y).map(b => b.ref);
}
// orderColumns reorders the structured columns to the canvas order.
export function orderColumns(columns, c) {
  const order = columnOrder(c);
  const pos = new Map(order.map((k, i) => [k, i]));
  return columns.slice().sort((a, b) => (pos.get(a.key) ?? 1e9) - (pos.get(b.key) ?? 1e9));
}
// relayColumns lays the column blocks out in the structured order (keeping
// each width) when the structured order was changed.
export function relayColumns(c, columns) {
  const blocks = new Map(c.blocks.filter(b => b.kind === 'column').map(b => [b.ref, b]));
  const placed = columns.map(col => blocks.get(col.key)).filter(Boolean);
  if (!placed.length) return c;
  if (columnOrder(c).join('|') === placed.map(b => b.ref).join('|')) return c;
  let x = Math.min(...placed.map(b => b.x));
  for (const b of placed) { b.x = r1(x); x += b.w; }
  return c;
}

export function overlaps(c) {
  const out = [];
  const hb = c.blocks.filter(b => b.kind !== 'column');
  for (let i = 0; i < hb.length; i++) for (let j = i + 1; j < hb.length; j++) {
    const a = hb[i], b = hb[j];
    if (a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h) out.push([a.id, b.id]);
  }
  return out;
}
export function outOfBounds(c) {
  const [pw, ph] = paperSize(c);
  return c.blocks.filter(b => b.x < 0 || b.y < 0 || b.x + b.w > pw + 0.01 || b.y + b.h > ph + 0.01 || b.w <= 0 || b.h <= 0).map(b => b.id);
}
