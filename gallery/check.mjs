// Optional browser smoke test. Run against a local build, never a production site.
import assert from "node:assert/strict";
import { chromium } from "playwright";

const url = new URL(process.argv[2] || "http://127.0.0.1:8000/gallery/");
const browser = await chromium.launch({executablePath: process.env.CHROME_BIN});
try {
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  await page.route("**/*", route => new URL(route.request().url()).origin === url.origin
    ? route.continue() : route.abort());
  await page.goto(url.href);
  const projects = page.locator(".atlas article:visible");
  const count = await projects.count();
  assert(count >= 9);
  for (const width of [320, 390, 1360]) {
    await page.setViewportSize({width, height: 850});
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width);
    assert.equal(await page.locator(".snapshot:visible").count(), count);
  }

  const search = page.locator(".atlas input");
  await search.fill("C#");
  assert.equal(await projects.count(), 1);
  await page.locator(".atlas-tools button").first().click();
  const selected = page.locator(".snapshot:visible .summary a");
  assert.match(await selected.getAttribute("href"), /before\.html$/);
  await page.reload();
  assert.equal(await projects.count(), 1);
  assert.match(await selected.getAttribute("href"), /before\.html$/);
  await search.fill("no matches");
  await page.locator(".atlas-empty button").click();
  assert.equal(await projects.count(), count);

  const links = await page.locator(".atlas .drawing").evaluateAll(items =>
    items.map(link => [link.href, link.parentElement.querySelector(".focus a").textContent]));
  const changes = await page.locator(".compare a").evaluateAll(items => items.map(link => link.href));
  assert.equal(links.length, count * 2);
  assert.equal(changes.length, count);
  for (const [link, label] of links) {
    await page.goto(link);
    assert.equal(await page.locator("#origin").inputValue(), label, link);
  }
  for (const link of changes) {
    await page.goto(link);
    assert(await page.locator("article").count(), link);
  }
  assert.deepEqual(errors, []);
  console.log(`Verified ${links.length} maps and ${changes.length} release comparisons`);
} finally {
  await browser.close();
}
