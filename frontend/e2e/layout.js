// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Layout check shared by the responsive and tour journeys: runs in the page
// and lists every element that spills out of the viewport or out of its
// parent box (a button wider than its card, a label running past its column).
// Content inside a scrolling or clipping container (tables in .r-table-wrap,
// truncated names) and fixed layers (the closed navigation drawer, dialogs)
// is not an overflow. The document itself must not scroll sideways.
export function findOverflow() {
  const vw = document.documentElement.clientWidth
  const doc = { scrollWidth: Math.max(document.documentElement.scrollWidth, document.body.scrollWidth), clientWidth: vw }
  const clips = el => /(auto|scroll|hidden|clip)/.test(getComputedStyle(el).overflowX)
  const name = el => {
    let d = el.tagName.toLowerCase()
    if (el.id) d += '#' + el.id
    if (typeof el.className === 'string' && el.className.trim()) d += '.' + el.className.trim().split(/\s+/).slice(0, 3).join('.')
    return d + ' "' + (el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40) + '"'
  }
  const out = []
  const root = document.querySelector('.v2-root') || document.body
  for (const el of root.querySelectorAll('*')) {
    if (el.closest('[data-layout-ignore]')) continue
    const s = getComputedStyle(el)
    if (s.display === 'none' || s.visibility === 'hidden' || s.position === 'fixed') continue
    const r = el.getBoundingClientRect()
    if (r.width <= 1 || r.height <= 1) continue
    let p = el.parentElement, clipped = false, fixed = false
    while (p && p !== document.body) {
      const ps = getComputedStyle(p)
      if (ps.position === 'fixed') { fixed = true; break }
      if (clips(p)) { clipped = true; break }
      p = p.parentElement
    }
    if (fixed) continue
    if (s.position === 'absolute') continue
    if (!clipped && r.right > vw + 1) { out.push({ kind: 'viewport', el: name(el), right: Math.round(r.right), viewport: vw }); continue }
    const par = el.parentElement
    if (!par) continue
    const ps = getComputedStyle(par)
    if (ps.display === 'contents' || ps.display === 'inline' || clips(par)) continue
    const pr = par.getBoundingClientRect()
    const limit = pr.right - parseFloat(ps.borderRightWidth || 0)
    if (r.right > limit + 2 && r.left >= pr.left - 1) out.push({ kind: 'parent', el: name(el), parent: name(par), over: Math.round(r.right - limit) })
  }
  return { doc, problems: out }
}

/** Tablet and phone sizes the owner checks (iPad Pro 12.9 and 11 landscape, iPad landscape, iPad Air portrait, phone). */
export const LAYOUT_SIZES = [
  { name: 'ipad-pro-12-landscape', width: 1366, height: 1024 },
  { name: 'ipad-pro-11-landscape', width: 1194, height: 834 },
  { name: 'ipad-landscape', width: 1024, height: 768 },
  { name: 'ipad-air-portrait', width: 820, height: 1180 },
  { name: 'phone', width: 390, height: 844 },
]
