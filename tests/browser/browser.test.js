import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { userInfo, tmpdir } from "node:os";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";
import { chromium, firefox, webkit } from "playwright";
import { catalog } from "./catalog.js";
import { guidedRequest } from "./fields.js";
import { nestedRequest } from "./nested.js";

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

// Run only the locally served quote fixture in an empty directory. This is
// the same file a developer can download without a clipboard or any module.
async function clientFiles(page, run) {
  const panel = page.locator("#client-tools");
  await panel.locator("summary").click();
  const temp = await mkdtemp(join(tmpdir(), "apiweaver-requests-"));
  try {
    for (const [language, name, bin, args] of [
      ["go", "request.go", "go", ["run", "request.go"]],
      ["node", "request.mjs", process.execPath, ["request.mjs"]],
      ["python", "request.py", "python3", ["request.py"]],
      ["curl", "request.sh", "sh", ["request.sh"]]
    ]) {
      await page.locator("#client").selectOption(language);
      await page.locator("#include-values").check();
      const received = page.waitForEvent("download");
      await page.locator("#download-client").click();
      const download = await received;
      assert.equal(download.suggestedFilename(), name);
      assert.equal(await page.locator("#include-values").isChecked(), false);
      const target = join(temp, name);
      await download.saveAs(target);
      const source = await readFile(target, "utf8");
      assert.ok(source.includes(language === "python" ? new URL(origin).host : origin), language + " should call the local quote fixture");
      assert.ok(!source.includes("API_TOKEN"));
      assert.ok(!source.includes("<JSON_BODY>"));
      if (!run) continue;
      const response = execFileSync(bin, args, {
        cwd: temp,
        encoding: "utf8",
        env: { ...process.env, GOWORK: "off", NO_PROXY: "127.0.0.1" },
        stdio: ["ignore", "pipe", "pipe"],
        timeout: 60000,
      });
      assert.match(response, /"total_cents"\s*:\s*3180/);
    }
  } finally {
    await rm(temp, { recursive: true, force: true });
    await panel.locator("summary").click();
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
  await page.locator("#fields").waitFor();
  assert.equal(await page.locator("#project").innerText(), "Quote calculator");
  assert.equal(await page.locator("#topic-link, #events-link, #trace").count(), 0);
  assert.equal(await page.locator("#token").isVisible(), false);
  await page.locator("#send").click();
  await page.locator("#status").filter({ hasText: "200" }).waitFor();
  assert.deepEqual(JSON.parse(await page.locator("#output").innerText()), { total_cents: 3180 });
  await page.locator("#show-json").click();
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
    await page.locator("#cancel").click();
    await page.locator("#feedback").filter({ hasText: "Stopped waiting" }).waitFor();
    assert.equal(await page.locator("#send").isEnabled(), true);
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

async function operationReceipts(page, slow) {
  const shop = origin + "/shop";
  const key = page.locator("#idempotency-key");
  const delivery = page.locator("#delivery");
  const follow = page.locator("#follow");
  const writes = [], errors = [];
  let submissionID = "original";
  let mode = "offline", pending = slow, reads = 0, location = "/operations/job-7";
  page.on("pageerror", e => errors.push(e.message));
  await page.route(shop + "/warehouses/sample/commands", route => {
    const request = route.request();
    assert.equal(request.method(), "POST");
    assert.equal(request.headers().authorization, "Bearer demo-token");
    writes.push(request.headers()["idempotency-key"]);
    if (mode === "offline") return route.fulfill({ status: 503, json: { status: 503 } });
    if (mode === "conflict") return route.fulfill({ status: 409, json: { status: 409 } });
    const replay = ["replay", "unverified", "applied", "rejected"].includes(mode);
    return route.fulfill({
      status: replay ? 200 : 202,
      headers: {
        Location: location, "Hatch-Event": "queued", "X-Request-ID": replay ? "retry" : "original",
        ...(replay && { "Idempotency-Replayed": "true" }),
        ...(mode !== "unverified" && { "Hatch-Submission-ID": submissionID }),
      },
      json: { id: "job-7", state: ["applied", "rejected"].includes(mode) ? mode : "pending" },
    });
  });
  await page.route(shop + "/operations/job-7", route => {
    const request = route.request();
    assert.equal(request.method(), "GET");
    assert.equal(request.headers().authorization, "Bearer demo-token");
    assert.equal(request.headers()["idempotency-key"], undefined);
    const waiting = ++reads === 1 || pending;
    if (mode === "missing") return route.fulfill({ status: 404, json: { status: 404 } });
    return route.fulfill({
      status: waiting ? 202 : 200,
      json: {
        id: "job-7", correlation_id: mode === "unverified" ? "retry" : "original",
        state: waiting ? "pending" : mode === "reject" ? "rejected" : "applied",
      },
    });
  });
  const submit = async code => {
    const before = writes.length;
    await page.locator("#send").click();
    await page.locator("#status").filter({ hasText: new RegExp("^" + code + " ") }).waitFor();
    assert.equal(writes.length, before + 1);
  };
  const back = async () => {
    await page.evaluate(() => { window.location.hash = "queue"; });
    await key.waitFor();
  };
  await page.goto(shop + "/info/openapi.html#queue");
  const first = await key.inputValue();
  assert.match(first, /^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$/);
  await page.locator("#token").fill("demo-token");
  await key.fill("invalid key");
  await page.locator("#send").click();
  assert.match(await page.locator("#feedback").innerText(), /1–128/);
  assert.equal(await key.getAttribute("aria-describedby"), "feedback key-help");
  assert.ok(await key.evaluate(el => document.activeElement === el));
  assert.equal(writes.length, 0);
  await key.fill(first);
  assert.equal(await key.getAttribute("aria-describedby"), "key-help");
  await page.evaluate(() => {
    Object.defineProperty(navigator, "clipboard", { value: {
      writeText: async line => { window.copiedCommand = line; },
    } });
  });
  await page.locator("#client-tools summary").click();
  await page.locator("#copy").click();
  await page.waitForFunction(() => window.copiedCommand);
  const template = await page.evaluate(() => window.copiedCommand);
  assert.ok(template.includes("$HATCH_API_TOKEN") && !template.includes("demo-token"));
  assert.ok(!template.includes(first) && !template.includes("reserve"), "default export included command data");
  await page.locator("#include-values").check();
  await page.locator("#copy").click();
  await page.waitForFunction(key => window.copiedCommand.includes(key), first);
  assert.equal(await page.locator("#include-values").isChecked(), false);
  const curl = await page.evaluate(() => window.copiedCommand);
  assert.ok(curl.includes("Idempotency-Key: " + first), "curl must retry the same command");
  assert.ok(curl.includes("$HATCH_API_TOKEN") && !curl.includes("demo-token"), "curl exposed bearer token");
  await submit(503);
  assert.match(await delivery.innerText(), /same key/);
  assert.equal(await key.inputValue(), first);
  await page.locator("#reset").click();
  assert.equal(await key.inputValue(), first);
  mode = "accepted";
  await submit(202);
  mode = "replay";
  await submit(200);
  assert.match(await delivery.innerText(), /Key reused.*pending/);
  assert.deepEqual(writes, [first, first, first]);
  const headers = await page.locator("#headers").innerText();
  assert.match(headers, /Hatch-Submission-ID original/);
  assert.match(headers, /Idempotency-Replayed true/);
  assert.match(headers, /X-Request-ID retry/);
  const trace = page.locator("#trace-command");
  assert.equal(await trace.textContent(), "hatch trace original");
  const jump = page.locator("#open-flow");
  const dest = process.env.FLOW_URL + "/#stream/original";
  assert.equal(await jump.getAttribute("href"), dest);
  assert.ok(await jump.isVisible());
  const [flow] = await Promise.all([page.context().waitForEvent("page"), jump.click()]);
  try {
    await flow.waitForURL(dest);
    await flow.locator("body").filter({hasText:"Local flow"}).waitFor({timeout:7500});
    assert.equal(await flow.evaluate(() => window.opener === null), true);
  } finally { await flow.close(); }
  await page.locator("#copy-trace").click();
  assert.equal(await page.evaluate(() => window.copiedCommand), "hatch trace original");
  assert.equal(reads, 0, "receipt GET requires an explicit click");
  await follow.click();
  if (slow) {
    await delivery.filter({ hasText: "Still processing" }).waitFor({ timeout: 15000 });
    assert.doesNotMatch(await delivery.innerText(), /matches/);
    assert.doesNotMatch(await page.locator("#status").getAttribute("class"), /good/);
    pending = false;
    await page.locator("#send").click();
  }
  await delivery.filter({ hasText: "matches the original request ID" }).waitFor();
  assert.ok(reads > 1, "expected GET retry on a pending 202");
  assert.equal(await jump.getAttribute("href"), dest);
  assert.equal(await trace.textContent(), "hatch trace original");
  assert.equal(writes.length, 3);
  assert.equal(await page.locator("#topic-link").getAttribute("href"), shop + "/info/asyncapi.html#inventory.commands");
  await back();
  assert.equal(await key.inputValue(), first);
  assert.equal(await trace.textContent(), "", "trace survived a route change");
  assert.equal(await jump.getAttribute("href"), null);
  mode = "applied";
  await submit(200);
  assert.match(await delivery.innerText(), /Key reused.*applied/);
  mode = "conflict";
  await submit(409);
  assert.match(await delivery.innerText(), /different command/);
  assert.equal(await trace.textContent(), "");
  assert.equal(await key.inputValue(), first);
  await page.locator("#new-key").click();
  const next = await key.inputValue();
  assert.notEqual(next, first);
  location = "/shop/operations/job-7";
  mode = "reject";
  await submit(202);
  assert.equal(writes.at(-1), next);
  await follow.click();
  await delivery.filter({ hasText: "Command rejected" }).waitFor();
  assert.match(await delivery.getAttribute("class"), /error/);
  assert.match(await page.locator("#status").getAttribute("class"), /error/);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), page.viewportSize().width);

  await back();
  mode = "rejected";
  await submit(200);
  assert.match(await delivery.innerText(), /Key reused.*rejected/);
  assert.match(await page.locator("#status").getAttribute("class"), /error/);
  const supplied = "Retry_7:west.01";
  await key.fill(supplied);
  mode = "unverified";
  await submit(200);
  assert.match(await delivery.innerText(), /cannot be verified/);
  assert.equal(await trace.isVisible(), false, "used the retry ID instead of the submission ID");
  assert.equal(writes.at(-1), supplied);
  await follow.click();
  await delivery.filter({ hasText: "Could not match" }).waitFor();
  mode = "missing";
  const beforeMissing = reads;
  await page.locator("#send").click();
  await page.locator("#status").filter({ hasText: "404" }).waitFor();
  assert.equal(reads, beforeMissing + 1, "an unknown operation must not poll like a pending receipt");
  assert.equal(await delivery.isVisible(), false);
  await back();
  mode = "replay";
  for (location of ["//outside.invalid/operations/job-7", "/orders/job-7", "/operations/..", "/operations/a%2Fb", "/operations/job-7?extra"]) {
    await submit(200);
    assert.equal(await follow.isVisible(), false, "unexpected link for " + location);
  }

  for (submissionID of ["region:one", "a".repeat(32)]) {
    await submit(200);
    assert.equal(await trace.textContent(), "hatch trace " + submissionID);
    assert.equal(await jump.getAttribute("href"), null);
    assert.ok(await jump.isHidden());
  }
  for (submissionID of ["two words", "a;echo", "--help", "demo-token", "suffix-demo-token", "x".repeat(257)]) {
    await submit(200);
    assert.equal(await trace.isVisible(), false, "unexpected trace for an unsafe identifier");
    assert.equal(await jump.getAttribute("href"), null);
  }
  const beforeRestore = writes.length;
  const checkRestored = async () => {
    await key.waitFor();
    assert.equal(await key.inputValue(), "", "returning to a command silently rotated its key");
    assert.equal(await page.locator("#token").inputValue(), "");
    assert.equal(await page.locator("#history").isVisible(), false);
    await page.locator("#reset").click();
    assert.equal(await key.inputValue(), "", "Reset silently generated a new command");
    await page.evaluate(() => { window.location.hash = "submit"; });
    await page.locator("#operation").filter({ hasText: "submit" }).waitFor();
    await back();
    assert.equal(await key.inputValue(), "", "changing operations silently generated a new command");
    assert.match(await page.locator("#key-help").innerText(), /Re-enter the original key/);
    await page.locator("#token").fill("demo-token");
    await page.locator("#send").click();
    assert.ok(await key.evaluate(input => input.validity.valueMissing));
    await page.locator("#new-key").click();
    const fresh = await key.inputValue();
    assert.match(fresh, /^[a-f0-9]{32}$/);
    await page.locator("#reset").click();
    assert.equal(await key.inputValue(), fresh);
    await key.fill(supplied);
    assert.equal(writes.length, beforeRestore, "restoring a page must never submit a command");
  };
  // Exercise cached restoration even in browsers that only load a new
  // document for Back. Then test real navigation and an explicit reload.
  await page.evaluate(() => {
    window.dispatchEvent(new PageTransitionEvent("pagehide", { persisted: true }));
    window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
  });
  await checkRestored();
  await page.locator("#events-link").click();
  await page.locator("#address").waitFor();
  await page.goBack();
  await checkRestored();
  await page.reload();
  await checkRestored();
  assert.deepEqual(errors, []);
}

async function explorerThemes(context, engine) {
  const page = await context.newPage();
  const unexpected = [];
  page.on("pageerror", error => unexpected.push(error.message));
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin === origin && route.request().method() === "GET") return route.continue();
    unexpected.push(url.origin);
    return route.abort();
  });
  await page.addInitScript(() => {
    for (const storage of ["localStorage", "sessionStorage"])
      Object.defineProperty(window, storage, { get: () => { throw new Error("Storage is blocked"); } });
  });

  async function check(path, heading) {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto(origin + path);
    await page.getByRole("heading", { name: heading, exact: true }).waitFor();
    const theme = page.getByRole("combobox", { name: "Theme", exact: true });
    const color = () => page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue("--bg").trim());
    assert.equal(await theme.inputValue(), "system");
    const dark = await color();
    await page.emulateMedia({ colorScheme: "light" });
    const light = await color();
    assert.notEqual(light, dark, "system mode did not follow the browser's color scheme");
    await page.emulateMedia({ colorScheme: "dark" });
    assert.equal(await color(), dark);
    await theme.selectOption("light");
    assert.equal(await color(), light);
    assert.equal(await page.locator("html").getAttribute("data-theme"), "light");
    await page.emulateMedia({ colorScheme: "light" });
    await theme.focus();
    await page.keyboard.press("Tab");
    await page.keyboard.press("Shift+Tab");
    assert.equal(await page.evaluate(() => document.activeElement?.id), "appearance", "theme picker must be reachable by keyboard");
    if (engine === "chromium") {
      await page.keyboard.press("d");
      assert.equal(await theme.inputValue(), "dark", "native theme picker did not respond to the keyboard");
    } else await theme.selectOption("dark");
    assert.equal(await color(), dark);
    assert.equal(await page.locator("html").getAttribute("data-theme"), "dark");
    await theme.selectOption("system");
    assert.equal(await color(), light);
    assert.equal(await page.locator("html").getAttribute("data-theme"), null);
    await theme.selectOption("dark");
    await page.reload();
    assert.equal(await theme.inputValue(), "system", "theme must not be stored");
    assert.equal(await color(), light);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), page.viewportSize().width, "theme control caused horizontal overflow");
  }

  await check("/info/openapi.html", "API explorer");
  await check("/shop/info/asyncapi.html", "Event explorer");
  assert.deepEqual(unexpected, []);
  await page.close();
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
      await t.test(width + "px explorer themes", async t => {
        const context = await browser.newContext({ viewport: { width, height }, colorScheme });
        t.after(() => context.close());
        await explorerThemes(context, name);
      });
      await t.test(width + "px " + colorScheme, async t => {
        const context = await browser.newContext({ viewport: { width, height }, colorScheme });
        t.after(() => context.close());
        const page = await context.newPage();
        page.setDefaultTimeout(7500);
        await quote(page);
        await clientFiles(page, name === "chromium" && width > 800 && process.platform !== "win32");
        await guidedRequest(context, origin);
        await nestedRequest(context, origin);
        await receipts(page, width > 800);
        await operationReceipts(page, width > 800);
        await catalog(context, origin);
      });
    }
  });
}
