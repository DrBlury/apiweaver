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

async function receipts(page, delayed) {
  const shop = origin + "/shop";
  let submissions = 0, reads = 0, pending = delayed, correlation = "submission";
  await page.route(shop + "/orders", route => {
    assert.equal(route.request().method(), "POST");
    submissions++;
    return route.fulfill({
      status: 202, headers: { Location: "/orders/first", "X-Request-ID": "submission" }, json: { id: "first" },
    });
  });
  await page.route(shop + "/orders/*", route => {
    assert.equal(route.request().method(), "GET");
    const id = route.request().url().split("/").pop();
    reads++;
    if (pending) return route.fulfill({ status: 404, json: { status: 404 } });
    return route.fulfill({ headers: { "X-Request-ID": "read" }, json: { id, correlation_id: correlation } });
  });
  await page.goto(shop + "/info/openapi.html#submit");
  await page.locator("#send").click();
  await page.locator("#follow").click();
  const delivery = page.locator("#delivery");
  const topic = page.locator("#topic-link");
  if (delayed) {
    await delivery.filter({ hasText: "Still processing" }).waitFor({ timeout: 15000 });
    assert.ok(reads > 1, "expected bounded GET retries");
    pending = false;
    await page.locator("#send").click();
  }
  await page.locator("#status").filter({ hasText: /^200 / }).waitFor();
  assert.equal(await delivery.isVisible(), true, "lost the original request on a receipt retry");
  assert.match(await delivery.innerText(), /matches the original request ID/);
  assert.equal(await topic.isVisible(), true, "lost the originating topic after following Location");
  assert.equal(await topic.getAttribute("href"), shop + "/info/asyncapi.html#orders.created");
  assert.doesNotMatch(await topic.innerText(), /Publishes/);
  if (delayed) {
    correlation = "unrelated";
    await page.locator("#send").click();
    await delivery.filter({ hasText: "Could not match" }).waitFor();
    pending = true;
    await page.locator("#send").click();
    await page.locator("#status").filter({ hasText: "Waiting for receipt" }).waitFor();
    await page.locator("#params input").fill("second");
    assert.equal(await delivery.isVisible(), false);
    assert.equal(await topic.isVisible(), false);
    assert.ok(await page.locator("#send").isEnabled(), "editing the record should cancel polling");
    pending = false;
    await page.locator("#send").click();
    await page.locator("#output").filter({ hasText: "second" }).waitFor();
    assert.equal(await delivery.isVisible(), false, "used a previous record's correlation ID");
  } else {
    await topic.click();
    await page.locator("#address").filter({ hasText: "orders.created" }).waitFor();
    await page.locator("#messages a").click();
    await page.locator("#operation").filter({ hasText: "submit" }).waitFor();
    assert.equal(await delivery.isVisible(), false);
  }
  assert.equal(submissions, 1, "checking a receipt must never replay the POST");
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
        await receipts(page, width > 800);
      });
    }
  });
}
