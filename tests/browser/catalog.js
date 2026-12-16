import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

// Exercise the embedded pages under a prefix without needing a live
// application with hundreds of routes, handlers or browser credentials.
function httpCatalog() {
  const paths = {};
  for (let i = 0; i < 128; i++) {
    paths["/records/" + i] = {
      get: { operationId: "read" + i, tags: ["Records"], responses: { 200: { description: "Record" } } },
    };
  }
  paths["/orders/{site}/reserve"] = {
    post: {
      operationId: "reserveStock", tags: ["Dispatch", "Warehouse"], summary: "Reserve inventory",
      "x-hatch-publish": "orders.ready", security: [{ app: [] }],
      parameters: [["site", "path"], ["filter", "query"], ["X-Memo", "header"]].map(([name, location]) =>
        ({ name, in: location, required: true, schema: { type: "string" } })),
      requestBody: { content: { "application/json": {
        schema: { type: "object", example: { note: "example" } },
      } } },
      responses: { 201: { description: "Created" } },
    },
  };
  return {
    openapi: "3.1.0", info: { title: "Operations", version: "1" }, paths,
    components: { securitySchemes: { app: { type: "http", scheme: "bearer" } } },
  };
}

function eventCatalog() {
  const channels = {}, operations = {};
  for (let i = 0; i < 128; i++) channels["record-" + i] = { address: "records." + i };
  const shared = { $ref: "#/components/messages/Reservation" };
  channels["order/submitted"] = { address: "orders.ready", messages: { reservation: shared } };
  channels.allocate = { address: "orders.allocated" };
  channels.ship = { address: "orders.shipped" };
  channels.audit = { address: "orders.audited", messages: { reservation: shared } };
  for (const [id, handler, forward] of [
    ["order~1submitted", "allocateStock", "orders.allocated"],
    ["ship", "retry", "orders.ready"],
  ]) {
    operations[handler] = {
      action: "receive", channel: { $ref: "#/channels/" + id },
      "x-hatch-forward": forward, "x-hatch-handler": handler,
    };
  }
  operations.receiveMore = {
    action: "receive", channel: { $ref: "#/channels/record-9" },
    "x-hatch-handler": "allocateStock", "x-hatch-forward": "orders.allocated",
  };
  operations.distribute = {
    action: "receive", channel: { $ref: "#/channels/allocate" }, "x-hatch-handler": "distribute",
    "x-hatch-forwards": ["orders.audited", "orders.shipped"], "x-hatch-forward": "orders.shipped",
  };
  return {
    asyncapi: "3.0.0", info: { title: "Dispatch", version: "1" }, channels, operations,
    components: {
      messages: {
        Reservation: {
          name: "Reservation", "x-hatch-operation-id": "reserveStock", payload: { $ref: "#/components/schemas/Record" },
        },
      },
      schemas: {
        Record: { type: "object", properties: {
          items: { type: "array", items: { type: "object", required: ["sku"], properties: { sku: { type: "string" } } } },
          parent: { $ref: "#/components/schemas/Record" },
        } },
      },
    },
  };
}

async function exportsAndHistory(page, writes) {
  const field = id => page.locator("#" + id);
  const params = page.locator("#params input");
  await field("token").fill("demo-token");
  await params.nth(0).fill("site-private");
  await params.nth(1).fill("query-private");
  await params.nth(2).fill("header-private");
  const content = JSON.stringify({ custom: "body-private", note: "owner's \"dispatch\"\nsecond line" });
  await field("body").fill(content);
  await page.locator("#client-tools summary").click();
  for (const language of ["curl", "node", "python", "go"]) {
    await field("client").selectOption(language);
    const copy = async () => {
      await page.evaluate(() => { window.snippet = ""; });
      await field("copy").press("Enter");
      await page.waitForFunction(() => window.snippet);
      return page.evaluate(() => window.snippet);
    };
    const template = await copy();
    assert.doesNotMatch(template, /private|demo-token/);
    assert.match(template, /HATCH_API_TOKEN/);
    assert.match(template, /<JSON_BODY>/);
    await field("include-values").check();
    const example = await copy();
    assert.equal(await field("include-values").isChecked(), false);
    for (const part of ["site-private", "query-private", "header-private", "body-private", "HATCH_API_TOKEN"]) {
      assert.ok(example.includes(part), "missing request component in " + language);
    }
    assert.ok(!example.includes("demo-token"));
    if (language === "go") {
      // File export follows the same single-use approval and redaction rules.
      const download = async () => {
        const pending = page.waitForEvent("download");
        await field("download-client").click();
        const file = await pending;
        assert.equal(file.suggestedFilename(), "request.go");
        return readFile(await file.path(), "utf8");
      };
      assert.equal(await download(), template + "\n");
      await field("include-values").check();
      assert.equal(await download(), example + "\n");
      assert.ok(!(await field("include-values").isChecked()));
      assert.ok(example.startsWith("package main"));
      assert.ok(example.includes("http.ErrUseLastResponse") && example.includes(JSON.stringify(content)));
    }
    if (language === "node") assert.ok(example.includes('redirect: "error"') && example.includes(JSON.stringify(content)));
    if (language === "python") assert.ok(example.includes("http.client.HTTPConnection") && example.includes(JSON.stringify(content)));
    if (language === "curl") assert.ok(example.includes("owner'\\''s"));
  }
  for (const body of ['{"nested":{"password":"abc"}}', '{"note":"demo\\u002dtoken"}']) {
    await field("body").fill(body);
    await field("include-values").check();
    await page.evaluate(() => { window.snippet = ""; });
    await field("copy").click();
    assert.match(await field("feedback").innerText(), /sensitive/);
    await field("include-values").check();
    await field("download-client").click();
    assert.match(await field("feedback").innerText(), /sensitive/);
    assert.ok(!(await field("include-values").isChecked()));
    assert.equal(await page.evaluate(() => window.snippet), "");
  }
  await field("include-values").check();
  await field("body").fill(content);
  assert.equal(await field("include-values").isChecked(), false, "editing data must reset consent");
  assert.equal(writes.length, 0, "client export must not send requests");
  await field("send").click();
  await field("status").filter({ hasText: /^201 / }).waitFor();
  assert.equal(writes.length, 1);
  assert.equal(writes[0].postData(), content);
  assert.equal(writes[0].headers().authorization, "Bearer demo-token");
  assert.equal(writes[0].headers()["x-memo"], "header-private");
  assert.match(await field("output").innerText(), /\[redacted\]/);
  assert.match(await field("output").innerText(), /9007199254740997/);
  assert.equal(await field("output").locator("img").count(), 0);
  await field("view-mode").selectOption("raw");
  assert.doesNotMatch(await field("output").innerText(), /demo-token|\n/);
  await field("view-mode").selectOption("pretty");
  assert.match(await field("output").innerText(), /\n/);
  await page.locator("#history summary").click();
  assert.match(await field("history").innerText(), /201/);
  assert.doesNotMatch(await field("history").innerText(), /private|demo-token/);
  await page.locator("#history-list button").click();
  assert.equal(await params.first().inputValue(), "");
  assert.equal(writes.length, 1, "history must not replay writes");
  await field("clear-history").click();
  assert.equal(await field("history").isVisible(), false);
}

export async function catalog(context, origin) {
  const page = await context.newPage();
  page.setDefaultTimeout(7500);
  const shop = origin + "/shop", docs = shop + "/info/";
  const writes = [], errors = [];
  page.on("pageerror", e => errors.push(e.message));
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", { value: {
      writeText: async line => { window.snippet = line; },
    } });
  });
  await page.route("**/*", route => {
    const url = route.request().url();
    if (url === docs + "openapi.json") return route.fulfill({ json: httpCatalog() });
    if (url === docs + "asyncapi.json") return route.fulfill({ json: eventCatalog() });
    if (url.startsWith(shop + "/orders/site-private/reserve?filter=query-private")) {
      writes.push(route.request());
      return route.fulfill({
        status: 201, contentType: "application/json",
        body: '{"data":"response-private","value":"demo-token","html":"<img>","big":9007199254740997}',
      });
    }
    if (url.startsWith(docs)) return route.continue();
    errors.push("unexpected URL");
    return route.abort();
  });
  await page.goto(docs + "openapi.html#read88");
  await page.locator("#operation").filter({ hasText: "read88" }).waitFor();
  const search = page.locator("#filter");
  await page.keyboard.press("/");
  assert.ok(await search.evaluate(el => el === document.activeElement));
  await search.fill("warehouse  inventory");
  await page.locator("#kind").selectOption("GET");
  assert.match(await page.locator("#count").innerText(), /^0 \/ 129/);
  await page.locator("#kind").selectOption("POST");
  await search.press("ArrowDown");
  await page.keyboard.press("Enter");
  await page.locator("#operation").filter({ hasText: "reserveStock" }).waitFor();
  assert.equal(await page.locator('#routes button[tabindex="0"]').count(), 1);
  await exportsAndHistory(page, writes);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), page.viewportSize().width);

  await page.locator("#topic-link").click();
  const address = page.locator("#address");
  await address.filter({ hasText: "orders.ready" }).waitFor();
  const journey = page.locator("#journey");
  assert.match(await journey.innerText(), /Returns to this channel/);
  const outputs = journey.locator(".hop").filter({ hasText: "2 hops after" }).locator("a");
  assert.deepEqual(await outputs.allTextContents(), ["orders.audited", "orders.shipped"]);
  assert.ok(await journey.locator("a").count() < 10, "cyclic workflow repeated indefinitely");
  assert.equal(await page.locator("#operations a").innerText(), "records.9");
  await page.locator("#operations a").click();
  await address.filter({ hasText: "records.9" }).waitFor();
  await page.locator("#operations a").click();
  await address.filter({ hasText: "orders.ready" }).waitFor();
  assert.match(await page.locator("#messages").innerText(), /sku/);
  assert.equal(await page.locator("#messages .nested").count(), 1);
  assert.equal(await page.locator("#messages a").filter({ hasText: "orders.audited" }).count(), 1);
  const originalSize = page.viewportSize();
  await page.setViewportSize({ width: 640, height: 320 });
  const focusInView = () => page.waitForFunction(() => {
    const heading = document.getElementById("address");
    const { top, bottom } = heading.getBoundingClientRect();
    return document.activeElement === heading && top >= 0 && bottom <= innerHeight;
  });
  await journey.locator("a").filter({ hasText: "orders.audited" }).press("Enter");
  await address.filter({ hasText: "orders.audited" }).waitFor();
  await focusInView();
  await page.keyboard.press("Control+k");
  assert.ok(await search.evaluate(el => el === document.activeElement));
  await search.fill("allocateStock Reservation");
  await page.locator("#kind").selectOption("receive");
  assert.equal(await page.locator("#channels button:visible").count(), 1);
  await search.press("Enter");
  await address.filter({ hasText: "orders.ready" }).waitFor();
  await focusInView();
  await page.setViewportSize(originalSize);
  await search.press("Escape");
  assert.equal(await page.locator("#channels button:visible").count(), 132);
  assert.equal(await page.locator('#channels button[tabindex="0"]').count(), 1);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), page.viewportSize().width);
  await page.locator("#messages a").filter({ hasText: "reserveStock" }).click();
  await page.locator("#operation").filter({ hasText: "reserveStock" }).waitFor();
  assert.equal(await page.locator("#history").isVisible(), false);
  assert.equal(await page.locator("#token").inputValue(), "");
  assert.equal(writes.length, 1);
  // Legacy AsyncAPI keeps operation messages on the channel itself.
  await page.route(docs + "asyncapi.json", route => route.fulfill({ json: {
    asyncapi: "2.6.0", info: { title: "Warehouse", version: "2" }, channels: {
      "orders/v2": { subscribe: { operationId: "reserveLegacy", message: { name: "Reservation" } } },
      "release/v2": { publish: { operationId: "releaseLegacy", message: { name: "Release" } } },
    },
  } }));
  await page.goto(docs + "asyncapi.html#release%2Fv2");
  await address.filter({ hasText: "release/v2" }).waitFor();
  await page.locator("#kind").selectOption("subscribe");
  await address.filter({ hasText: "orders/v2" }).waitFor();
  assert.match(await page.locator("#messages").innerText(), /Reservation/);
  assert.deepEqual(errors, []);
  await page.close();
}
