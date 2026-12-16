import assert from "node:assert/strict";

// A separate contract exercises the beginner path without any Hatch recipe.
// Only the two read-only readiness requests and the explicit submission may run.
export async function guidedRequest(context, origin) {
  const page = await context.newPage();
  page.setDefaultTimeout(7500);
  const app = origin + "/shop", docs = app + "/info/";
  const spec = {
    openapi: "3.0.3", info: { title: "Repair intake", version: "1" },
    components: { securitySchemes: { app: { type: "http", scheme: "bearer" } } },
    paths: {
      "/readyz": { get: { tags: ["Probes"], operationId: "ready", responses: { 200: { description: "Ready" } } } },
      "/repairs": { post: {
        operationId: "openRepair", security: [{ app: [] }],
        requestBody: { content: { "application/json": {
          schema: { type: "object", required: ["machine", "urgent"], properties: {
            machine: { type: "string", minLength: 2, maxLength: 20 },
            urgent: { type: "boolean" },
            hours: { type: "integer", minimum: 1, maximum: 2147483647 },
            parts: { type: "array", maxItems: 2, items: { type: "string" } },
            cost: { type: "number" },
          } },
          example: { machine: "pump", urgent: true, parts: ["filter"], hours: 2, cost: 0.5 },
        } } },
        responses: { 201: { description: "Created" } },
      } },
    },
  };
  const writes = [], errors = [], reads = [];
  let delayed;
  page.on("pageerror", e => errors.push(e.message));
  await page.route("**/*", route => {
    const req = route.request(), url = req.url();
    if (url === docs + "openapi.json") return route.fulfill({ json: spec });
    if (url === docs + "openapi.html") return route.continue();
    if (url === app + "/readyz" && req.method() === "GET") {
      reads.push(req.headers().authorization);
      return route.fulfill({ status: reads.length === 1 ? 503 : 200, json: {} });
    }
    if (url === app + "/repairs" && req.method() === "POST") {
      writes.push(req.postDataJSON());
      if (req.headers().authorization !== "Bearer demo-token") {
        if (delayed) return delayed.promise.then(() => route.fulfill({ status: 401, json: {} }));
        return route.fulfill({ status: 401, json: {} });
      }
      return route.fulfill({ status: 201, json: { id: "ticket-1" } });
    }
    errors.push("unexpected URL");
    return route.abort();
  });
  const locate = selector => page.locator(selector);
  await page.goto(docs + "openapi.html");
  await locate("#fields").waitFor();
  assert.equal(await locate("#routes button").count(), 1);
  await locate("#service-toggle").click();
  assert.equal(await locate("#routes button").count(), 2);
  await locate("#service-toggle").click();
  await locate("#filter").fill("readyz");
  assert.match(await locate("#routes").textContent(), /\/readyz/);
  await locate("#filter").fill("");
  await locate("#send").click();
  assert.equal(await locate("#token").getAttribute("aria-invalid"), "true");
  await locate("#token").fill("demo-token");
  const field = name => page.getByLabel(name, { exact: true });
  assert.doesNotMatch(await locate("#fields").innerText(), /2147483647/);
  await field("machine").fill("turbine");
  await field("urgent").selectOption("false");
  await field("hours").fill("0");
  await locate("#send").click();
  assert.equal(await field("hours").getAttribute("aria-invalid"), "true");
  await locate("#show-json").click();
  assert.equal(JSON.parse(await locate("#body").inputValue()).hours, 0);
  await locate("#show-fields").click();
  await field("hours").fill("3");
  await field("cost").fill("5.20");
  await field("parts").fill("pump\nseal\nfilter");
  await locate("#send").click();
  assert.equal(await field("parts").getAttribute("aria-invalid"), "true");
  assert.equal(writes.length, 0);
  await field("parts").fill("pump\nseal");
  await field("Include hours").uncheck();
  await locate("#try-public").click();
  await locate("#readiness").filter({ hasText: "503" }).waitFor();
  await locate("#try-public").click();
  await locate("#readiness").filter({ hasText: "Ready." }).waitFor();
  assert.deepEqual(reads, [undefined, undefined]);
  assert.equal(await field("machine").inputValue(), "turbine");
  const expected = { machine: "turbine", urgent: false, parts: ["pump","seal"], cost: 5.2 };
  await locate("#show-json").click();
  assert.deepEqual(JSON.parse(await locate("#body").inputValue()), expected);
  await locate("#show-fields").click();
  assert.equal(await field("Include hours").isChecked(), false);
  await locate("#send").click();
  await locate("#status").filter({ hasText: "201" }).waitFor();
  assert.deepEqual(writes, [expected]);
  assert.equal(await locate("#first-send").isVisible(), false);
  await locate("#show-json").click();
  for (const raw of [
    '{"machine":"x","urgent":false,"hours":9007199254740993}',
    '{"machine":"x","machine":"y","urgent":true}',
    '{"machine":"test","urgent":false,"site":{"id":10}}',
    '{"machine":"x","urgent":false,"cost":0.00000000000000000001}',
    '{"machine":',
  ]) {
    await locate("#body").fill(raw);
    await locate("#show-fields").click();
    assert.equal(await locate("#body").inputValue(), raw);
    assert.ok(await locate("#body").isVisible());
    assert.match(await locate("#feedback").innerText(), /unchanged/);
    assert.ok(await locate("#feedback").evaluate(el => {
      const {top, bottom} = el.getBoundingClientRect();
      return top >= 0 && bottom <= innerHeight;
    }));
  }
  await locate("#reset").click();
  await locate("#fields").waitFor();
  assert.equal(await field("machine").inputValue(), "pump");
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), page.viewportSize().width);
  assert.equal(writes.length, 1);
  if (page.viewportSize().width < 400) {
    await page.setViewportSize({ width: 320, height: 568 });
    assert.equal(await field("urgent").evaluate(el => getComputedStyle(el).fontSize), "16px");
    await locate("#client-tools summary").click();
    // Playwright's default auto-scroll can mask a result that is below the fold.
    const submit = async () => {
      await locate("#send").evaluate(el => el.scrollIntoView({block: "end"}));
      await locate("#send").click();
    };
    const visible = async selector => {
      assert.ok(await locate(selector).evaluate(el => {
        const {top, bottom, height} = el.getBoundingClientRect();
        return height > 0 && top >= 0 && bottom <= innerHeight;
      }), selector + " outside the screen");
    };
    const focused = async selector => assert.ok(
      await locate(selector).evaluate(el => el === document.activeElement), "focus should be on " + selector);

    const token = locate("#token");
    await token.fill("Bearer wrong");
    await submit();
    await visible("#token");
    await visible("#feedback");
    await focused("#token");
    assert.equal(writes.length, 1);
    await token.fill("read-key");
    assert.equal(await token.getAttribute("aria-describedby"), "token-help");
    await submit();
    await locate("#status").filter({hasText: "401"}).waitFor();
    await visible("#token");
    await visible("#feedback");
    await focused("#token");
    assert.match(await locate("#feedback").innerText(), /401.*API_TOKEN/);
    assert.match(await token.getAttribute("aria-describedby"), /feedback.*token-help/);
    await token.fill("demo-token");
    assert.equal(await token.getAttribute("aria-invalid"), null);
    assert.ok(await locate("#feedback").isHidden());
    await submit();
    await locate("#status").filter({hasText: "201"}).waitFor();
    await visible("#status");
    await focused("#response-title");
    await locate("#edit-request").click();
    await focused("#path");
    assert.equal(await token.inputValue(), "demo-token");
    assert.deepEqual(writes.slice(1), [writes[1], writes[1]]);

    await locate("#show-json").click();
    await locate("#body").fill("{");
    await submit();
    await visible("#feedback");
    await focused("#body");
    assert.equal(await locate("#body").inputValue(), "{");
    assert.equal(await locate("#body").getAttribute("aria-describedby"), "feedback");
    assert.equal(await locate("#status").innerText(), "");
    assert.ok(await locate("#output").isHidden());
    assert.equal(writes.length, 3);

    await locate("#body").fill(JSON.stringify(expected));
    assert.equal(await locate("#body").getAttribute("aria-describedby"), null);
    await token.fill("expired");
    delayed = Promise.withResolvers();
    await Promise.all([page.waitForRequest(app + "/repairs"), submit()]);
    await token.fill("demo-token");
    const scroll = await page.evaluate(() => window.scrollY);
    delayed.resolve();
    await locate("#status").filter({hasText: "401"}).waitFor();
    await focused("#token");
    assert.equal(await token.getAttribute("aria-invalid"), null, "401 belongs to the old token");
    assert.equal(await page.evaluate(() => window.scrollY), scroll);
    assert.ok(await locate("#feedback").isHidden());
    assert.equal(writes.length, 4);
  }
  assert.deepEqual(errors, []);
  await page.close();
}
