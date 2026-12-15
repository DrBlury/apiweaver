import * as T from "three";
import { GLTFExporter } from "three/addons/exporters/GLTFExporter.js";
import {
  trefoil,
  turn,
  frameCount,
  duration,
  fps,
  modelScale,
} from "./model.mjs";

// Bake the silver and violet regions into vertex colours. An ordinary
// physically based glTF material picks up the viewer's own studio light.
export async function exportKnot() {
  const { geometry } = trefoil();
  const uv = geometry.getAttribute("uv");
  const colors = [];
  const silver = new T.Color(0xd0cadd),
    violet = new T.Color(0xb678fe);
  const smooth = T.MathUtils.smoothstep;
  for (let i = 0; i < uv.count; i++) {
    const u = uv.getX(i),
      v = uv.getY(i);
    const tint =
      1 -
      smooth(u, 0.247, 0.335) +
      smooth(u, 0.64, 0.72) -
      smooth(u, 1.34, 1.52) +
      smooth(u, 1.985, 2);
    const ink = silver.clone().lerp(violet, tint);
    if (Math.min(v, 1 - v) < 0.035) ink.lerp(new T.Color(0xfde5ff), 0.45);
    colors.push(...ink.toArray());
  }
  geometry.setAttribute("color", new T.Float32BufferAttribute(colors, 3));
  geometry.deleteAttribute("travel");
  geometry.deleteAttribute("uv");
  const material = new T.MeshStandardMaterial({
    vertexColors: true,
    metalness: 0.68,
    roughness: 0.245,
  });
  const band = new T.Mesh(geometry, material);
  band.name = "Trefoil";
  band.rotation.copy(turn(0));
  const root = new T.Group();
  root.name = "APIWeaver";
  root.scale.copy(modelScale);
  root.add(band);

  const times = [],
    values = [];
  for (let i = 0; i <= frameCount; i++) {
    times.push(i / fps);
    values.push(
      ...new T.Quaternion().setFromEuler(turn(i / frameCount)).toArray(),
    );
  }
  const track = new T.QuaternionKeyframeTrack(
    "Trefoil.quaternion",
    times,
    values,
  );
  const clip = new T.AnimationClip("Weave", duration, [track]);
  const buffer = await new GLTFExporter().parseAsync(root, {
    binary: true,
    animations: [clip],
    trs: true,
  });
  const data = new FileReader();
  return new Promise((resolve, reject) => {
    data.onload = () => resolve(data.result);
    data.onerror = () => reject(data.error);
    data.readAsDataURL(new Blob([buffer], { type: "model/gltf-binary" }));
  });
}
