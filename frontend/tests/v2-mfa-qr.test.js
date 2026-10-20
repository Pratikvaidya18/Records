// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream K: the server's two-factor enrolment QR codes decode, with an
// independent decoder (jsQR), to the exact otpauth:// address. The SVGs are
// the Go encoder's output (backend TestQRFixturesMatchEncoder keeps
// tests/fixtures/mfa-qr.json equal to it).
import {test, expect} from 'vitest';
import jsQR from 'jsqr';
import cases from './fixtures/mfa-qr.json';

/** Rasterises the SVG's unit squares ("M x yh1v1h-1z") at scale px per module. */
function raster(svg, px = 4) {
  const n = Number(/viewBox="0 0 (\d+) \d+"/.exec(svg)[1]);
  const w = n * px;
  const data = new Uint8ClampedArray(w * w * 4).fill(255);
  for (const [, x, y] of svg.matchAll(/M(\d+) (\d+)h1v1h-1z/g)) {
    for (let dy = 0; dy < px; dy++) {
      for (let dx = 0; dx < px; dx++) {
        const i = ((Number(y) * px + dy) * w + Number(x) * px + dx) * 4;
        data[i] = data[i + 1] = data[i + 2] = 0;
      }
    }
  }
  return {data, w};
}

test('three enrolment QR codes of different sizes decode to their exact otpauth addresses', () => {
  expect(cases).toHaveLength(3);
  expect(new Set(cases.map(c => c.version)).size).toBe(3);
  for (const c of cases) {
    const {data, w} = raster(c.svg);
    const res = jsQR(data, w, w, {inversionAttempts: 'dontInvert'});
    expect(res, `version ${c.version} did not decode`).not.toBeNull();
    expect(res.data).toBe(c.uri);
    expect(res.version).toBe(c.version);
    expect(c.uri).toMatch(/^otpauth:\/\/totp\/.+\?.*secret=[A-Z2-7]+/);
  }
});
