import assert from "node:assert/strict";

// An unrelated OpenAPI document, served through the real explorer. The
// collector checks exactly what an existing shipping client would receive.
export async function nestedRequest(context, origin) {
  const page = await context.newPage();
  page.setDefaultTimeout(7500);
  const docs = origin + "/shop/info/", writes = [], errors = [];
  const line = {
    type: "object", required: ["sku", "quantity"], additionalProperties: false,
    properties: {
      sku: { type: "string", example: "new", minLength: 1 },
      quantity: { type: "integer", minimum: 1, maximum: 100 },
      fragile: { type: "boolean" },
    },
  };
  const schema = {
    type: "object", required: ["service", "items"],
    properties: {
      service: { type: "string", enum: ["ground", "priority", "overnight"] },
      destination: { type: "object", required: ["city"], properties: {
        city: { type: "string", minLength: 2 },
      } },
      items: { type: "array", minItems: 1, maxItems: 3, items: { $ref: "#/components/schemas/Line" } },
    },
  };
  const sample = { service: "ground", destination: {city: "Köln"}, items: [{sku: "BIN-18", quantity: 2}] };
  const body = { schema, example: sample };
  const spec = {
    openapi: "3.0.3", info: { title: "Shipping desk", version: "1" },
    components: { schemas: { Line: line } },
    paths: { "/v1/shipments": { post: {
      operationId: "ship", requestBody: { content: { "application/json": body } },
      responses: { 201: { description: "Created" } },
    } } },
  };
  page.on("pageerror", e => errors.push(e.message));
  await page.route("**/*", route => {
    const req = route.request(), url = req.url();
    if (url === docs + "openapi.json") return route.fulfill({ json: spec });
    if (url === docs + "openapi.html") return route.continue();
    if (url === origin + "/shop/v1/shipments" && req.method() === "POST") {
      writes.push(req.postDataJSON());
      return route.fulfill({status: 201, json: {tracking: "TEST-002"}});
    }
    errors.push("unexpected URL");
    return route.abort();
  });
  const locate = selector => page.locator(selector);
  const button = name => page.getByRole("button", { name, exact: true });
  const field = name => page.getByLabel(name, { exact: true });
  const row = i => locate(".list-row").nth(i);
  const inside = (i, name) => row(i).getByLabel(name, { exact: true });
  const add = button("Add item to items");
  const width = async () => assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), page.viewportSize().width);

  await page.goto(docs + "openapi.html");
  await locate("#fields").waitFor();
  await field("service").selectOption("priority");
  await field("city").fill("B");
  await locate("#send").click();
  assert.equal(await field("city").getAttribute("aria-invalid"), "true");
  await field("Include destination").uncheck();
  await inside(0, "sku").fill("A-1");
  await add.click();
  assert.equal(await inside(1, "sku").inputValue(), "new");
  await inside(1, "sku").fill("B-2");
  await inside(1, "quantity").fill("0");
  await row(1).locator(".item-title").click();
  assert.ok(!await inside(1, "quantity").isVisible());
  await locate("#send").click();
  assert.ok(await inside(1, "quantity").isVisible());
  assert.equal(await inside(1, "quantity").getAttribute("aria-invalid"), "true");
  assert.deepEqual(writes, []);
  await inside(1, "quantity").fill("3");
  await inside(1, "fragile").selectOption("false");
  await add.click();
  assert.ok(await add.isDisabled());
  await width();
  await button("Remove item 3 from items").click();
  assert.ok(await add.isEnabled());
  const expected = {
    service: "priority",
    items: [{sku:"A-1",quantity:2},{sku:"B-2",quantity:3,fragile:false}],
  };
  await locate("#show-json").click();
  assert.deepEqual(JSON.parse(await locate("#body").inputValue()), expected);
  await locate("#show-fields").click();
  assert.ok(!await field("Include destination").isChecked());
  await locate("#send").click();
  await locate("#status").filter({hasText:"201"}).waitFor();
  assert.deepEqual(writes, [expected]);
  await button("Remove item 1 from items").click();
  assert.equal(await inside(0, "sku").inputValue(), "B-2");
  assert.equal(await locate(".list-row").count(), 1);
  assert.ok(!await button("Remove item 1 from items").isVisible());

  await locate("#show-json").click();
  const raw = JSON.stringify(expected);
  for (const invalid of [
    raw.replace('"priority"', '"drone"'),
    raw.replace('"quantity":2', '"quantity":2,"quantity":3'),
    raw.replace('"quantity":2', '"quantity":9007199254740993'),
    raw.replace('"quantity":2', '"quantity":2,"secret":"omit"'),
    raw.replace('"quantity":2', '"quantity":2,"metadata":{"other":true}'),
  ]) {
    await locate("#body").fill(invalid);
    await locate("#show-fields").click();
    assert.equal(await locate("#body").inputValue(), invalid);
    assert.ok(await locate("#body").isVisible());
  }
  await locate("#body").fill(JSON.stringify({ ...sample, items: Array(3).fill(sample.items[0]) }));
  await locate("#show-fields").click();
  assert.ok(!await inside(2, "sku").isVisible());
  await row(2).locator(".item-title").press("Enter");
  await inside(2, "sku").fill("third");
  await row(2).locator(".item-title").press("Enter");
  await locate("#show-json").click();
  assert.equal(JSON.parse(await locate("#body").inputValue()).items[2].sku, "third");
  await locate("#reset").click();
  assert.equal(await field("service").inputValue(), "ground");
  assert.equal(await inside(0, "sku").inputValue(), "BIN-18");
  await width();
  assert.deepEqual(writes, [expected]);
  assert.deepEqual(errors, []);
  await page.close();
}
