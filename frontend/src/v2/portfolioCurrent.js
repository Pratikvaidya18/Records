// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Marks the portfolio card and table row for the client already open in
// this tab. The portfolio page owns the markup; this only adds the label
// and the row highlight after it renders.

const BADGE = 'current-client';

function badge() {
  const el = document.createElement('span');
  el.className = 'r-badge r-accent o-current';
  el.dataset.test = BADGE;
  el.textContent = 'Current client';
  return el;
}

let painting = false;

export function markCurrentClient(root) {
  if (!root || painting) return;
  painting = true;
  try {
    const name = root.querySelector('[data-test=active-client] strong')?.textContent?.trim() || '';
    root.querySelectorAll('.o-card').forEach(card => {
      const on = card.classList.contains('active');
      if (on) {
        if (card.getAttribute('aria-current') !== 'true') card.setAttribute('aria-current', 'true');
      } else if (card.hasAttribute('aria-current')) card.removeAttribute('aria-current');
      const existing = card.querySelector('[data-test=current-client]');
      if (on && !existing) {
        const h = card.querySelector('h2');
        if (h) h.insertAdjacentElement('afterend', badge());
        else card.prepend(badge());
      } else if (!on && existing) existing.remove();
    });
    root.querySelectorAll('table.r-table tbody tr').forEach(tr => {
      const cell = tr.querySelector('td strong')?.textContent?.trim() || '';
      const on = Boolean(name) && cell === name;
      if (tr.classList.contains('is-current-client') !== on) tr.classList.toggle('is-current-client', on);
      if (on) {
        if (tr.getAttribute('aria-current') !== 'true') tr.setAttribute('aria-current', 'true');
      } else if (tr.hasAttribute('aria-current')) tr.removeAttribute('aria-current');
      const existing = tr.querySelector('[data-test=current-client]');
      if (on && !existing) tr.querySelector('td')?.append(badge());
      else if (!on && existing) existing.remove();
    });
  } finally {
    painting = false;
  }
}
