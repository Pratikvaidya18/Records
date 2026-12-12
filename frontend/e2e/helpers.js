// Shared helpers for the browser journeys: on-screen captions with a build
// stamp, chapter logging and screenshots. Captions describe what the screen
// shows; they never claim a result the page itself does not display.
import { test } from '@playwright/test'
import { fileURLToPath } from 'node:url'
import path from 'node:path'
import fs from 'node:fs'

export const here = path.dirname(fileURLToPath(import.meta.url))
export const outDir = process.env.RECORDS_E2E_ARTIFACTS || path.join(here, '..', 'test-results', 'artifacts')
export const build = process.env.RECORDS_E2E_BUILD || 'local'
export const runTag = process.env.RECORDS_E2E_RUN_TAG || Date.now().toString(36)
const started = new WeakMap()

export function startClock(page) { started.set(page, Date.now()) }

export async function caption(page, text, hold = Number(process.env.RECORDS_E2E_CAPTION_MS || 900)) {
  if (!started.has(page)) started.set(page, Date.now())
  fs.mkdirSync(outDir, { recursive: true })
  const id = test.info().title.split(' ')[0]
  const video = await page.video()?.path().catch(() => null)
  fs.appendFileSync(path.join(outDir, 'captions.jsonl'), JSON.stringify({ test: id, title: test.info().title, dir: test.info().outputDir, video: video ? path.basename(video) : null, ms: Date.now() - started.get(page), text }) + '\n')
  await page.evaluate(([t, b]) => {
    let el = document.getElementById('e2e-caption')
    if (!el) {
      el = document.createElement('div')
      el.id = 'e2e-caption'
      el.setAttribute('aria-hidden', 'true')
      el.style.cssText = 'position:fixed;left:50%;bottom:18px;transform:translateX(-50%);z-index:2147483647;max-width:1120px;padding:12px 22px;border-radius:10px;background:rgba(31,35,40,.94);color:#fff;font:600 19px/1.4 system-ui,sans-serif;box-shadow:0 6px 24px rgba(0,0,0,.3);pointer-events:none;text-align:center;border-top:3px solid #E6671A'
      document.body.appendChild(el)
    }
    el.innerHTML = ''
    const tag = document.createElement('div')
    tag.style.cssText = 'font:500 12px/1.3 system-ui,sans-serif;opacity:.75;margin-bottom:2px'
    tag.textContent = `Records · ComplyMgmt.ai · build ${b} · synthetic demo data`
    el.append(tag, document.createTextNode(t))
  }, [text, build]).catch(() => {})
  await page.waitForTimeout(hold)
}

export async function shot(page, name) {
  fs.mkdirSync(outDir, { recursive: true })
  await page.screenshot({ path: path.join(outDir, `${name}.png`) })
}

export async function center(locator) {
  await locator.first().evaluate(el => el.scrollIntoView({ block: 'center' }))
}
