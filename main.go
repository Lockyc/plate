// Command plate runs image and render operations for print and web
// pipelines. See README.md for the command set and docs/design.md for how it
// is built.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/lockyc/plate/internal/adjust"
	"github.com/lockyc/plate/internal/animate"
	"github.com/lockyc/plate/internal/blend"
	"github.com/lockyc/plate/internal/build"
	"github.com/lockyc/plate/internal/cli"
	"github.com/lockyc/plate/internal/clip"
	"github.com/lockyc/plate/internal/count"
	"github.com/lockyc/plate/internal/crop"
	"github.com/lockyc/plate/internal/cutout"
	"github.com/lockyc/plate/internal/diff"
	"github.com/lockyc/plate/internal/doc"
	"github.com/lockyc/plate/internal/doctor"
	"github.com/lockyc/plate/internal/fonts"
	"github.com/lockyc/plate/internal/gain"
	"github.com/lockyc/plate/internal/generate"
	"github.com/lockyc/plate/internal/glyphs"
	"github.com/lockyc/plate/internal/grade"
	"github.com/lockyc/plate/internal/icon"
	"github.com/lockyc/plate/internal/impose"
	"github.com/lockyc/plate/internal/infill"
	"github.com/lockyc/plate/internal/inpaint"
	"github.com/lockyc/plate/internal/marks"
	"github.com/lockyc/plate/internal/pano"
	"github.com/lockyc/plate/internal/pdf"
	"github.com/lockyc/plate/internal/policy"
	"github.com/lockyc/plate/internal/press"
	"github.com/lockyc/plate/internal/qr"
	"github.com/lockyc/plate/internal/reframe"
	"github.com/lockyc/plate/internal/render"
	"github.com/lockyc/plate/internal/shrink"
	"github.com/lockyc/plate/internal/slides"
	"github.com/lockyc/plate/internal/upscale"
	"github.com/lockyc/plate/internal/walkthrough"
)

type command struct {
	name    string
	summary string
	main    func(ctx context.Context, args []string, stdout, stderr io.Writer) int
	// synthesises: the command creates pixels the source never had, so
	// plate.toml's synthesis policy is checked before it runs.
	synthesises bool
}

// commands is the dispatch table and the usage text, in display order.
var commands = []command{
	{"version", "print the plate version", versionMain, false},
	{"doctor", "check every engine; --install fetches the ones plate manages", doctor.Main, false},
	{"render", "HTML to PNG, JPEG, PDF or settled HTML with headless Chrome", render.Main, false},
	{"build", "render every target in a manifest, skipping the unchanged ones", build.Main, false},
	{"press", "PDF to a print master: outlined text, CMYK, checked against a soft proof", press.Main, false},
	{"pdf", "inspect a PDF: info with a text-layer check, text, page renders, embedded images; extract pages to their own PDF", pdf.Main, false},
	{"impose", "an A5 flyer two up on an A4 sheet, one side or both, to print and cut", impose.Main, false},
	{"marks", "a print shop's PDF: each page at its trim size, with bleed and crop marks", marks.Main, false},
	{"doc", "markdown or HTML to a PDF with a document stylesheet", doc.Main, false},
	{"slides", "preview a Google Slides deck from its Slides API JSON, one PNG per slide", slides.Main, false},
	{"shrink", "resize down to a small, sharp PNG or WebP for the web", shrink.Main, false},
	{"crop", "cut a box out of an image, measured on it as displayed", crop.Main, false},
	{"adjust", "straighten a photo and set its light and colour", adjust.Main, false},
	{"icon", "a macOS .icns and PNGs from an edge-to-edge tile, in Apple's icon grid", icon.Main, false},
	{"blend", "translucent render layers over an opaque render, depth-tested per pixel", blend.Main, false},
	{"gain", "scale a render's colours by a factor, where a mask selects", gain.Main, false},
	{"diff", "compare two images after lining them up vertically", diff.Main, false},
	{"clip", "check a demo-clip script; render a recording into a looping clip", clip.Main, false},
	{"walkthrough", "check a walkthrough script; record a narrated walkthrough of a web app", walkthrough.Main, false},
	{"animate", "capture a page's animation as a muted MP4, WebM, poster, WebP or GIF", animate.Main, false},
	{"pano", "an Insta360 clip's two lenses to a level 360 equirect: frames or video", pano.Main, false},
	{"reframe", "a flat clip or still from a 360 equirect, along a keyframed view", reframe.Main, false},
	{"fonts", "embed web fonts into a CSS file as data: URIs", fonts.Main, false},
	{"qr", "a QR code SVG, dark on light, quiet zone included", qr.Main, false},
	{"glyphs", "a font's glyph outlines for a line of text as JSON polygons, kerned, curves flattened to a tolerance", glyphs.Main, false},
	{"grade", "grade fit: fit a colour grade from a reference; apply it", grade.Main, false},
	{"cutout", "lift the subject out of an image as RGBA, down to hair and fur", cutout.Main, false},
	{"count", "people in photos or 360 frames: a count per frame, marked frames to check it", count.Main, false},
	{"inpaint", "fill a masked region with LaMa", inpaint.Main, true},
	{"infill", "fill a hole in a flat ground from its surroundings", infill.Main, true},
	{"upscale", "enlarge 4x with DAT", upscale.Main, true},
	{"generate", "attempts at a character pose from reference images, through a hosted model", generate.Main, true},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// The first signal cancels; restoring the default lets a second one kill
	// work that does not watch ctx.
	go func() { <-ctx.Done(); stop() }()
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func usage() string {
	var b strings.Builder
	b.WriteString("usage: plate <command> [flags] [args]\n\ncommands:\n")
	for _, c := range commands {
		s := c.summary
		if c.synthesises {
			s += " (synthesises pixels)"
		}
		fmt.Fprintf(&b, "  %-10s %s\n", c.name, s)
	}
	b.WriteString("\nplate <command> -h prints a command's flags.\n")
	return b.String()
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage())
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage())
		return 0
	}
	for _, c := range commands {
		if c.name == args[0] {
			if c.synthesises {
				wd, err := os.Getwd()
				if err == nil {
					err = policy.CheckSynthesis(wd, c.name)
				}
				if err != nil {
					return cli.Fail(stderr, c.name, err)
				}
			}
			return c.main(ctx, args[1:], stdout, stderr)
		}
	}
	fmt.Fprintf(stderr, "plate: unknown command %q\n\n%s", args[0], usage())
	return 2
}

func versionMain(_ context.Context, _ []string, stdout, _ io.Writer) int {
	fmt.Fprintln(stdout, version)
	return 0
}
