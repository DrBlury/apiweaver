import * as T from "three";
import { trefoil, turn, duration, modelScale, aspect } from "./model.mjs";
import * as glsl from "./shaders.mjs";

const capture = new URLSearchParams(location.search).has("capture");
const W = capture
  ? 1500
  : Math.min(Math.round(innerWidth * devicePixelRatio), 1800);
const H = Math.round(W / aspect),
  w = W * 2,
  h = H * 2;
const canvas = document.getElementById("banner");
canvas.width = W;
canvas.height = H;
const ctx = canvas.getContext("2d", { alpha: false });
ctx.imageSmoothingQuality = "high";
const art = new Image();
art.src = "./lockup.svg";
await art.decode();
const renderer = new T.WebGLRenderer({
  antialias: false,
  preserveDrawingBuffer: true,
  powerPreference: "high-performance",
});
renderer.setSize(w, h, false);
renderer.autoClear = false;
const V = T.Vector3;
const span = 8.35,
  lens = 14;
const camera = new T.PerspectiveCamera(
  (360 / Math.PI) * Math.atan((0.5 * span) / lens),
  aspect,
  0.1,
  80,
);
camera.position.z = lens;
const scene = new T.Scene();
if (!renderer.extensions.has("EXT_color_buffer_float")) {
  throw Error("This scene needs WebGL 2 and floating-point color buffers.");
}
const { geometry, framingPoints, spine } = trefoil();
const time = { value: 0 },
  shared = { phase: time };
const shader = new T.ShaderMaterial({
  uniforms: { ...shared, spine: { value: spine } },
  vertexShader: glsl.bandVertex,
  fragmentShader: glsl.bandFragment,
});
const band = new T.Mesh(geometry, shader),
  model = new T.Group();
model.scale.copy(modelScale);
model.add(band);
scene.add(model);

// Four separable Gaussian passes operate on decreasing HDR buffers. The
// compositor combines their highlights with the procedural studio backdrop.
const target = (width, height, depthBuffer = false) =>
  new T.WebGLRenderTarget(width, height, {
    type: T.HalfFloatType,
    depthBuffer,
  });
const knotBuffer = target(w, h, true);
const postscene = new T.Scene(),
  postCamera = new T.OrthographicCamera(-1, 1, 1, -1, 0, 1);
const screen = new T.Mesh(new T.PlaneGeometry(2, 2));
screen.frustumCulled = false;
postscene.add(screen);
const stage = (uniforms, fragmentShader) =>
  new T.ShaderMaterial({
    depthTest: false,
    depthWrite: false,
    uniforms,
    vertexShader: glsl.postVertex,
    fragmentShader,
  });
const blur = stage(
  {
    source: { value: null },
    stepSize: { value: new T.Vector2() },
    cut: { value: 0 },
  },
  glsl.blurFragment,
);
const levels = [2, 5, 14, 32].map((s) => [
  target(Math.ceil(w / s), Math.ceil(h / s)),
  target(Math.ceil(w / s), Math.ceil(h / s)),
]);
const final = stage(
  {
    image: { value: knotBuffer.texture },
    b0: { value: levels[0][1].texture },
    b1: { value: levels[1][1].texture },
    b2: { value: levels[2][1].texture },
    b3: { value: levels[3][1].texture },
  },
  glsl.studioFragment,
);
function pass(mat, rt) {
  renderer.setRenderTarget(rt);
  screen.material = mat;
  renderer.render(postscene, postCamera);
}
function orient(t) {
  band.rotation.copy(turn(t));
  model.updateMatrixWorld();
}
function framing() {
  orient(0);
  let minY = Infinity,
    minX = Infinity,
    maxX = -Infinity;
  const v = new V();
  for (const p of framingPoints) {
    v.copy(p).applyMatrix4(band.matrixWorld);
    v.multiplyScalar(lens / (lens - v.z));
    minY = Math.min(minY, v.y);
    minX = Math.min(minX, v.x);
    maxX = Math.max(maxX, v.x);
  }
  return new T.Vector2(
    -0.393 + (minX + maxX) / (span * 2.5),
    0.704 + (2 * minY) / span,
  );
}
const offset = framing();
camera.projectionMatrix.elements[8] = offset.x;
camera.projectionMatrix.elements[9] = offset.y;
function draw(t) {
  time.value = t;
  orient(t);
  renderer.setRenderTarget(knotBuffer);
  renderer.setClearColor(0, 0);
  renderer.clear();
  renderer.render(scene, camera);
  let src = knotBuffer;
  for (const [a, b] of levels) {
    blur.uniforms.cut.value = src === knotBuffer ? 0.18 : 0;
    blur.uniforms.source.value = src.texture;
    blur.uniforms.stepSize.value.set(1 / a.width, 0);
    pass(blur, a);
    blur.uniforms.cut.value = 0;
    blur.uniforms.source.value = a.texture;
    blur.uniforms.stepSize.value.set(0, 1 / b.height);
    pass(blur, b);
    src = b;
  }
  pass(final, null);
  ctx.drawImage(renderer.domElement, 0, 0, W, H);
  ctx.drawImage(art, 0, 0, W, H);
}
draw(0);
if (capture) {
  window.renderFrame = (t) => {
    draw(t);
    return canvas.toDataURL("image/png");
  };
  window.renderReady = true;
} else {
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  let handle;
  function animate(ms) {
    draw((ms % (duration * 1000)) / (duration * 1000));
    handle = requestAnimationFrame(animate);
  }
  function resume() {
    cancelAnimationFrame(handle);
    if (reduced.matches) draw(0);
    else if (!document.hidden) handle = requestAnimationFrame(animate);
  }
  reduced.addEventListener("change", resume);
  document.addEventListener("visibilitychange", resume);
  resume();
}
