import * as T from "three";
const V = T.Vector3,
  tau = 2 * Math.PI;
export const duration = 8,
  fps = 40,
  frameCount = duration * fps;
export const aspect = 2.5;
export const modelScale = new V(1.107, 1.021, 1);

// Keep the crest upright. With a fixed camera, a small turn reveals the
// changing highlights without moving the lockup or spinning the silhouette.
export function turn(t) {
  const phase = t * tau;
  return new T.Euler(
    0.078 + 0.013 * Math.sin(phase),
    0.218 + 0.046 * Math.sin(phase + 0.3),
    -0.186 + 0.007 * Math.cos(phase),
    "XYZ",
  );
}

// Sweep a crowned, beveled cross section along the analytic trefoil.
// Normalised arc length keeps the material changes aligned to the three crossings.
export function trefoil() {
  const segments = 1152,
    pos = [],
    uv = [],
    idx = [],
    tangents = [],
    tracks = [];
  const half = 0.666,
    depth = 0.067,
    bevel = 0.047,
    profile = [];
  const a = 2.035,
    b = 1.194,
    height = 1.1;
  const knot = (t) =>
    new V(
      a * Math.sin(2 * t) - b * Math.sin(t),
      a * Math.cos(2 * t) + b * Math.cos(t),
      -height * Math.sin(3 * t),
    );
  const tangent = (t) =>
    new V(
      2 * a * Math.cos(2 * t) - b * Math.cos(t),
      -2 * a * Math.sin(2 * t) - b * Math.sin(t),
      -3 * height * Math.cos(3 * t),
    ).normalize();
  for (let side of [1, -1]) {
    for (let j = 0; j <= 12; j++) {
      const u = j / 6 - 1;
      profile.push([
        side * u * (half - bevel),
        side * (depth + 0.009 * (1 - u * u)),
      ]);
    }
    for (let j = 1; j <= 6; j++) {
      const ang = (Math.PI * j) / 7;
      profile.push([
        side * (half - bevel + bevel * Math.sin(ang)),
        side * depth * Math.cos(ang),
      ]);
    }
  }
  let distances = [0],
    prev = knot(0);
  for (let i = 1; i <= segments; i++) {
    const p = knot((i / segments) * tau);
    distances.push(distances.at(-1) + prev.distanceTo(p));
    prev = p;
  }
  const M = profile.length;
  for (let i = 0; i <= segments; i++) {
    const t = (i / segments) * tau,
      p = knot(t),
      Tn = tangent(t),
      r = new V(0, 0, 1).cross(Tn).normalize();
    r.applyAxisAngle(Tn, -1.5 * t + 1.601 - 0.3 * Math.sin(3 * t));
    const up = Tn.clone().cross(r).normalize();
    for (let j = 0; j < M; j++) {
      const [across, thick] = profile[j],
        v = p.clone().addScaledVector(r, across).addScaledVector(up, thick);
      pos.push(v.x, v.y, v.z);
      tangents.push(Tn.x, Tn.y, Tn.z);
      uv.push(
        (2 * distances[i]) / distances.at(-1),
        0.5 + (0.5 * across) / half,
      );
      if (i % 3 === 0 && j % 3 === 0) tracks.push(v);
      if (i < segments) {
        const x = i * M + j,
          y = i * M + ((j + 1) % M);
        idx.push(x, x + M, y, y, x + M, y + M);
      }
    }
  }
  const g = new T.BufferGeometry();
  g.setAttribute("position", new T.Float32BufferAttribute(pos, 3));
  g.setAttribute("travel", new T.Float32BufferAttribute(tangents, 3));
  g.setAttribute("uv", new T.Float32BufferAttribute(uv, 2));
  g.setIndex(idx);
  g.computeVertexNormals();
  // The last ring shares positions with the first but has its own UVs.
  // The three half twists move the last ring halfway around its profile.
  // Pair the coincident vertices to remove the normal discontinuity.
  const n = g.getAttribute("normal");
  for (let i = 0; i < M; i++) {
    let x = ((i + M / 2) % M) + segments * M;
    const avg = new V()
      .fromBufferAttribute(n, i)
      .add(new V().fromBufferAttribute(n, x))
      .normalize();
    n.setXYZ(i, avg.x, avg.y, avg.z);
    n.setXYZ(x, avg.x, avg.y, avg.z);
  }
  return {
    geometry: g,
    framingPoints: tracks,
    spine: Array.from({ length: 96 }, (_, i) => knot((i * tau) / 96)),
  };
}
