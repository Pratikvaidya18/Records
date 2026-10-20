// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Synthetic stand-in for the wages.complymgmt.ai proposal API, for screenshots
// only (port 8119). It is not a wage engine: it raises each employee's basic
// pay to half of the gross pay it was sent, with a fixed evidence string.
import { createServer } from 'node:http'
const asOf = new Date(Date.now() - 3600e3).toISOString()
const cap = { Contract: 'records.wages.proposal.v1', Provider: 'synthetic-only', EngineVersion: 'fixture-1', RuleVersion: 'fixture-r1', Jurisdiction: 'IN', Category: 'code-on-wages-s2y',
  AsOf: asOf, ValidUntil: new Date(Date.now() + 6 * 3600e3).toISOString(), Fields: ['basic_pay', 'gross_pay'], Currency: 'INR', MoneyScale: 2, Check: true, Restructure: true }
createServer((req, res) => {
  let b = ''
  req.on('data', c => { b += c })
  req.on('end', () => {
    res.setHeader('Content-Type', 'application/json')
    if (req.url === '/v1/capabilities') return res.end(JSON.stringify(cap))
    let q
    try { q = JSON.parse(b) } catch { q = {} }
    if (!Array.isArray(q.Rows)) { console.error('unexpected request', req.method, req.url, b.slice(0, 300)); res.statusCode = 400; return res.end('{}') }
    const changes = []
    for (const r of q.Rows) {
      const basic = r.Values.basic_pay, gross = r.Values.gross_pay
      if (!basic || !gross) continue
      const half = Math.ceil(Number(gross.Decimal) * 50) / 100
      if (half > Number(basic.Decimal)) changes.push({ Token: r.Token, Field: 'basic_pay', Old: basic, New: { ...basic, Decimal: half.toFixed(2) }, Evidence: ['synthetic fixture: basic raised to 50% of gross'] })
    }
    res.end(JSON.stringify({ RequestID: q.RequestID, SnapshotHash: q.SnapshotHash, Scope: q.Scope, Rules: q.Rules, Capability: q.Capability, Changes: q.Mode === 'check' ? [] : changes,
      Evidence: ['synthetic fixture, not a wage engine'], Warnings: ['Synthetic provider used for screenshots only'] }))
  })
}).listen(8119, '127.0.0.1')
