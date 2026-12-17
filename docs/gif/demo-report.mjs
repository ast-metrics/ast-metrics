// Browser half of the README demo: a short tour of the HTML report.
// Usage: node demo-report.mjs <report-dir> <output-dir>
// Needs playwright-core and a Chrome or Chromium (CHROME=/path/to/binary, default: the installed Google Chrome).
import { chromium } from 'playwright-core';
import { pathToFileURL } from 'node:url';
import { join, resolve } from 'node:path';

const [reportDir, outDir] = process.argv.slice(2).map((p) => resolve(p));
const size = { width: 1280, height: 860 };

// Playwright videos have no pointer: draw one so the viewer sees each click coming.
const cursor = () => {
  window.addEventListener('DOMContentLoaded', () => {
    const dot = document.createElement('div');
    dot.style.cssText = 'position:fixed;z-index:2147483647;pointer-events:none;width:22px;height:22px;'
      + 'margin:-3px 0 0 -3px;transition:transform .15s;'
      + 'background:no-repeat url("data:image/svg+xml,'
      + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 22 22"><path d="M3 2l14 9-6 1.5L8 19z" fill="#111" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>')
      + '")';
    const saved = sessionStorage.getItem('demo-cursor');
    const [x, y] = saved ? JSON.parse(saved) : [640, 400];
    dot.style.left = x + 'px';
    dot.style.top = y + 'px';
    document.body.appendChild(dot);
    document.addEventListener('mousemove', (e) => {
      dot.style.left = e.clientX + 'px';
      dot.style.top = e.clientY + 'px';
      sessionStorage.setItem('demo-cursor', JSON.stringify([e.clientX, e.clientY]));
    });
    document.addEventListener('mousedown', () => { dot.style.transform = 'scale(.8)'; });
    document.addEventListener('mouseup', () => { dot.style.transform = ''; });
  });
};

const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : { channel: 'chrome' });
const context = await browser.newContext({
  viewport: size,
  recordVideo: { dir: outDir, size },
});
await context.addInitScript(cursor);
const page = await context.newPage();
const pause = (ms) => page.waitForTimeout(ms);
let at = { x: 640, y: 400 };

async function moveTo(locator) {
  const box = await locator.boundingBox();
  const to = { x: box.x + Math.min(box.width / 2, 40), y: box.y + box.height / 2 };
  await page.mouse.move(at.x, at.y);
  await page.mouse.move(to.x, to.y, { steps: 25 });
  at = to;
}

async function click(locator) {
  await moveTo(locator);
  await pause(250);
  await Promise.all([page.waitForLoadState('load'), locator.click()]);
  await page.mouse.move(at.x, at.y);
}

async function scroll(dy, ms) {
  await page.evaluate((d) => window.scrollBy({ top: d, behavior: 'smooth' }), dy);
  await pause(ms);
}

await page.goto(pathToFileURL(join(reportDir, 'index.html')).href);
await page.mouse.move(at.x, at.y);
await pause(2800);                       // the verdict
await scroll(640, 2600);                 // architecture and code map
await scroll(-640, 600);

const sidebar = page.locator('nav[aria-label="Report sections"]');
const group = sidebar.locator('summary', { hasText: 'Architecture' });
await moveTo(group);
await pause(200);
await group.click();
await pause(500);
await click(sidebar.getByRole('link', { name: 'Map', exact: true }));
await pause(2600);                       // layers of the architecture

await click(sidebar.getByRole('link', { name: 'Dependencies', exact: true }));
await pause(1200);
await scroll(380, 3800);                 // the graph settles

await page.close();
await context.close();
await browser.close();
