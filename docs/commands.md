---
type: reference
description: Every plate command with its usage line, then what each one writes, refuses and caches, and the generate loop.
links:
  - rel: part-of
    to: README.md
  - rel: see-also
    to: docs/design.md
---

# Commands

`plate <command> -h` lists each flag with its default; for `pdf`, `grade` and `generate accept`, `plate <command> <verb> -h` does. ⚠ marks a command that creates pixels the source never had (see *Synthesis* at the end).

| Command | Does | Usage |
|---|---|---|
| `cutout` | Lifts the subject out of an image as RGBA, down to hair and fur; `--upscale` enlarges a small source 4× with DAT first, as `upscale` does, and answers to the synthesis policy | `plate cutout [--upscale] [--coarse vision\|birefnet] [--height PX] [--tile PX] [--band-in D] [--band-out D] [--despill PRESET] [--despill-hue A:B] [--despill-clean A:B] [--despill-chroma A:B] [--despill-lmax L] [--despill-hue-end H] <in> <out.png>` |
| `inpaint` ⚠ | Fills a masked region with LaMa | `plate inpaint --mask mask.png <in> <out.png>` |
| `infill` ⚠ | Fills a hole in a flat ground, matching the surrounding colour and grain | `plate infill --mask mask.png [--levels 150,60,20,6] [--grain 1] [--seed 1] <in> <out.png>` |
| `upscale` ⚠ | Enlarges 4× with DAT, sharpening existing detail without inventing texture | `plate upscale <in> <out.png>` |
| `grade fit` | Recovers a reference image's colour grade as a lookup table | `plate grade fit --ref ref.png [--ref-crop x,y,w,h] [--exclude x,y,w,h]... [--level 8] [--min-inliers 40] <subject.png> <out-hald.png>` |
| `grade apply` | Applies that lookup table, keeping transparency | `plate grade apply --clut hald.png <in> <out.png>` |
| `render` | HTML to PNG, JPEG, PDF or settled HTML with headless Chrome, guarded against Chrome's silent failures, skipped when nothing changed | `plate render [--png out.png [--transparent]] [--jpeg out.jpg [--quality Q]] [--pdf out.pdf] [--html out.html] [--size WxH] [--scale S] [--blank-margin PX] [--budget MS] [--fail-if TEXT]... [--cookies FILE] [--force] <page.html\|URL>` |
| `build` | Renders every target in a manifest in parallel, skipping the unchanged ones | `plate build [--out DIR] [--jobs N] [--force] [--fail-if TEXT]... <manifest> [NAME...]` |
| `press` | Converts a PDF to a print master (text as outlines, vector under a Chrome gradient or repeating background; a page whose tile needs thousands of repeats flattened to one image at `--max-ppi` with its text; CMYK colour; brand colours at the exact CMYK given, black included: `000000=0,0,0,100` prints black in black ink alone; once any `--cmyk` is given, text in a K-only fill overprints unless `--knockout` or the file is flattened), refuses total ink over `--max-ink`, and checks the master against a soft proof; `--verify` checks an existing master and writes nothing | `plate press --icc profile.icc [--cmyk RRGGBB=C,M,Y,K]... [--max-ppi N] [--jpeg Q] [--max-rmse R] [--region x,y,w,h:max]... [--proof-width PX] [--max-ink PCT] [--knockout] (<in.pdf> <out.pdf> \| --verify <master.pdf> <in.pdf>)` |
| `pdf info` | Prints a PDF's metadata and whether it has a text layer, which says whether to read its text or render its pages | `plate pdf info <in.pdf>` |
| `pdf text` | Extracts a PDF's text with its layout | `plate pdf text [--pages N\|N-M] <in.pdf>` |
| `pdf pages` | Renders PDF pages to PNG and prints each path; `--transparent` leaves the ground clear, for artwork such as a white logo | `plate pdf pages [--pages N\|N-M] [--out DIR] [--dpi N] [--transparent] <in.pdf>` |
| `pdf images` | Extracts a PDF's embedded images and prints each path | `plate pdf images [--pages N\|N-M] [--out DIR] <in.pdf>` |
| `pdf extract` | Copies pages of a PDF, unchanged, to a PDF of their own: one artwork of a multi-page file, for a print shop that takes one file per item | `plate pdf extract --pages N\|N-M [--force] -o out.pdf <in.pdf>` |
| `pdf duplex` | A double-sided print file: each front page followed by its back, unchanged; a one-page back repeats behind every front page (numbered cards with the same terms), or the back pairs page for page | `plate pdf duplex --back back.pdf [--force] -o out.pdf <front.pdf>` |
| `pdf svg` | One page of a PDF as an SVG, its paths kept as paths: a logo from a print-ready PDF that stays sharp at any size on a web page; `--trim` fits it to the painted artwork | `plate pdf svg [--page N] [--trim] [--force] -o out.svg <in.pdf>` |
| `impose` | Puts an A5 flyer two-up on an A4 sheet, cut down the middle: a single page on one side, or a front and back on both sides, printed double-sided with flip on short edge | `plate impose [--cut-mark] [--force] -o out.pdf <in.pdf>` |
| `marks` | A print shop's copy of a PDF: each page unchanged at its trim size, with bleed (default 3 mm) and crop marks, TrimBox and BleedBox set | `plate marks [--bleed MM] [--trim WxH] [--force] -o out.pdf <in.pdf>` |
| `doc` | Renders markdown or HTML to a PDF with a plain document look: A4, a running head from the first heading, page numbers, ruled tables | `plate doc [--css FILE] <in.md\|in.html> <out.pdf>` |
| `slides` | Previews a Google Slides deck that Drive will not export, from its Slides API JSON: one PNG per slide, in the fonts the deck names | `plate slides [--pages LIST] [--out DIR] [--scale S] <deck.json\|->` |
| `shrink` | Resizes down to a small, sharp web asset: PNG at maximum lossless compression, or WebP, alpha kept, never enlarging | `plate shrink (--width PX \| --height PX \| --width PX --height PX \| --fit PX) [--quality Q] <in> <out.png\|out.webp>...` |
| `adjust` | Straightens a photo and sets its light and colour, creating no pixels; a turn is cut to the largest box of the same shape inside it, and light and colour are written in sRGB | `plate adjust [--rotate DEG] [--exposure STOPS] [--contrast N] [--highlights N] [--shadows N] [--warmth N] [--tint N] [--saturation N] <in> <out>` |
| `crop` | Cuts a box out of an image, measured in px on the image as displayed (EXIF rotation applied); depth, profile and alpha stay the source's; refuses a box past the edge | `plate crop --box X,Y,W,H <in> <out>` |
| `icon` | Makes a macOS app icon (`.icns`) and PNGs from a tile drawn edge to edge, placed in Apple's icon grid and rendered natively at every size | `plate icon [--icns out.icns] [--png PX:out.png]... <tile.svg\|tile.png>` |
| `blend` | Lays translucent render layers over an opaque render, far to near, each pixel only where the layer is nearer than the base's depth (grayscale depth PNGs, near white, 0 for no geometry, 8 or 16 bit); `alpha` is one face's, applied `layers` times (default 1) so a closed solid's two faces give 1-(1-alpha)^2; base pixels without geometry keep their colour and alpha; `--ink` names the renderer's line colour, whose pixels over a layer's surface take the nearest surface colour, and in the base take the depth of the nearest surface touching them; `--layer-gain` multiplies every layer's colour after that, clamped; `--lines` lays edges seen through the layers on the farthest surface, under the layers, only where a layer lands; refuses a size mismatch | `plate blend --base base.png --base-depth depth.png --base-near N --base-far F [--layer layer.png:depth.png:near:far:alpha[:layers]]... [--ink RRGGBB] [--layer-gain F] [--lines lines.png] --out out.png` |
| `gain` | Multiplies a render's colours by a factor, clamped at 255, where a mask PNG is opaque and at least `--mask-min` (default 0.25) in luminance, or everywhere with no mask; transparent pixels and alpha are kept; refuses a mask of another size | `plate gain --by F [--mask mask.png [--mask-min M]] --out out.png in.png` |
| `diff` | Compares two images after lining them up, so a small shift doesn't fail everything; or two clips frame by frame, scored by their worst frame | `plate diff [--tolerance N] [--max-shift PX] [--step PX] [--threshold PCT] [--out diff.png] <a> <b>` |
| `clip check` | Validates a demo-clip script and prints it normalised, the form a runner reads | `plate clip check [--json] <script>` |
| `clip render` | Turns a screen recording and its event log into a short looping clip: trimmed, framed by a fixed or following camera, with captions and touch, click, key or cursor overlays; MP4, WebM, poster, WebP or GIF, with a JSON of its measurements | `plate clip render --script FILE --master FILE --events FILE --out DIR [--caption-css FILE]` |
| `animate` | Captures a page's own animation frame by frame as a muted MP4, WebM, poster, WebP or GIF, with a JSON of its measurements, skipped when nothing changed | `plate animate --size WxH [--scale F] --duration S [--fps N] [--format mp4,webm,poster,webp,gif] [--loop none\|crossfade\|dip] [--budget-kb N] [--budget MS] --out DIR [--name N] [--fail-if TEXT]... [--force] <page.html\|http(s) or file URL>` |
| `walkthrough check` | Validates a walkthrough script and prints it normalised | `plate walkthrough check [--json] <script>` |
| `walkthrough render` | Records a scripted tour of a live web app in headless Chrome, narrated by each step's audio file and captioned: MP4, poster, and a JSON of its measurements and step timings | `plate walkthrough render --script FILE --base-url URL [--warmup PATH]... --out DIR` |
| `pano` | Stitches an Insta360 clip's two lens files into a level 360 equirect from its lens calibration and IMU: a JPEG every `--every`, named by wall-clock time to the millisecond, or one MP4 with the front file's sound, centred on the back lens unless `--centre front`, and each frame's rotation in `pano.tsv` | `plate pano [--every 30s \| --video] [--width 5760] [--mode level\|lock] [--centre back\|front] [--from 0] [--to end] --out <dir> <either .insv>` |
| `reframe` | Cuts a flat view out of a 2:1 equirect along a keyframed path of yaw, pitch and field of view: from a video an MP4 with its sound, cut to `--from` and `--to`, or with `--at` a still; from an image a still | `plate reframe --path <path.toml> [--size 1080x1920] [--from 0] [--to end] [--at <s>] --out <out.mp4\|out.jpg\|out.png> <equirect video\|image>` |
| `count` | Counts the people in photos and 360 equirect frames (a 2:1 frame is one unless `--equirect no`), leaving out the camera's holder below `--nadir-deg` and the sky above `--zenith-deg`: `counts.tsv` with, per frame, the people a detector boxed (`detected`), the people counted from the crowd density map (`density`) and their sum (`estimate`), each counted person's position in `points/<frame>.tsv`, and with `--marked` each frame dotted over its crowd density to check the count by eye, an equirect frame's views beside it. With `--track`, follows the people through a directory of `pano --every` frames and writes `track.tsv` (the people on screen at each time `t`) and `distinct.tsv`: how many different people passed as a range, `low` to `high`, with the `tracks` behind it and the `untracked_share` of people seen only in the crowd density, who are in neither | `plate count [--equirect auto\|yes\|no] [--nadir-deg 35] [--zenith-deg 30] [--marked] --out <dir> <image\|dir>...`, `plate count --track <pano-dir> [--min-seconds 3] [--nadir-deg 35] [--zenith-deg 30] --out <dir>` |
| `fonts` | Embeds web fonts, from files or from Google Fonts by family name, into a CSS file so a page renders from the filesystem, optionally cut to the characters a language uses | `plate fonts [--display block] [--subset latin] [--google FAMILY:WEIGHT:STYLE]... -o fonts.css [FILE:FAMILY:WEIGHT:STYLE]...` |
| `qr` | Makes a QR code SVG that any phone camera decodes | `plate qr [--ec L\|M\|Q\|H] [--fg RRGGBB] [--bg RRGGBB] -o out.svg <text>` |
| `glyphs` | Lays a line of text out in a font and prints each glyph's outline as polygons, kerned, curves flattened to a tolerance, each outer contour carrying its holes | `plate glyphs --font PATH\|FAMILY --size EM [--tolerance T] [--json out.json] <text>` |
| `generate` ⚠ | Makes a round of attempts at a character pose from reference images through a hosted image model, each with a provenance record, and redraws the pose's contact sheet | `plate generate --pose DIR --prompt TEXT --ref IMG [--ref IMG]... [--provider P [--model ID]] [--n 4] [--size 2K] [--aspect W:H]` or `plate generate --list-models [--provider P]` |
| `generate accept` | Copies the attempt you picked out of a pose folder, with its provenance beside it | `plate generate accept --pose DIR <rNN-aMM> <out.png>` |
| `doctor` | Checks every engine against its pin, installs the ones plate manages, prints the install command for the rest, and says which providers' API keys are set | `plate doctor [--install]` |
| `version` | Prints plate's version | `plate version` |

## `render`

`render` captures a page once it has loaded and `--budget` ms (default 5000) of its own time have run, its timers fast-forwarded and its loads waited for, and then once nothing is still loading (fonts, images, videos, same-origin frames) and two frames have been drawn since. A load the page defers, a `loading="lazy"` image out of view or a `preload="none"` video, is not waited for. A page still loading something `--budget` ms later fails, naming what.

`render --html` writes the page's DOM after its scripts have run, a static copy to publish; it needs no `--size`, and refuses a page that does not end in `</html>` or that contains a `--fail-if` string.

`render --png --transparent` gives the PNG an alpha channel: whatever the page leaves transparent (a `background: transparent` html and body) is alpha 0 rather than white, for artwork laid over other artwork.

`render --jpeg` writes the screenshot as a JPEG at `--quality` (default 90); it needs `--size` and refuses `--transparent`.

`render --cookies FILE` loads the page signed in: Chrome holds the file's cookies before the page loads. The file is a Netscape cookie jar, as `curl -c` writes it, or a Playwright storage state. A Secure cookie for a loopback host is sent over plain http, as a dev server serves it. A file with no cookie fails, and a changed file renders again.

`render --blank-margin PX` fails when ink sits within PX CSS px of a page edge, where a printer cannot print: on every page of the PDF, or on the PNG when there is no PDF.

`render` fails a local page that loads a `file://` URL, which Chrome blocks on a served page; reference the file by a relative or absolute path.

`render` skips a local page whose outputs are still those its last successful run with the same options made, and prints `unchanged: <output>`. plate records every file the page loaded and every output, each with its sha256, in `$XDG_CACHE_HOME/plate/render/` (`~/.cache/plate/render/` when that is unset); a new plate build, `SOURCE_DATE_EPOCH` or `PLATE_ENGINE_CHROME_HEADLESS_SHELL` also misses. A remote page, or one that loads anything from another host, always renders. System fonts, the clock, the locale, the installed ImageMagick and poppler versions and a different Chrome at the same override path are not tracked: after changing one, pass `--force`.

A PDF from `render --pdf` or `doc` is dated `SOURCE_DATE_EPOCH`, or 1970-01-01 when that is unset, so an unchanged page renders to identical bytes and a checksum says whether it changed.

`render` and `animate` run the page outside Chrome's sandbox with open network access. A local page, and any script it runs, including one loaded from the network, can read any file you can by absolute path through plate's proxy; a remote page cannot. Give them only pages you trust.

## `build`

`build` reads a manifest, one target per line, `#` starting a comment:

```
# name  page        WxH       scale  outputs  [option...]
flyer   flyer.html  792x1120  2      pdf,png  blank-margin=23
```

The page is relative to the manifest and may carry a `?query`; each output (`pdf`, `png`, `jpeg`, `html`) goes to `--out`, by default `dist` beside the manifest, as `name.pdf`, `name.png`, `name.jpg` or `name.html`. The options are `blank-margin=PX`, `transparent`, `budget=MS`, `quality=Q`, `2up`, which imposes the target's PDF onto `name-2up-a4.pdf` as `impose --force` does (the PDF must be one or two A5 pages), and `marks`, which writes it to `name-marks.pdf` as `marks --force` does, with `trim=WxH` for a page drawn with its bleed, as `marks --trim` takes it, and `back=NAME`, which writes `name-duplex.pdf` as `pdf duplex` does with target `NAME`'s PDF on the back, and with `marks` its print shop's copy, `name-duplex-marks.pdf`. A line with `dur=S` (seconds, e.g. `8s` or `2.5`) is captured as `animate` does: its outputs are `mp4`, `webm`, `gif`, `webp` and `poster` (`name.poster.png`), with `png` and `jpeg` the last frame and `name.json` beside them, and `fps=N`, `loop=none|crossfade|dip` and `budget-kb=N` tune it. A video output needs `dur=`, and `fps=`, `loop=` and `budget-kb=` need it too; `pdf`, `html`, `transparent`, `blank-margin`, `2up`, `marks`, `trim` and `back` are refused on a video line. Naming targets renders only those. It logs `rendered NAME`, `rendered NAME (not cached: REASON)`, `unchanged NAME` or `failed NAME: ERROR` for each target in manifest order, with `imposed NAME-2up-a4.pdf`, `marked NAME-marks.pdf` and `duplexed NAME-duplex.pdf` after a target whose sheet or copy was written, then a count. Targets render in parallel, so a target that loads another target's output fails. A failed target exits 1, and so does an unreadable manifest; an invalid manifest line or an unknown target name exits 2 before anything renders.

## `fonts`

`fonts --subset latin` cuts each font to Basic Latin, Latin-1 Supplement, the common punctuation (dashes, curly quotes, ellipsis) and the euro sign before embedding it, which takes a typical text face from about 150 KB to about 35 KB. It needs `.ttf` or `.otf` input and keeps that format.

`fonts --google` fetches a face from Google Fonts once into plate's cache. Google also serves the faces Docs and Slides offer outside its catalogue, such as Calibri; a face it does not serve, such as Arial, is an error.

## `slides`

`slides` takes the JSON `presentations.get` returns, as a file or `-` for stdin; plate never calls Google's APIs itself. It writes each slide as `sNN.html` beside `sNN.png` in `--out` and prints the PNG paths. `--pages` takes slide numbers, ranges and slide object IDs, comma-separated. It fetches the pictures and, through `fonts --google`, every face the slides name, so text wraps where Slides wraps it; a face Google does not serve is named on stderr. Picture URLs in the JSON expire about 30 minutes after it was fetched, so run `slides` within that window. Lines, tables, videos, charts and word art are not drawn, and it says which slides had them; bullets, autofit and a crop's rotation are not drawn either.

## `impose` and `marks`

`impose` takes one page, or two (the front then the back), each A5 to within 1 mm, both portrait or both landscape; anything else is refused with the page count and size it found. Each copy keeps the source's vectors, text, fonts and images, unscaled; a landscape flyer is turned a quarter to fit its half. A `press` master's output intent is kept; links and tags are dropped. It refuses to replace an existing output unless given `--force`.

`marks` sets each page at the ISO A size it is within 1 mm of (so A4 as Chrome prints it, 594 x 840 pt, becomes exactly 210 x 297 mm), or at its own size, in the middle of a sheet with the bleed round it and hairline crop marks in registration colour starting at the bleed's edge. The bleed holds nothing past the page's edge, which is right for a page with a white margin. A page inked to its edge is drawn with its bleed instead, its artwork running past the trim, and given `--trim WxH` (mm): the whole page becomes the trim plus the bleed, so the bleed carries the artwork. Like `impose`, it keeps the source's vectors, text, fonts and images, and refuses to replace an existing output unless given `--force`.

## `shrink` and `icon`

`shrink` scales the image down to fit `--width`, `--height` or both, or with `--fit` so its longest side is that size. Each output's extension picks its format; `o.png o.webp` writes both, so you can keep the smaller. WebP is lossy at `--quality` (default 90) with lossless alpha.

`icon` takes the tile as it should look, rounded corners included, filling its square, and draws it in the 824 px box centred on a 1024 px canvas that every macOS app icon uses; an icon drawn to the canvas edge shows larger than every other app in the Dock. The `.icns` holds the ten entries macOS reads, 16 to 1024 px at 1x and 2x, and each `--png` is the same icon at PX px (1 to 1024). Name `--icns`, `--png` or both.

## `clip render`

`clip render` writes `<name>.<ext>` into `--out` for each format the script lists (`mp4`, `webm`, `poster.png` for `poster`, `webp`, `gif`), plus `<name>.json`: the clip's size, frame rate, frame count and duration, the span of the recording it shows and how much idle time was cut from it, each file's size, its sharpness and loop-seam scores, and how many frames at each end closing the loop changed. It prints `wrote <path> (<bytes> bytes)` for each file. Any still stretch between steps longer than the script's `[output] max_idle_ms` (default 500, 100 to 60000) is cut to that length from its middle, so the time a driver spends between steps never shows; captions, touches and the camera stay with the picture. A blinking caret counts as still. An action, its `hold_ms` and its touch, click or key overlay, a caption's fade, a `pause` step, and a following camera's pan and lead before the action it moves to are never cut. A clip whose last frame visibly differs from its first has its loop closed over its final and opening frames. The script's `[output] loop` picks how: `crossfade` (the default) blends the end into the start, and `dip` eases both ends to the opening frame's dominant colour and back, so no frame shows the end and the start at once. Use `dip` when the clip ends in a different state from the one it starts in, such as a row added. The poster is the first frame the loop leaves unchanged. The MP4 is muted, constant frame rate and faststart, so a web view or Electron autoplays it inline, and it draws a colour as the page beside it does in Safari. The WebM is AV1, which Safari plays only on hardware with an AV1 decoder, so a page lists the MP4 as its fallback source. The WebP holds every frame in memory at 16 bits per channel while it encodes, about 20 MB per 1080×2348 frame, so a 10-second clip at 60 fps needs over 12 GB; list it only for short or small clips. `--caption-css` loads after plate's caption style.

`clip render` refuses before decoding anything when the event log's sync error exceeds one frame, when the recording's screen size differs from the log's, or when the recording ends before the log's first action; it warns when the recording ends before the last action. A recording that stops early because its screen stood still is fine: its last frame is held to the log's end. It also refuses a camera that would upsample the recording. After encoding it fails when the MP4 is over the script's `budget_kb`, when the MP4 or WebM loses too much of the frames' fine detail (sharpness, measured per colour channel, so smeared coloured text counts), or when the loop's last frame visibly differs from its first. Each failure names the measured value. A refused log or recording leaves an earlier run's files in place; any later failure leaves none for that name, and new files are moved in only once every check has passed.

## `animate`

`animate` writes `<name>.<ext>` into `--out` for each `--format` (default `mp4`), named for the page unless `--name` says otherwise, plus `<name>.json` in `clip render`'s shape without the trim: size, frame rate, frame count and duration, each file's size, its sharpness and loop-seam scores, and how many frames at each end closing the loop changed. It prints `wrote <path> (<bytes> bytes)` for each file, or `unchanged <name>` when nothing the page loaded and no output has changed since its last success (`--force` captures anyway). The page's animation runs on plate's clock: CSS, Web Animations, requestAnimationFrame, timers, SVG and video, frame-exact. Frame n is the page at n/`--fps` s (default 30, up to 120), for `--duration` × `--fps` frames, at `--size` × `--scale` px. The last frame, the poster, is the page at `--duration` − 1/`--fps` s, so an ending meant for the poster holds for at least a frame. `--budget` (default 5000 ms) is how long the page may take to settle before the first frame. `--loop` defaults to `none`; `crossfade` and `dip` close the loop as `clip render`'s do. Encodes, sharpness and `--budget-kb` are as `clip render`'s.

`animate` refuses before Chrome starts an MP4 or WebM with an odd pixel side, an fps outside 1 to 120, or a duration under two frames. It refuses a page that does not settle within `--budget` (naming what is pending), a page that does not open within `--budget` plus 5 s, a page that throws, a video that cannot play, a cross-origin iframe, a frame that does not finish within `--budget` plus 5 s, a page whose every frame is one colour, a page where no frame differs from the first, and a last frame whose markup contains a `--fail-if` string. A refusal before Chrome starts leaves an earlier run's files in place; a capture that fails leaves none of its files for that name.

## `walkthrough`

`walkthrough render` drives a live web app in headless Chrome in real time, from a TOML script, and writes `<name>.mp4` (H.264 and AAC), `<name>.poster.png` and `<name>.json` into `--out`. It prints `wrote <path> (<bytes> bytes)` for each. `--base-url` is the app's address; a step's `url` resolves against it. Each `--warmup PATH` (repeatable, resolved against `--base-url`) is opened before recording and never shown, so the recording starts from a blank page in the session the warmup left, cookies included.

`walkthrough check` validates a script and prints it normalised, with every default filled in; `--json` prints only the JSON. It reports every fault at once, led by its key path.

A script is `version = 1`, a `name` (the output files' name), optional `width` (default 1440) and `height` (default 900), both even, and optional `fps` (default 30, 1 to 120), then one `[[step]]` table per step:

| `action` | Needs | Does |
|---|---|---|
| `goto` | `url` | Opens the page |
| `click` | `selector` | Glides the cursor to the element and clicks it |
| `type` | `selector`, `text` | Clicks the element and types the text |
| `press` | `key` | Presses a key (the keys `clip` accepts) |
| `wait_for` | `selector` | Waits for the element |

Any step may also carry `caption`, shown in a bar for the step (a step without one clears the bar); `audio`, a file relative to the script, laid over the step; and `timeout_ms` (default 10000), how long its target may take to appear. A selector must match exactly one visible, uncovered element within the timeout, or the render fails naming the step.

Each step starts where the one before ended and ends once its action has played, the network has gone quiet and the step has been held for its audio's length plus 0.4 s, at least 0.8 s. Its audio starts 0.3 s after the step does, so narration follows the picture it describes. The sidecar holds the video's size, frame rate, frame count and duration, each file's size, its sharpness, and every step's `start_ms` and `end_ms` on the video's clock. The poster is the last frame of the first step. A render that fails leaves none of its name's earlier outputs behind.

## `pano`

`--every` writes each frame as it goes and `pano.tsv` last, so a run that fails part way leaves the frames written so far and no `pano.tsv`. `--video` runs at about 0.045× real time at the default `--width` and 0.155× at 2880: a minute of footage takes about 22 minutes, or 6½ at 2880.

## `reframe`

A `pano --video` file's clock starts at the clip's `--from`; its `pano.tsv` gives each frame's clip time `t`, so a key's `t` is that time less the first row's.

The path file is one or more `[[key]]` tables, each with `t` (seconds into the source, not the cut, so one path serves any `--from`), `yaw` (degrees right of the equirect's centre), `pitch` (degrees up) and `fov` (degrees across the output's width), in increasing `t`:

```toml
[[key]]
t = 30
yaw = 10
pitch = -5
fov = 70

[[key]]
t = 40
yaw = -70
pitch = -5
fov = 70
```

Between two keys each value eases with smoothstep; the view holds at the first key before it and at the last after it, so one key is a fixed view. Yaw eases literally between keys: 350 to 10 turns 340°; write 370 for the short way.

A key past the source's end is refused by name, as is a view wider than `maxFOV` (internal/reframe) across either side of the output.

An image takes a one-key path.

## `generate` — making a pose

`generate` is the one command that needs an API key. Each provider reads its key from an environment variable; set it only for the providers you use. When the variable is unset, plate runs `key_command` from `~/.config/plate/config.toml` (under `$XDG_CONFIG_HOME` when set) and takes the key from its output. It is an argument list, and `{provider}` in it becomes the provider's name:

```toml
key_command = ["pass", "show", "api/{provider}"]
```

A round without a key stops before anything is sent and names the variable, `plate doctor` says whether each provider's key is set and whether `key_command` gave it (never the value), and no key is ever a flag or written to a file. Without `--provider` a run uses the default model, marked in `--list-models`; with `--provider`, `--model` defaults to that provider's first model, and `--model` always needs `--provider`.

The loop, for one pose in a gitignored working folder of your own repo:

1. **Run a round.** `plate generate --pose work/pointing --ref hero.png --prompt "…"` sends `--n` attempts (default 4) and writes `rounds/NN/aMM.png`, each with `aMM.json` beside it: provider, model, prompt, size asked for and pixels made, the sha256 of each reference, cost and date. It prints each path, the pose's total spend, and `sheet.html` and `sheet.png`.
2. **Look at the sheet.** It shows the references, then every attempt of every round, newest round first, each labelled `rNN aMM` with its pixels and cost; `sheet.png` holds the newest rounds that fit one picture, and says how many older ones only `sheet.html` shows. The next round rewords the prompt, adds or drops a reference, tries another model, or passes a near-miss attempt as a `--ref`; that attempt's record is then carried inside the new one's.
3. **Accept one.** `plate generate accept --pose work/pointing r03-a02 assets/pointing.png` writes the image and `assets/pointing.provenance.json`, the record with the full chain of attempts it came from. It never overwrites either file.
4. **Commit the accepted image and its provenance** in your own repo, and run your pipeline (`cutout`, `upscale`, `render`) from that image like any supplied source. The record says where the image came from, not how to make it again: models retire, so the image is what you keep.

Never in a build: no `plate build` line, `render` or `animate` can reach a provider, so re-rendering never spends money or changes the art.

Spend is shown, not capped. Each round prints `pose total $N`, including failed attempts the provider charged for (recorded in the round's `failures.json`), and warns on stderr once a pose passes the soft limit (`softLimit` in internal/generate). An attempt the provider charged, or may have, without saying how much is recorded at $0.00, and the round prints `unreported N`. A round in which some attempts failed exits 1 with the reasons. A run cut short leaves `rounds/NN.partial`, which keeps any images it paid for and is never read as part of the pose.

## `glyphs`

`--font` is a font file or an installed family or full name (`Arial`, `Arial Bold`), looked up in the system, `/Library/Fonts` and `~/Library/Fonts` folders, `.ttc` members included. `--size` is the em size in the units the output should have, `--tolerance` the furthest a curve may stray from its polygon in the same units (default size/1000). The JSON, on stdout or at `--json`:

```json
{"ascent": 18.1, "descent": 4.2, "capHeight": 14.3, "advance": 25.2,
 "glyphs": [{"char": "A", "x": 0,
   "shapes": [{"outer": [[x, y], ...], "holes": [[[x, y], ...], ...]}]}]}
```

y is up with the baseline at 0; `descent` is positive. A glyph's `x` is its pen position with kerning from the `kern` table applied, and its shapes' coordinates are relative to it. Each outer contour (counter-clockwise) holds the holes nested inside it (clockwise); a ring does not repeat its first point. A space is a glyph with no shapes. A character the font lacks, or a control character, is refused.

## Synthesis

⚠ `inpaint`, `infill`, `upscale`, `cutout --upscale` and `generate` create pixels the source never had. A project that forbids this puts `synthesis = "forbid"` in a `plate.toml`, and they refuse to run.
