import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, statSync } from "node:fs";
import { duration, frameCount } from "./model.mjs";

const mp4 = "out/apiweaver.mp4",
  gif = "out/apiweaver.gif",
  png = "out/apiweaver.png",
  glb = "out/apiweaver.glb";
function probe(file, codec, width, height, frames) {
  const json = execFileSync("ffprobe", [
    "-v",
    "error",
    "-select_streams",
    "v:0",
    "-show_streams",
    "-of",
    "json",
    file,
  ]);
  const stream = JSON.parse(json).streams[0];
  assert.equal(stream.codec_name, codec);
  assert.equal(stream.width, width);
  assert.equal(stream.height, height);
  assert.equal(+stream.nb_frames, frames);
  assert.ok(Math.abs(+stream.duration - duration) < 0.001);
  console.log(file, statSync(file).size, "bytes,", stream.nb_frames, "frames");
}
probe(mp4, "h264", 1500, 600, frameCount);
probe(gif, "gif", 960, 384, 160);

function rgb(file, filter) {
  return execFileSync(
    "ffmpeg",
    [
      "-v",
      "error",
      "-i",
      file,
      "-vf",
      filter,
      "-fps_mode",
      "passthrough",
      "-f",
      "rawvideo",
      "-pix_fmt",
      "rgb24",
      "pipe:1",
    ],
    { maxBuffer: 16 * 1024 * 1024 },
  );
}
const bytes = 1500 * 600 * 3;
const cut = rgb(mp4, "select=lt(n\\,2)+gte(n\\," + (frameCount - 2) + ")");
assert.equal(cut.length, 4 * bytes);
assert.ok(
  rgb(png, "null").equals(cut.subarray(0, bytes)),
  "poster differs from decoded frame zero",
);
function checkMotion(label, frames, size, noiseFloor = 0) {
  assert.equal(frames.length, 4 * size);
  function motion(i, j, floor) {
    let delta = 0;
    for (let p = 0; p < size; p++) {
      delta += Math.max(
        0,
        Math.abs(frames[i * size + p] - frames[j * size + p]) - floor,
      );
    }
    return delta / size;
  }
  // An I-frame changes even static gradients slightly. Check total error
  // separately from the visible motion of the object and its highlights.
  const all = motion(3, 0, 0);
  assert.ok(all < 0.75, label + " has a visible change at the loop boundary");
  const seam = motion(3, 0, noiseFloor);
  const local = (motion(0, 1, noiseFloor) + motion(2, 3, noiseFloor)) / 2;
  assert.ok(
    local > 0.003 && seam > local * 0.45 && seam < local * 1.7,
    label + " jump or duplicate endpoint",
  );
  console.log(
    label,
    "seam/adjacent motion",
    (seam / local).toFixed(3),
    "mean change",
    all.toFixed(3),
  );
}
checkMotion("MP4", cut, bytes, 15);
checkMotion("GIF", rgb(gif, "select=lt(n\\,2)+gte(n\\,158)"), 960 * 384 * 3);
if (existsSync(glb)) {
  const data = readFileSync(glb);
  assert.equal(data.toString("ascii", 0, 4), "glTF");
  assert.equal(data.readUInt32LE(8), data.length);
  const asset = JSON.parse(
    data.toString("utf8", 20, 20 + data.readUInt32LE(12)),
  );
  assert.equal(asset.animations[0].channels[0].target.path, "rotation");
  assert.equal(
    asset.accessors[asset.animations[0].samplers[0].input].max[0],
    duration,
  );
  assert.ok(Number.isInteger(asset.meshes[0].primitives[0].attributes.COLOR_0));
  console.log(glb, "contains vertex colours and an eight-second animation");
}
