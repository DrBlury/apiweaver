// Run from this directory through the package scripts. Chromium evaluates the
// same scene as the preview, but capture advances by frame number only.
import { chromium } from "playwright";
import { createServer } from "node:http";
import { readFile, mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { encode } from "./encode.mjs";
import { frameCount } from "./model.mjs";

const mode = process.argv[2] || "serve";
if (!["serve", "preview", "render", "model"].includes(mode))
  throw new Error("Choose serve, preview, model or render.");
const three = import.meta.resolve("three");
const files = new Map([
  ["/", new URL("./index.html", import.meta.url)],
  ["/vendor/three.module.js", new URL(three)],
  ["/vendor/three.core.js", new URL("three.core.js", three)],
  [
    "/vendor/GLTFExporter.js",
    new URL(import.meta.resolve("three/addons/exporters/GLTFExporter.js")),
  ],
]);
for (const name of [
  "scene.mjs",
  "model.mjs",
  "shaders.mjs",
  "lockup.svg",
  "export.mjs",
]) {
  files.set("/" + name, new URL("./" + name, import.meta.url));
}
const server = createServer(async (req, res) => {
  const file = files.get((req.url || "").split("?")[0]);
  if (!file || req.method !== "GET") return res.writeHead(404).end();
  const type = file.pathname.endsWith(".html")
    ? "text/html"
    : file.pathname.endsWith(".svg")
      ? "image/svg+xml"
      : "text/javascript";
  try {
    const data = await readFile(file);
    res.writeHead(200, { "Content-Type": type, "Cache-Control": "no-store" });
    res.end(data);
  } catch {
    res.writeHead(404).end();
  }
});
await new Promise((resolve, reject) =>
  server.once("error", reject).listen(0, "127.0.0.1", resolve),
);
const origin = "http://127.0.0.1:" + server.address().port;

async function capture(dir) {
  const browser = await chromium.launch({
    headless: true,
    args: ["--enable-unsafe-swiftshader"],
  });
  try {
    const page = await browser.newPage({
      viewport: { width: 1500, height: 600 },
    });
    await page.route("**/*", (route) =>
      new URL(route.request().url()).origin === origin
        ? route.continue()
        : route.abort(),
    );
    const errors = [];
    page.on("pageerror", (err) => errors.push(err.message));
    page.on("console", (msg) => {
      if (msg.type() === "error") errors.push(msg.text());
    });
    await page.goto(origin + "/?" + (mode === "model" ? "model" : "capture"));
    await page.waitForFunction(() => window.renderReady || window.renderError);
    const failure = await page.evaluate(() => window.renderError);
    if (failure) throw new Error(failure);
    const save = async (name, result) => {
      if (errors.length) throw new Error(errors.join("\n"));
      const bytes = Buffer.from(result.split(",")[1], "base64");
      if (!bytes.length)
        throw new Error("Empty render. Check WebGL or the texture limits.");
      await writeFile(name, bytes);
    };
    if (mode === "model") {
      await save(
        "out/apiweaver.glb",
        await page.evaluate(() => window.exportKnot()),
      );
      return;
    }
    const total = mode === "preview" ? 1 : frameCount;
    for (let i = 0; i < total; i++) {
      const result = await page.evaluate(
        (t) => window.renderFrame(t),
        i / frameCount,
      );
      const name =
        mode === "preview"
          ? "out/preview.png"
          : join(dir, String(i).padStart(4, "0") + ".png");
      await save(name, result);
      if ((i + 1) % 40 === 0) console.log("Rendered", i + 1, "of", total);
    }
  } finally {
    await browser.close();
  }
}

if (mode === "serve") {
  console.log("APIWeaver preview", origin + "/");
} else {
  const temp = await mkdtemp(join(tmpdir(), "apiweaver-"));
  try {
    await mkdir("out", { recursive: true });
    await capture(temp);
    if (mode === "render") encode(temp);
    console.log("Created", mode, "in out/");
  } finally {
    server.close();
    await rm(temp, { recursive: true, force: true });
  }
}
