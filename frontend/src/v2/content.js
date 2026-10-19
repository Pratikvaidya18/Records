// CMS copy (ADM01, workstream E): the public site reads published copy from
// GET /api/v2/content and falls back to the built-in text in
// content/copy-defaults.json for every block not overridden.
//
// Rich text is a small safe subset rendered from plain text: everything is
// HTML-escaped first, then **bold**, *italic* and [label](https://…) links
// (http and https only) are applied. No HTML from the server is ever used.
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

/** Safe subset → HTML: escape, then bold, italic, http(s) links, line breaks. */
export function richText(s) {
  let out = escapeHtml(s);
  const links = [];
  out = out.replace(/\[([^[\]\n]{1,120})\]\((https?:\/\/[^\s()<>"]{1,500})\)/g, (m, label, href) => {
    links.push(`<a href="${href}" target="_blank" rel="noopener noreferrer nofollow">${label}</a>`);
    return `\u0000${links.length - 1}\u0000`;
  });
  out = out.replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>').replace(/\*([^*\n]+)\*/g, '<em>$1</em>');
  out = out.replace(/\u0000(\d+)\u0000/g, (m, i) => links[Number(i)]).replace(/\n/g, '<br>');
  return out;
}

/** A "lines" block split into its lines (rendered with <br> between). */
export const copyLines = (key, blocks) => copy(key, blocks).split('\n');
