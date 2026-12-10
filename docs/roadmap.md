---
type: roadmap
links:
  - rel: see-also
    to: docs/design.md
    note: the architecture each phase builds toward
---

# plate — roadmap

Phases in build order. Each ships when its acceptance gate passes.

| Phase | Lane | Scope | Gate |
|---|---|---|---|
| 0 | Shipped | Repo, CLI stub, `version` | `just gate` |
| 1 | Shipped | `internal/engine`, `internal/pins`, `doctor`, the `plate.toml` synthesis policy, the `quality/` harness | stub-engine tests; `doctor` reports this machine accurately |
| 2 | Shipped | Deterministic ops: `render`, `press`, `diff`, `fonts`, `qr`, `grade apply` | unit tests and quality cases pass |
| 3 | Shipped | ML ops: `cutout`, `grade fit`, `inpaint`, `upscale`, `infill` | quality cases pass at their recorded thresholds |
| 4 | Shipped | `v0.1.0` release | release gate green; README curated |
| 5 | Not started | Regression check against the pipelines plate replaces, then each project's cutover | no measured regression; each cutover approved by its owner |
| 6 | Shipped | Documents and PDFs: a PDF inspect command (metadata with a text-layer check, text, page renders, embedded images) and markdown to PDF with a neutral default document stylesheet, pandoc pinned | unit tests with stub engines; a rendered document checked page by page |
| 7 | Shipped | Demo clips: `clip check` (the clip-script schema a runner reads) and `clip render` (trim, idle compression, camera, overlays, a crossfaded or dipped loop, MP4/WebM/poster/WebP/GIF, measured checks), ffmpeg pinned | unit tests; `clip-*` quality cases at their recorded thresholds |
| 8 | Shipped | Motion: `animate` (a page's animation captured on plate's clock, embedded video seeked with it), `internal/cdp`, clip's encode and checks moved to `internal/video`, video outputs and `dur=`/`fps=` in `plate build` | unit tests; `animate-*` quality cases: two captures frame-identical, thin moving text at clip's sharpness floor, embedded videos frame-matched to their sources, one started late, from partway in and looping, and a page whose animation never ran refused |
| 9 | Shipped | Generation: `generate` and `generate accept` (character poses from reference images through hosted image models, `internal/genai` with four providers, a provenance record per attempt, a contact sheet per pose), kept off every build path | unit tests against httptest providers; `TestOnlyGenerateReachesGenai` |
| 10 | Shipped | Narrated walkthroughs: a script of browser steps (go to, click, type, press, wait for), each with an audio file and a caption, recorded from headless Chrome driving a live web app in real time; each step held for its audio's length, the audio laid over it, the caption burned in; a long-form MP4 and poster with clip's measurements; a step whose target never appears fails the render, naming the step | unit tests; a quality case recording a fixture app twice to the same step timings, and one with a missing target refused |
| 11 | Shipped | 360 footage: `pano` (an Insta360 X3 pair stitched from its lens calibration and levelled by its IMU, stills on a wall clock or one MP4, `pano.tsv`), `count` (people per photo or equirect frame from a detector and a crowd density map, each placed; `--track` gives distinct people over `pano` frames as a range), `reframe` (a flat view along a keyframed path, as a still or an MP4 with its sound), `internal/insv`, `internal/tsv`, `imgsize.IsEquirect`, and the `count`, `points`, `range` and `av-length` quality metrics | unit tests; `pano-seam`, `pano-level`, `pano-centre-back`, `count-*` (totals, placement, holder and sky cut, whole sphere, `count-track-distinct`), `reframe-aims`, `reframe-keeps-sound` and `reframe-pan-*` quality cases at their recorded thresholds |

**Phase 5 changes nothing in a consuming project until its owner approves
that project's cutover.** The check runs plate beside the existing pipeline,
reading the project's assets without writing to its tree.

## Sequencing

Phases run in order, except where one needs nothing from the phase before
it: phases 6 onward add commands and cut no project over, so they run
independently of phase 5. Within a phase, order is open.

## Deferred

- **generate's default model rests on one character.** The `Default` pin in
  internal/pins/imagemodels.go was judged on a single character no model had
  seen, in four poses. `just bakeoff`'s reference (Big Buck Bunny) is likely
  in every model's training data, so the recipe measures recall more than
  reference-following. Unlock: an openly licensed character no model can
  have seen as the bake-off reference, then the recipe rerun.
- **generate has no masked repaint.** Every attempt redraws the whole
  image; a near-miss is fixed by another round with it as a reference.
  Deferred because whole-image rounds are enough to make new poses.
  Unlock: a supplied image needing a local fix that a full regeneration
  cannot make without drifting, then a `--mask` on the providers that take
  one (OpenAI and FLUX do; Gemini does not).
- **generate runs no local, open-weight model.** Deferred because hosted
  models lead on keeping a character on-model and run in seconds. Unlock:
  an open-weight model that a bake-off judges level with the default, then
  it joins as another `genai.Provider`.
- **Gemini 3 Pro Image through OpenRouter returns about 1K pixels** at any
  `--size`, with or without `--aspect` (noted at its pin). Unlock:
  OpenRouter honouring the size, or the bake-off choosing it, then routing
  it through the direct `google` provider, which sends `imageSize` itself.
- **The google provider calls `generateContent`,** which Google labels
  legacy in favour of its Interactions API, with no retirement date.
  Deferred because it works and the models plate pins are served there.
  Unlock: a retirement date, or a pinned model only the Interactions API
  serves, then the provider moved to it behind the same `genai.Provider`.
- **The direct openai, bfl and google adapters have not been called live**;
  only `openrouter` has, through the bake-off. Their request shapes come from
  the providers' docs. Unlock: a key for one of them, then one live round.
- **Some possibly billed attempts carry no record.** An openai request that
  times out after it was sent is a round error, a bfl submit that times out
  after sending is not marked unreported, and a google request that times out
  after sending, or whose 2xx body is cut off, is a plain failure; openrouter
  marks these cases. Deferred because openrouter is the default. Unlock: any
  of those adapters in regular use, then the same `Unreported` mark.
- **google prices an attempt by the per-image rate,** ignoring reference
  input tokens, a fraction of a cent. Unlock: the adapter in regular use,
  then pricing from `usageMetadata`.
- **`--aspect` is checked inside each provider,** after the round is claimed
  and before any request, not by `genai.Check`, and google sends it to the API unchecked.
  Unlock: a bad `--aspect` costing a round folder, then the check moved
  into `genai.Check`.

- **animate has no sound.** Every video plate writes is muted. Deferred
  because the first ads are captioned and silent. Unlock: an optional
  `--audio FILE` (and an `audio=` build option) muxed under the frames,
  trimmed and faded to the duration, AAC in the MP4 and Opus in the WebM.
- **animate's clock does not reach workers.** A Web Worker, and an
  OffscreenCanvas drawn from one, keeps real time. Deferred because no scene
  needs one. Unlock: such a scene, then the clock injected into the worker.
- **animate waits only for videos after frame 0.** A font, `<img>` or
  iframe that first appears mid-capture is not awaited, so its frame may
  show it unloaded. Deferred because scene assets are local and load in
  milliseconds. Unlock: a scene with a remote or slow mid-capture asset,
  then the settle checks folded into each seek under the budget.
- **animate never loads a `preload="none"` video.** The clock never plays
  a video natively, so such a video stays without a frame and the capture
  is refused after the budget. Deferred because scenes load their videos
  eagerly. Unlock: a page that needs a lazy video, then a native load on
  its first play.
- **animate's video paint wait is two native frames, not a signal.** After
  a video's `seeked`, a seek waits two `requestAnimationFrame`s for the
  frame to reach the compositor. Deferred because the quality cases pass.
  Unlock: a flake, then `requestVideoFrameCallback`.
- **animate's frames are not reproducible for every scene.** In a CSS-only
  scene at 1080 px (keyframed transforms, ghost copies with an opacity smear,
  a whole-body shake), one block of display text has two rasters a level
  apart in a few pixels. Chrome usually moves to the second at the first
  screenshot; under load (several captures at once) it keeps the first until
  the scene's first large invalidation, so frame 0, or frames 0 to that
  point, differ, and the encode spreads the change through the MP4's bytes.
  Every later frame is identical. Measured over 24 captures under load: as
  built, about half differ; one discarded screenshot at time 0 before frame
  0, 1 in 24; `--disable-lcd-text`, about half; `--run-all-compositor-stages-before-draw`
  (with or without threaded animation, checker imaging and partial raster
  off), nearly every capture different. A consumer comparing builds compares
  clips with `diff`, whose worst frame scores these at 0.1%. Unlock: the
  scene reduced to a quality case that reproduces under load, then the
  switch's trigger pinned in Chrome.

- **doctor runs no managed engine.** `doctor` reports chrome-headless-shell
  ok once its pinned build is unpacked, without starting it, so a Linux host
  missing Chrome's shared libraries (libnss3 and the like) passes `doctor`
  and fails at the first `render`. Deferred because the hosts plate is
  measured on have them. Unlock: `doctor` smoke-runs each managed engine
  with `--version` and reports the loader's error.

- **render --png captures the viewport, not the whole page.** The PNG is
  exactly `--size`; content below it is cut off. Full-page capture needs the
  DevTools protocol (`Page.captureScreenshot` with `captureBeyondViewport`),
  which a command-line Chrome call cannot reach and `render` does not drive.
  Deferred because no caller has needed a long page. Unlock: such a caller,
  then `internal/cdp` behind a `--full-page` flag.
- **render passes a page whose script threw.** Chrome draws what the script got to before it stopped, and render exits 0. Tried 2026-12-10: listening for `Runtime.exceptionThrown`, and recording errors in the page with an injected listener read after the shot. Both caught the error, and both made a 22678×8882 page drawing tens of thousands of SVG `<use>` nodes stall until Chrome's limit on 3 of 3 renders, against 1 of 3 without either. Unlock: the stall below found first, then either approach measured again on that page.
- **render sometimes stalls on a very heavy page.** The same page renders in 40 to 48 s on 2 of 3 runs and stalls past 5 minutes on the third (measured 2026-12-10, chrome-headless-shell 158). Not yet traced to settle, virtual time or the capture. Unlock: a `quality/` case with a synthetic page of that size, timed over repeated runs, then the stalled step found.

- **fonts --subset embeds TTF or OTF, not woff2.** hb-subset writes only
  the input's sfnt format, so a subset face is about twice the size of the
  same face as woff2 (Open Sans latin: 33 KB against 16 KB). The woff2
  encoder (`woff2_compress`) prints no version, so it cannot be pinned like
  the other engines. Unlock: a pinnable woff2 encoder, or one built into
  plate, measured on the subset.

- **cutout on semi-transparent subjects.** Smoke, glass or a dandelion
  clock may be refused as "no foreground found": their mask is soft across
  the whole subject, not just at its edge, and the empty-frame check
  (`maxBand` in internal/cutout) reads that as a haze. Deferred because no
  measured subject is like that. Unlock: a `quality/` case with such a
  subject, then a `--max-band` flag measured on it.
- **cutout has no BEN3 coarse mask.** Measured 2026-12-07 behind `--coarse birefnet` on every `cutout-*` case: the open BEN3 generator (`PramaLLC/BEN3`, MIT) matched BiRefNet after ViTMatte, cut `green-fringe` by dropping flyaway hair, and failed `cutout-chin-not-seethrough` at 0.0095. Its published lead over BiRefNet belongs to the fusion stage BackgroundErase keeps closed. Unlock: the fusion network released, then the same run.
- **plate has no raster-to-vector command.** Unlimited SVG (`baidu/Unlimited-SVG`, MIT) was measured 2026-12-07 on a supplied club logo and four 62 px pictograms: clean editable lettering and simple glyphs, but a scrambled gear and house, a repeat loop on a photo poster, and only CUDA supported upstream (on this Mac it needs its code patched and runs on the CPU in float32, 1 to 5 minutes an image). Unlock: a version that keeps radial and repeated geometry, then a `vector` command with a quality case on a logo with a known SVG.
- **infill edge stops across holes in one cluster.** Holes whose crops
  overlap (within 3× the coarsest `--levels` radius of each other) share one
  edge-stop flood, so two holes on opposite sides of a strong edge each
  reach, and keep, the other's ground, and both bleed as before. Deferred
  because no measured mask has holes like that: the cases have one hole,
  and a per-hole flood costs a crop per hole. Unlock: a `quality/` case with
  two holes either side of an edge, then a flood per hole (one hole's
  pieces cutting only its own levels) measured on it.
- **infill edge stops at the finer levels.** A ground's pull on a hole is
  weighed at the coarsest `--levels` radius only, so a small dark object at
  a hole's border can be kept while the finer levels, which fill the hole's
  rim, smudge it in. Deferred because no measured case shows it. Unlock:
  a `quality/` case with a small dark object within about 2× the finest
  radius of a hole's border, then a per-level pull measured on it.
- **cutout alpha in the sure regions.** On every tile with unknown
  pixels, the full-resolution pass keeps ViTMatte's alpha across the whole
  tile, including where its trimap says sure foreground or background,
  rather than pinning those pixels to opaque and clear. Deferred because no
  measured case shows ViTMatte straying there. Unlock: a `quality/` case
  where it does, then alpha pinned to the trimap outside the unknown band,
  measured on it.
- **infill edge stops by luma alone.** The edge test compares luma, so a
  ground of the same lightness but a different hue reads as one ground and
  is not cut off; and a strip narrower than about twice the smoothing
  radius is never cut off at all. Deferred because no measured case has
  either. Unlock: a `quality/` case with a same-luma, different-hue ground
  beside a hole, or a thin strip of a different ground, then an edge test
  that sees hue or a finer smoothing, measured on it.
- **upscale colour bleed at alpha edges.** DAT enlarges the colour under
  transparent pixels as if it were picture, so a cut-out whose transparent
  pixels hold junk colour bleeds it into the enlarged soft edge. Deferred
  because no measured case has such a source. Unlock: a `quality/` case
  with a cut-out over junk RGB, then the colour extended under the
  transparency before enlarging, measured on it.
- **qr contrast floor.** `qr` refuses light-on-dark but accepts any darker
  fg, so `--fg 7F7F7F --bg 808080` writes a code no camera reads. Deferred
  because no case measures where decoding fails. Unlock: `qr-decodes` cases
  at falling contrast, then a minimum contrast ratio set below the last
  pass.
- **infill memory on scattered holes.** Holes whose crops overlap share
  one crop (`cluster` in internal/infill), so dust specks a few hundred px
  apart chain into a crop the size of the frame, and the edge-stop and
  texture passes allocate over all of it. Deferred because no measured
  case has many small holes on a large scan. Unlock: a `quality/` case of
  scattered specks on a large frame with its peak memory recorded, then
  per-component crops measured on it.
- **diff reads pixels as stored.** It decodes in Go (`raster.Load`),
  which ignores EXIF orientation, so a phone JPEG stored on its side
  compared with its upright export scores as almost wholly changed. Every
  other op reads sources upright. Deferred because its callers compare
  renders, which carry no orientation. Unlock: a caller diffing camera
  files, then the orientation applied in `raster.Load`, with a rotated
  fixture in diff's tests.
- **impose fits only A5 on A4.** Other two-up or n-up layouts (A6 four to
  an A4, DL three to an A4) and other sheets are refused. Deferred because
  the one caller prints A5 flyers. Unlock: a caller with another size, then
  the sheet and grid as flags and as build options beside `2up`, each
  layout with its own `impose-halves` quality case.
- **clip check accepts `ios` only.** `clip.Adapters` lists the platforms a
  runner adapter exists for; the iOS one lives in a separate tool, not
  plate. Unlock: a runner adapter for macos or android, then the platform
  added to `clip.Adapters`.
- **The desktop cursor travels on an eased path between action points.**
  The event log carries actions, not pointer moves, so the drawn path is
  not the real one. Unlock: an event-log version carrying pointer `move`
  events, read by `clip.ParseEvents` and drawn by `clip.Timeline`.
- **GIF goes through ffmpeg's palette pipeline.** Deferred because no case
  shows it losing to gifski. Unlock: a `quality/` case where it measurably
  does, then gifski pinned.
- **Animated WebP frame times round to whole ms at 60 fps.** Deferred
  because no caller needs exact WebP timing. Unlock: such a caller.
- **Animated WebP loads every frame at once.** `video.Encode` hands the
  frames to ImageMagick, which holds them all at Q16, so memory grows with
  frame count times frame size (a 10-second full-width clip at 60 fps needs over 12 GB).
  Deferred because MP4 and WebM are the formats a page plays, and WebP is
  an opt-in extra. Unlock: a pinned ffmpeg carrying `libwebp_anim`, which
  streams the frames, or encoding in batches and joining them.
- **A 12000x10000 px screenshot comes back with its lower right white.** The `render-large-whole` case fails: a full-bleed photo at `--size 6000x5000 --scale 2` returns a valid PNG, exit 0, white from row 8383 at the left edge and from about row 8200 at the right, in tile-shaped blocks. Measured on this Mac: 12000x8000 px (96 MP) comes back whole, 12000x9000 and 12000x9500 do not; a 30 s `--budget` changes nothing; the previous Chromium pin fails identically, so it is the host or Chrome's compositor, not the version. `render.maxPixels` still admits up to 16384x16384, so `plate render` can write a truncated PNG between about 100 MP and that size. Deferred because no consumer renders past 35 MP. Unlock: find what bounds the capture (macOS release, GPU memory, a Chrome flag), or capture in `Page.captureScreenshot` clips and stitch, then restore `maxPixels` to what the case verifies.
- **`clip-text-scroll-webm-bytes` reads 364003 against its 354000 max.** The webm of moving text is 2.8% above the max the case was calibrated to. Measured: the number is the same on every run and on both Chromium pins, the mp4 case on the same master passes, so it is the VP9 encode (ffmpeg 9.0.2 with libvpx 1.17.0 here; the engine pin is a minimum, `>= 7.1`). Which of the two moved the bytes is unproven: no earlier ffmpeg was installed to compare. Deferred because the webm still plays and the measured file is only slightly over. Unlock: an ffmpeg and libvpx at the calibration's versions to measure against, then either pin the ffmpeg build the case is calibrated on or re-measure on the new encoder and set the max from that spread.
- **The soft proof reads a per-cell tile master worse than a live one.** On `press-repeat-tile-keeps-vector-text`'s page the form-per-cell master proofs at RMSE 0.0881 at `--proof-width 1600`, the same page's patterns left live at 0.0418, although `plate pdf pages` renders the two alike at 150 and 400 dpi (each 0.012 from the other, 0.035 from the source at 400). The gap is in the proof's read of many small soft-masked images, cause unmeasured. Deferred because the master draws right in gs and Quartz and passes its gates. Unlock: a second reader of the master (a different renderer into `internal/cmm`), or isolating whether gs downscales each cell's soft mask at proof resolution, to say which of master and proof is off.
- **press flattens a page whose repeating tile needs over `maxInstances` cells.**
  A fill of a small transparent tile (a CSS `background-repeat` of a few px)
  that would take more form draws than that stays a pattern, so the page is
  flattened into one lossless CMYK image at `--max-ppi`, its text included:
  text is pixels, black text stays knocked out and `--jpeg` misses a cut-out
  on it. Deferred because no source has needed more cells, and a draw per
  cell grows the content stream with them. Unlock: a source with such a tile
  whose flattened text or size misses a gate, then one image of the tiled
  area or a larger tile holding several repeats, measured on a quality case
  shaped like that page.
- **`/PlateKO` resets overprint to the PDF default after black text**, wiping
  an overprint the source set. Deferred because Chrome never sets one.
  Unlock: a non-Chrome source that sets overprint, then a reset that
  restores the prior state.
- **An odd `/Resources` or `/ExtGState` anywhere aborts the overprint pass.**
  `withStates` edits every resource dictionary and refuses one it cannot
  read. Deferred because no source has shown one. Unlock: such a file.
- **flatten treats a referenced `/SMask` on an ExtGState as transparency**,
  so it over-flattens. Deferred because the error flattens, which draws
  right. Unlock: a source whose referenced SMask is `/None`.
- **cmm reads v4 `mAB `, lut8 and XYZ-PCS profiles untested.** Only the
  FOGRA39 v2 lut16 profile is measured. Deferred because no other CMYK
  profile with characterisation data is in the assets. Unlock: an openly
  licensed v4 or lut8 CMYK profile with characterisation data, added as an
  asset and a case.
- **flatten misses an opaque pattern under page-level alpha.** An opaque
  tiling pattern painted under a `/ca` below 1 is not detected by
  `transparentTiles`, and Quartz may misplace it. Deferred because no such
  file has shown the misplacement. Unlock: a probe showing the misplacement,
  then the detector extended to it.
- **press-knockout proves only that the master is CMYK.** The harness has no
  stdout-absent or pixel check that the text was knocked out. Deferred
  because the overprint case pins the other half. Unlock: a stdout-absent
  field or a plate-level pixel metric.
- **Sharpness misses a magenta chroma smear.** Magenta keeps its strokes
  through either smear `video.MinSharpness` catches on the other colours
  (see `sharpSigma` in internal/video/measure.go), so a chroma-smearing
  encode of magenta text passes. Deferred because the mp4 settings are
  measured end to end and no colour but magenta slips through. Unlock: a
  per-channel score that separates the magenta smear from a real encode,
  measured on the `clip-text-*` cases.
- **WebKit's video path still differs from the decode reference.** The
  residual after the sRGB tag is recorded at `bt709` in internal/video/encode.go.
  Deferred because the quality harness measures Chromium only. Unlock: a
  WebKit-side measurement in the harness, then the encode tuned against it.
- **frame-code can miss an early frame.** The `frame-code` quality metric
  reads a frame's code from a pixel strip, and a frame before the strip is
  drawn reads as no code. Deferred because the cases that use it start
  after the strip is up. Unlock: a case that needs the first frame, then
  the metric reading the sidecar's start.
- **Repeated quality fixtures are repeated.** The `clip-*` cases in
  `quality/cases.toml` restate shared inputs. Deferred because only the
  clip cases repeat them. Unlock: a case-include feature in the quality
  runner once a second op needs it.

- **pano --video is slow.** It runs well under real time (measured in
  [commands.md](commands.md) → `pano`), because ffmpeg's v360 rebuilds its
  lookup table whenever the rotation changes, which a levelled clip does
  every frame. Deferred because stills on a wall clock are the main use.
  Unlock: a per-frame remap or GPU path measured faster on the same clip.
- **pano feathers the seam; it does not flow it.** The lenses' overlap is
  blended by a feather, so a subject close to the camera can double or
  step there. Deferred because the `pano-*` cases pass. Unlock: a seam
  case the feathered blend fails, then optical-flow blending measured on it.
- **pano reads only the Insta360 X3.** Each model's lens field of view
  (`lensFOV` in internal/pano) and IMU axes (`insv.Axes`) are fitted to its
  own footage. Unlock: a file from another camera, then both fitted on it.
- **count --track's accuracy on real footage is unmeasured.** Its distinct
  range depends on how long a lost track is held for a rejoin, and the only
  truth is the synthetic `count-track-distinct` walkers. Unlock: a
  hand-tracked real clip as a quality case.
- **count undercounts dense crowds.** `count-dense` is the case furthest
  from its truth, its far crowd counted from DM-Count's density map.
  Unlock: a density model with a stated licence that beats DM-Count on the
  `count-*` cases.
