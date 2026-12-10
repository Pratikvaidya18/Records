// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// The *-live tests drive the real synthetic legacy API (backend started with
// RECORDS_DEVELOPMENT_MODE=synthetic-only). When nothing answers on that
// address they are skipped with a note saying so, instead of failing on
// ECONNREFUSED. When the API does answer they run and report what it does.
// Known (10 Dec 2026): against a current API these tests still fail. Since
// 7955a5c the legacy /api/* needs a signed-in session and binds client_id to
// the signed-in organisation, and these tests still call it anonymously with
// their own client_id values. They need porting before they can pass.
import {test as vitestTest, it as vitestIt} from 'vitest';

async function answers(base) {
  try {
    const res = await fetch(base + '/api/health', {signal: AbortSignal.timeout(2000)});
    return res.ok;
  } catch {
    return false;
  }
}

export async function liveApi(base = 'http://127.0.0.1:8080') {
  const up = await answers(base);
  const note = `skipped: no synthetic Records API answers on ${base}/api/health; start the backend with RECORDS_DEVELOPMENT_MODE=synthetic-only to run this live test`;
  const gate = run => up ? run : (name, ...rest) => run(name, ctx => ctx.skip(note), ...rest.filter(a => typeof a !== 'function'));
  return {up, note, test: gate(vitestTest), it: gate(vitestIt)};
}
