import { execFileSync } from "node:child_process";
import { join } from "node:path";
import { frameCount, fps } from "./model.mjs";

function ffmpeg(...args) {
  execFileSync(
    "ffmpeg",
    ["-nostdin", "-hide_banner", "-loglevel", "error", "-y", ...args],
    {
      stdio: "inherit",
    },
  );
}

export function encode(dir) {
  const input = ["-framerate", String(fps), "-i", join(dir, "%04d.png")];
  const video = [
    ...input,
    "-frames:v",
    String(frameCount),
    "-vf",
    "scale=in_range=full:out_range=tv:out_color_matrix=bt709,format=yuv420p",
    "-c:v",
    "libx264",
    "-crf",
    "13",
    "-preset",
    "slow",
    "-pix_fmt",
    "yuv420p",
    "-profile:v",
    "high",
    "-an",
    "-g",
    String(frameCount),
    "-keyint_min",
    String(frameCount),
    "-sc_threshold",
    "0",
    "-colorspace",
    "bt709",
    "-color_trc",
    "bt709",
    "-color_primaries",
    "bt709",
  ];
  ffmpeg(...video, "-movflags", "+faststart", "out/apiweaver.mp4");

  // Use decoded frame zero to keep reduced motion and first paint identical.
  ffmpeg(
    "-i",
    "out/apiweaver.mp4",
    "-frames:v",
    "1",
    "-update",
    "1",
    "out/apiweaver.png",
  );

  // 20 fps maps exactly to a 5-centisecond frame delay.
  const filter =
    "[0:v]fps=20,scale=960:384:flags=lanczos,split[a][b];" +
    "[a]palettegen=max_colors=256:stats_mode=full[p];" +
    "[b][p]paletteuse=dither=none:diff_mode=rectangle";
  ffmpeg(
    ...input,
    "-filter_complex",
    filter,
    "-gifflags",
    "+offsetting+transdiff",
    "-loop",
    "0",
    "out/apiweaver.gif",
  );
}
