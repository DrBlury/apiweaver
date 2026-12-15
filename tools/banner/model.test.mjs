import assert from "node:assert/strict";
import { test } from "node:test";
import { Quaternion, Vector3 } from "three";
import { trefoil, turn, frameCount } from "./model.mjs";

test("the swept ribbon has complete triangles and a continuous UV seam", () => {
  const { geometry, spine } = trefoil();
  const { position, normal, uv, travel } = geometry.attributes;
  assert.equal(spine.length, 96, "shader sample count");
  const ring =
    Array.from(uv.array).findIndex((value, i) => i % 2 === 0 && value > 0) / 2;
  assert.ok(ring > 2 && position.count % ring === 0);
  assert.equal(geometry.index.count, 6 * (position.count - ring));
  const a = new Vector3(),
    b = new Vector3(),
    c = new Vector3();
  for (let i = 0; i < geometry.index.count; i += 3) {
    a.fromBufferAttribute(position, geometry.index.getX(i));
    b.fromBufferAttribute(position, geometry.index.getX(i + 1));
    c.fromBufferAttribute(position, geometry.index.getX(i + 2));
    assert.ok(
      b.sub(a).cross(c.sub(a)).lengthSq() > 1e-17,
      "degenerate triangle",
    );
  }
  for (let i = 0; i < ring; i++) {
    const j = position.count - ring + ((i + ring / 2) % ring);
    for (const attr of [position, normal, travel]) {
      a.fromBufferAttribute(attr, i);
      b.fromBufferAttribute(attr, j);
      assert.ok(a.distanceTo(b) < 1e-5, "split seam");
    }
    assert.ok(Math.abs(uv.getY(i) + uv.getY(j) - 1) < 1e-6);
    assert.equal(uv.getX(j) - uv.getX(i), 2);
  }
});

test("the silhouette stays upright and the sway joins smoothly at the loop boundary", () => {
  const poses = Array.from({ length: frameCount + 1 }, (_, i) =>
    new Quaternion().setFromEuler(turn(i / frameCount)),
  );
  assert.ok(poses[0].angleTo(poses.at(-1)) < 1e-6);
  let distance = 0;
  for (let i = 1; i < poses.length; i++) {
    const arc = poses[i - 1].angleTo(poses[i]);
    assert.ok(arc > 0 && arc < 0.002);
    distance += arc;
  }
  assert.ok(distance > 0.15 && distance < 0.24, "expected restrained motion");
  for (const pose of poses) {
    assert.ok(
      pose.angleTo(poses[0]) < 0.066,
      "motion exceeds 3.8 degrees from the start",
    );
  }
});
