import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { userInfo } from "node:os";
import { test } from "node:test";
import { chromium, firefox, webkit } from "playwright";

const origin = process.env.QUOTES_URL;
assert.match(origin ?? "", /^http:\/\/127\.0\.0\.1:\d+$/);
const engines = { chromium, firefox, webkit };

function webKitAvailable() {
  if (process.platform !== "darwin") return true;
  if (process.env.HOME !== userInfo().homedir || process.env.CFFIXED_USER_HOME) return false;
  try {
    return Boolean(execFileSync("/usr/bin/security", ["default-keychain", "-d", "user"], { encoding: "utf8" }).trim());
  } catch {
    return false;
  }
}

async function quote(page) {
  const unexpected = [];
  page.on("pageerror", e => unexpected.push(e.message));
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin === origin) return route.continue();
    unexpected.push(url.origin);
    return route.abort();
  });
  await page.goto(origin + "/info/openapi.html");
  await page.locator("#body").waitFor();
  assert.equal(await page.locator("#project").innerText(), "Quote calculator");
  assert.equal(await page.locator("#topic-link, #events-link").count(), 0);
  assert.equal(await page.locator("#token").isVisible(), false);
  await page.locator("#send").click();
  await page.locator("#status").filter({ hasText: "200" }).waitFor();
  assert.deepEqual(JSON.parse(await page.locator("#output").innerText()), { total_cents: 3180 });
  await page.locator("#body").fill('{"quantity":0,"unit_cents":1590}');
  await page.locator("#send").click();
  await page.locator("#status").filter({ hasText: "400" }).waitFor();
  const problem = JSON.parse(await page.locator("#output").innerText());
  assert.equal(problem.status, 400);
  assert.ok(problem.traceId && (await page.locator("#headers").innerText()).includes(problem.traceId));
  await page.locator("#reset").click();
  assert.equal(JSON.parse(await page.locator("#body").inputValue()).quantity, 2);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), page.viewportSize().width);
  assert.deepEqual(unexpected, []);
}

for (const name of (process.env.APIWEAVER_TEST_BROWSER || "chromium").split(",")) {
  test(name, async t => {
    if (name === "webkit" && !webKitAvailable()) {
      t.skip("WebKit requires the normal login home and default keychain");
      return;
    }
    assert.ok(Object.hasOwn(engines, name), "Unknown browser engine");
    const options = { headless: true };
    if (name === "firefox" && process.platform === "linux" && process.env.GITHUB_ACTIONS) {
      options.env = { ...process.env, HOME: userInfo().homedir };
    }
    const browser = await engines[name].launch(options);
    t.after(() => browser.close());
    for (const [width, height, colorScheme] of [[1200, 900, "light"], [320, 740, "dark"]]) {
      await t.test(width + "px " + colorScheme, async t => {
        const context = await browser.newContext({ viewport: { width, height }, colorScheme });
        t.after(() => context.close());
        const page = await context.newPage();
        page.setDefaultTimeout(7500);
        await quote(page);
      });
    }
  });
}
