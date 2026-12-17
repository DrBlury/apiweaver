# APIWeaver in silver and violet

The ribbon is a closed trefoil with a rounded rectangular profile. The camera stays fixed. Over eight seconds the knot tilts a few degrees and a moving studio light traces its edge. No textures, system fonts or external media are needed.

## Preview

Use Node.js 22 or newer and npm in `tools/banner`. These tools are independent of the Go packages.

```sh
npm ci --ignore-scripts
npx playwright install chromium
npm test
npm start
```

Open the printed loopback address in a browser with WebGL 2 and floating-point colour buffers. Reduced motion shows the opening pose. Moving the tab to the background stops the render loop. Stop the local server with Ctrl+C.

## Export

Install FFmpeg with libx264, palettegen and paletteuse, plus FFprobe. Allow 500 MB for temporary frames. The scripts use an isolated loopback server and write to the ignored `out/` directory. Repeated exports replace files in that directory.

```sh
npm run preview
npm run model
npm run render
npm run verify
```

| File | Result |
| --- | --- |
| `preview.png` | Opening pose before encoding |
| `apiweaver.mp4` | 1,500 × 600, 40 fps, eight seconds, no audio |
| `apiweaver.png` | First decoded MP4 frame for still previews |
| `apiweaver.gif` | 960 × 384, 160 frames, 50 ms each |
| `apiweaver.glb` | Animated glTF 2.0 mesh with vertex colours and a metallic material |

Copy the GIF to `../../assets/banner.gif` after checking the cycle. Use `../../assets/banner.jpg` for a still poster. The [project README](../../README.md) selects the [static SVG banner](../../assets/brand/banner.svg) for readers who prefer reduced motion. In Blender, choose **File → Import → glTF 2.0**, select the GLB and switch to Material Preview. The GLB uses the viewer’s reflections and lighting. The rendered banner includes the studio floor, softboxes, bloom and wordmark.

## How the render works

- [The mesh](model.mjs) sweeps a crowned profile with polished edges along an analytic trefoil. Three half twists exchange the two sides at the join. The last ring shares its normals with the opposite half of the first ring.
- [The shaders](shaders.mjs) place the silver and violet finishes by distance along the curve. Reflections, an occlusion estimate from neighbouring sections and a four-level blur give the ribbon its depth.
- [The scene](scene.mjs) fixes the camera against the opening pose and draws a double-resolution depth buffer before compositing the [vector lockup](lockup.svg).
- [The exporter](render.mjs) samples the half-open interval from 0 to 1. The GIF uses every second sample. The [model export](export.mjs) includes the closing pose for interpolation.

`npm test` checks mesh continuity, triangle area, normals and the motion envelope. `npm run verify` checks dimensions, timing, poster identity, changes across the loop boundary and the optional model’s animation. Review the reflections in a small preview as well as at full size.
