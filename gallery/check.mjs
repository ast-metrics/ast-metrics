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
  assert(count >= 30);
  for (const width of [320, 390, 1360]) {
    await page.setViewportSize({width, height: 850});
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), width);
    assert.equal(await page.locator(".snapshot:visible").count(), count);
    assert(await page.locator(".atlas article").evaluateAll(cards => cards.every(card => {
      if (card.querySelector(".version")) return false;
      const link = card.querySelector(".snapshot:not([hidden]) .compare");
      return /^Compare \S+ → \S+$/.test(link.innerText) &&
        link.offsetHeight <= parseFloat(getComputedStyle(link).lineHeight) + 1;
    })), `Compare labels at ${width}px`);
  }

  const help = page.locator(".legend button");
  const tip = page.locator("#map-tip");
  await help.hover();
  assert(await tip.isVisible());
  await page.keyboard.press("Escape");
  assert(await tip.isHidden());
  await help.click();
  assert(await tip.isVisible());
  await page.locator("h1").first().click();
  assert(await tip.isHidden());

  const search = page.locator(".atlas input");
  const language = page.locator(".atlas select");
  await language.selectOption("C#");
  assert(await projects.count() > 1);
  await search.fill("Humanizer");
  assert.equal(await projects.count(), 1);
  await page.locator(".atlas-tools button").first().click();
  if (url.protocol !== "file:") await page.reload();
  assert.equal(await projects.count(), 1);
  await page.locator("#humanizer h2 a:visible").click();
  assert(page.url().endsWith("/humanizer/earlier/index.html"));
  await page.goto(url.href);
  await search.fill("no matches");
  await page.locator(".atlas-empty button").click();
  assert.equal(await projects.count(), count);

  for (const slug of ["django", "humanizer"]) {
    await page.goto(url.href + "#" + slug);
    await page.waitForURL("**/" + slug + "/later/architecture.html*");
    await page.goto(url.href);
    await page.locator("#" + slug + " h2 a:visible").click();
    assert(page.url().endsWith("/" + slug + "/later/index.html"));
    await page.goto(url.href);
  }

  const cards = await projects.allInnerTexts();
  for (const text of cards) {
    assert(!/Imported by|\d+ files|\d+ links|\b[0-9a-f]{7}\b/.test(text), text);
    assert(text.includes("Open report") && text.includes("Open map"));
  }

  const links = await page.locator(".atlas .drawing").evaluateAll(items =>
    items.map(link => [link.href, link.dataset.component, link.closest(".snapshot").querySelector(".open-map").href]));
  const reports = await page.locator("a.report").evaluateAll(items => items.map(link => link.href));
  assert.equal(reports.length, count * 2);
  const changes = await page.locator("a.compare:visible").evaluateAll(items => items.map(link => link.href));
  assert.equal(links.length, count * 2);
  assert.equal(changes.length, count);
  for (const [link, label, map] of links) {
    assert.match(map, /\/(earlier|later)\/architecture\.html$/);
    assert.equal(link.split("#")[0], map);
    await page.goto(link);
    assert(await page.locator('#nav-sidebar a[href="explorer.html"]').count(), link);
    assert.equal(await page.frameLocator("#architecture-frame").locator("#origin").inputValue(), label, link);
  }
  for (const link of changes) {
    await page.goto(link);
    assert(await page.locator("article, .score-row").count(), link);
  }
  for (const link of reports) {
    await page.goto(link);
    assert(await page.evaluate(() => window.__AST_DATA__?.files?.length > 0), link);
    assert(await page.locator('#nav-sidebar a[href*="../../index.html"]').count(), link);
    assert(await page.locator('a[href="explorer.html"]').count(), link);
  }
  assert.deepEqual(errors, []);
  console.log(`Verified ${reports.length} reports, ${links.length} maps and ${changes.length} release comparisons`);
} finally {
  await browser.close();
}
