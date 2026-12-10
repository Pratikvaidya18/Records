// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Returns direct-entry gaps (7 and 8 of the returns paths check): the Help
// guide names the no-register-run workbench path, and the Generate file
// component no longer carries a stale claim about which returns have a file.
import {test, expect} from 'vitest';
import src from '../src/v2/components/ReturnFile.vue?raw';
import {JOURNEYS} from '../src/v2/help/library.js';

test('Help: the returns guide says the workbench needs no register run', () => {
  const g = JOURNEYS.find(j => j.id === 'returns');
  const first = g.steps.find(s => s.screen === 'Returns overview');
  expect(first.do).toMatch(/workbench/i);
  expect(first.do).toMatch(/no register run/i);
  expect(first.do).toContain('the same way you supplied the register data');
});

test('ReturnFile: no stale format claim and no unused GENERATABLE pattern', () => {
  expect(src).not.toContain('format_not_supported');
  expect(src).not.toContain('GENERATABLE');
  expect(src).toContain('statement');
});
