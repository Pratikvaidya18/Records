// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// CMS copy (ADM01, workstream E): the public site reads published copy from
// GET /api/v2/content and falls back to the built-in text in
// content/copy-defaults.json for every block not overridden.
//
// Rich text is a small safe subset parsed from plain text into tokens and
// rendered as Vue nodes: **bold**, *italic* and [label](https://…) links (http
// and https only). Copy is never inserted as HTML.
import {reactive} from 'vue';
import defaults from './content/copy-defaults.json';
import {api} from './api.js';

export const COPY_BLOCKS = defaults.blocks;
export const COPY_DEFAULTS = Object.fromEntries(defaults.blocks.map(b => [b.key, b.default]));

export const publishedCopy = reactive({version: 0, blocks: {}, loaded: false});
let pending = null;
/** Load the published copy once (force: reload). Failures keep the built-in text. */
export function loadCopy(force = false) {
  if (!pending || force) {
    pending = api('/content').then(r => {
      publishedCopy.version = Number(r?.version) || 0;
      publishedCopy.blocks = r?.blocks && typeof r.blocks === 'object' ? r.blocks : {};
    }).catch(() => {}).finally(() => { publishedCopy.loaded = true; });
  }
  return pending;
}

/** The text of a block: the override (published, or a draft for preview) or the built-in text. */
export function copy(key, blocks = publishedCopy.blocks) {
  const v = blocks?.[key];
  if (typeof v === 'string' && v.trim()) return v;
  return COPY_DEFAULTS[key] ?? '';
}

const ESC = {'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'};
export const escapeHtml = s => String(s ?? '').replace(/[&<>"']/g, c => ESC[c]);

const LINK = /\[([^[\]\n]{1,120})\]\((https?:\/\/[^\s()<>"]{1,500})\)/g;
const EMPH = /\*\*([^*\n]+)\*\*|\*([^*\n]+)\*/g;

function emphasis(text, out) {
  let last = 0;
  for (const m of text.matchAll(EMPH)) {
    if (m.index > last) out.push({t: 'text', text: text.slice(last, m.index)});
    out.push(m[1] !== undefined ? {t: 'b', text: m[1]} : {t: 'i', text: m[2]});
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push({t: 'text', text: text.slice(last)});
}

/**
 * The safe subset as tokens: text, bold, italic, http(s) links and line
 * breaks. Rendered as Vue nodes (RichText.vue), never as HTML, so copy can
 * contain no markup at all.
 */
export function richTokens(s) {
  const out = [];
  String(s ?? '').split('\n').forEach((line, i) => {
    if (i) out.push({t: 'br'});
    let last = 0;
    for (const m of line.matchAll(LINK)) {
      if (m.index > last) emphasis(line.slice(last, m.index), out);
      out.push({t: 'a', text: m[1], href: m[2]});
      last = m.index + m[0].length;
    }
    if (last < line.length) emphasis(line.slice(last), out);
  });
  return out;
}

/** A "lines" block split into its lines (rendered with <br> between). */
export const copyLines = (key, blocks) => copy(key, blocks).split('\n');
