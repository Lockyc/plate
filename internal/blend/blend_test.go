package blend

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lockyc/plate/internal/raster"
)

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func solid(c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	for x := range 2 {
		img.SetNRGBA(x, 0, c)
	}
	return img
}

func gray16(a, b uint16) *image.Gray16 {
	img := image.NewGray16(image.Rect(0, 0, 2, 1))
	img.SetGray16(0, 0, color.Gray16{Y: a})
	img.SetGray16(1, 0, color.Gray16{Y: b})
	return img
}

func TestReadDepth(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "d16.png"), gray16(65535, 0))
	g8 := image.NewGray(image.Rect(0, 0, 2, 1))
	g8.SetGray(0, 0, color.Gray{Y: 1})
	writePNG(t, filepath.Join(dir, "d8.png"), g8)

	d, err := ReadDepth(filepath.Join(dir, "d16.png"), 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if d.M[0] != 2 || !math.IsInf(d.M[1], 1) {
		t.Errorf("16-bit: white is near, 0 is no geometry; got %v", d.M)
	}
	d, err = ReadDepth(filepath.Join(dir, "d8.png"), 2, 10)
	if err != nil || d.M[0] != 10 || !math.IsInf(d.M[1], 1) {
		t.Errorf("8-bit: 1 is far; got %v, %v", d, err)
	}
	writePNG(t, filepath.Join(dir, "rgb.png"), solid(color.NRGBA{A: 255}))
	if _, err := ReadDepth(filepath.Join(dir, "rgb.png"), 0, 1); err == nil || !strings.Contains(err.Error(), "grayscale") {
		t.Errorf("a colour PNG as depth: %v", err)
	}
}

func rgba64(img *image.NRGBA) *image.RGBA64 {
	out := image.NewRGBA64(img.Bounds())
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			out.Set(x, y, img.NRGBAAt(x, y))
		}
	}
	return out
}

func depthOf(near, far float64, a, b uint16) *Depth {
	d := &Depth{W: 2, H: 1, M: make([]float64, 2)}
	for i, v := range []uint16{a, b} {
		if v == 0 {
			d.M[i] = math.Inf(1)
		} else {
			d.M[i] = far - float64(v-1)/65534*(far-near)
		}
	}
	return d
}

func TestComposite(t *testing.T) {
	base := rgba64(solid(color.NRGBA{200, 200, 200, 255}))
	// Pixel 0: base at depth 5 (v=32768 of 1..10 is about 5.5). Pixel 1: no geometry.
	bd := depthOf(1, 10, 32768, 0)
	front := Layer{rgba64(solid(color.NRGBA{100, 0, 0, 255})), depthOf(1, 10, 65535, 65535), 0.5, 1}
	out, err := Composite(base, bd, []Layer{front}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := out.NRGBAAt(0, 0); c != (color.NRGBA{150, 100, 100, 255}) {
		t.Errorf("a layer in front lands at its alpha: %v", c)
	}
	if c := out.NRGBAAt(1, 0); c != (color.NRGBA{150, 100, 100, 255}) {
		t.Errorf("over no base geometry the layer still lands: %v", c)
	}

	behind := Layer{rgba64(solid(color.NRGBA{100, 0, 0, 255})), depthOf(1, 10, 100, 0), 0.5, 1}
	out, _ = Composite(base, bd, []Layer{behind}, nil)
	if c := out.NRGBAAt(0, 0); c != (color.NRGBA{200, 200, 200, 255}) {
		t.Errorf("a layer behind the base must not show: %v", c)
	}
	if c := out.NRGBAAt(1, 0); c != (color.NRGBA{200, 200, 200, 255}) {
		t.Errorf("a layer with no geometry must not show: %v", c)
	}

	two := front
	two.Layers = 2
	out, _ = Composite(base, bd, []Layer{two}, nil)
	if c := out.NRGBAAt(0, 0); c != (color.NRGBA{125, 50, 50, 255}) {
		t.Errorf("two faces at 0.5 are 0.75: %v", c)
	}
}

func TestCompositeOrderIsFarToNear(t *testing.T) {
	base := rgba64(solid(color.NRGBA{0, 0, 0, 255}))
	bd := depthOf(1, 10, 1, 1)
	red := Layer{rgba64(solid(color.NRGBA{255, 0, 0, 255})), depthOf(1, 10, 20000, 20000), 0.5, 1}
	blue := Layer{rgba64(solid(color.NRGBA{0, 0, 255, 255})), depthOf(1, 10, 40000, 40000), 0.5, 1}
	want := color.NRGBA{64, 0, 128, 255} // blue is nearer, so on top
	for _, ls := range [][]Layer{{red, blue}, {blue, red}} {
		out, err := Composite(base, bd, ls, nil)
		if err != nil {
			t.Fatal(err)
		}
		if c := out.NRGBAAt(0, 0); c != want {
			t.Errorf("got %v, want %v whatever the argument order", c, want)
		}
	}
}

func TestCompositeTransparentBase(t *testing.T) {
	base := rgba64(solid(color.NRGBA{}))
	bd := depthOf(1, 10, 0, 0)
	l := Layer{rgba64(solid(color.NRGBA{100, 50, 0, 255})), depthOf(1, 10, 5, 0), 0.5, 1}
	out, _ := Composite(base, bd, []Layer{l}, nil)
	if c := out.NRGBAAt(0, 0); c != (color.NRGBA{100, 50, 0, 128}) {
		t.Errorf("a layer on a transparent base keeps its colour at its alpha: %v", c)
	}
	if c := out.NRGBAAt(1, 0); c.A != 0 {
		t.Errorf("no geometry anywhere stays transparent: %v", c)
	}
}

func TestCompositeLines(t *testing.T) {
	grey := color.NRGBA{200, 200, 200, 255}
	base := rgba64(solid(grey))
	// pixel 0: base geometry, a layer in front; pixel 1: base geometry, no layer
	bd := depthOf(1, 10, 100, 100)
	l := Layer{rgba64(solid(color.NRGBA{100, 100, 100, 255})), depthOf(1, 10, 60000, 0), 0.5, 1}
	lines := rgba64(solid(color.NRGBA{0, 0, 0, 255}))
	out, err := Composite(base, bd, []Layer{l}, lines)
	if err != nil {
		t.Fatal(err)
	}
	if c := out.NRGBAAt(0, 0); c != (color.NRGBA{50, 50, 50, 255}) {
		t.Errorf("a line under a layer lies on the base, dimmed by the layer in front: %v", c)
	}
	if c := out.NRGBAAt(1, 0); c != grey {
		t.Errorf("where no layer lands the line is left to the caller: %v", c)
	}

	// over no base geometry, the line lies on the farthest layer, under the nearer one
	clear := rgba64(solid(color.NRGBA{}))
	far := Layer{rgba64(solid(color.NRGBA{200, 0, 0, 255})), depthOf(1, 10, 100, 0), 0.5, 1}
	near := Layer{rgba64(solid(color.NRGBA{0, 0, 200, 255})), depthOf(1, 10, 60000, 0), 0.5, 1}
	out, _ = Composite(clear, depthOf(1, 10, 0, 0), []Layer{near, far}, lines)
	if c := out.NRGBAAt(0, 0); c != (color.NRGBA{0, 0, 100, 255}) {
		t.Errorf("a line on the far layer, the near one over it: %v", c)
	}
	if _, err := Composite(base, bd, nil, rgba64(image.NewNRGBA(image.Rect(0, 0, 3, 1)))); err == nil {
		t.Error("lines of another size were accepted")
	}
}

func TestDropInk(t *testing.T) {
	ink := color.NRGBA{40, 44, 52, 255}
	surface := color.NRGBA{120, 160, 200, 255}
	other := color.NRGBA{90, 90, 90, 255}
	img := image.NewNRGBA(image.Rect(0, 0, 5, 1))
	for x, c := range []color.NRGBA{surface, ink, ink, other, ink} {
		img.SetNRGBA(x, 0, c)
	}
	d := &Depth{W: 5, H: 1, M: []float64{2, 2, 2, 2, math.Inf(1)}}
	out := DropInk(rgba64(img), d, ink)
	at := func(x int) color.NRGBA { return color.NRGBAModel.Convert(out.At(x, 0)).(color.NRGBA) }
	if at(1) != surface {
		t.Errorf("ink on a surface takes its nearest surface pixel's colour: %v", at(1))
	}
	if at(2) != other {
		t.Errorf("ink takes the colour of the surface pixel nearest to it: %v", at(2))
	}
	if at(0) != surface || at(3) != other {
		t.Errorf("surface pixels keep their colour: %v %v", at(0), at(3))
	}
	if at(4) != ink {
		t.Errorf("ink with no surface under it is left for the depth test to drop: %v", at(4))
	}
}

// A line on the rim of a near face, over a far wall, with a layer between them:
// the layer lands on the wall and leaves the line as it is.
func TestInkDepth(t *testing.T) {
	ink := color.NRGBA{40, 44, 52, 255}
	face, wall := color.NRGBA{200, 200, 200, 255}, color.NRGBA{90, 90, 90, 255}
	img := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	for x, c := range []color.NRGBA{face, ink, wall, wall} {
		img.SetNRGBA(x, 0, c)
	}
	base := rgba64(img)
	d := &Depth{W: 4, H: 1, M: []float64{2, 9, 9, 9}}
	yellow := image.NewNRGBA(img.Bounds())
	for x := range 4 {
		yellow.SetNRGBA(x, 0, color.NRGBA{240, 190, 60, 255})
	}
	layer := Layer{rgba64(yellow), &Depth{W: 4, H: 1, M: []float64{5, 5, 5, 5}}, 0.5, 1}
	fixed := InkDepth(base, d, ink)
	if fixed.M[1] != 2 || fixed.M[2] != 9 || d.M[1] != 9 {
		t.Errorf("only the ink moves, to the face it edges, in a copy: %v from %v", fixed.M, d.M)
	}
	out, err := Composite(base, fixed, []Layer{layer}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.NRGBAAt(1, 0) != ink || out.NRGBAAt(0, 0) != face {
		t.Errorf("a layer behind the face landed on its rim: %v %v", out.NRGBAAt(0, 0), out.NRGBAAt(1, 0))
	}
	if out.NRGBAAt(2, 0) == wall {
		t.Error("the layer no longer lands on the wall behind it")
	}
}

func TestCompositeSizeMismatch(t *testing.T) {
	base := rgba64(solid(color.NRGBA{A: 255}))
	if _, err := Composite(base, &Depth{W: 3, H: 1, M: make([]float64, 3)}, nil, nil); err == nil {
		t.Error("a base depth of another size was accepted")
	}
}

func TestParseLayer(t *testing.T) {
	img, d, near, far, a, n, err := parseLayer("a.png:b.png:1.5:9:0.4:2")
	if err != nil || img != "a.png" || d != "b.png" || near != 1.5 || far != 9 || a != 0.4 || n != 2 {
		t.Errorf("full spec: %v %v %v %v %v %v %v", img, d, near, far, a, n, err)
	}
	if _, _, _, _, _, n, err := parseLayer("a.png:b.png:1:9:0.4"); err != nil || n != 1 {
		t.Errorf("layers default to 1: %d %v", n, err)
	}
	for _, bad := range []string{"a.png", "a:b:1:2", "a:b:x:2:0.5", "a:b:1:2:1.5", "a:b:1:2:0.5:0", "a:b:1:2:0.5:1.5", "a:b:1:NaN:0.5"} {
		if _, _, _, _, _, _, err := parseLayer(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestMain(t *testing.T) {
	dir := t.TempDir()
	p := func(n string) string { return filepath.Join(dir, n) }
	writePNG(t, p("base.png"), solid(color.NRGBA{200, 200, 200, 255}))
	writePNG(t, p("bd.png"), gray16(32768, 0))
	writePNG(t, p("l.png"), solid(color.NRGBA{100, 0, 0, 255}))
	writePNG(t, p("ld.png"), gray16(65535, 65535))

	var o, e bytes.Buffer
	code := Main(context.Background(), []string{"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-near", "1", "--base-far", "10",
		"--layer", p("l.png") + ":" + p("ld.png") + ":1:10:0.5", "--out", p("out.png")}, &o, &e)
	if code != 0 {
		t.Fatalf("code %d: %s", code, e.String())
	}
	got, err := raster.Load(p("out.png"))
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := got.At(0, 0).RGBA(); r>>8 != 150 {
		t.Errorf("red %d, want 150", r>>8)
	}

	writePNG(t, p("ink.png"), solid(color.NRGBA{40, 44, 52, 255}))
	writePNG(t, p("inkd.png"), gray16(65535, 0))
	code = Main(context.Background(), []string{"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-near", "1", "--base-far", "10",
		"--layer", p("ink.png") + ":" + p("inkd.png") + ":1:10:0.5", "--ink", "282c34", "--out", p("ink-out.png")}, &o, &e)
	if code != 0 {
		t.Fatalf("--ink: code %d: %s", code, e.String())
	}
	if got, _ := raster.Load(p("ink-out.png")); got != nil {
		if r, _, _, _ := got.At(0, 0).RGBA(); r>>8 != 120 {
			t.Errorf("ink with no surface beside it keeps its colour: red %d, want 120", r>>8)
		}
		if r, _, _, _ := got.At(1, 0).RGBA(); r>>8 != 200 {
			t.Errorf("ink with no surface under it is dropped: red %d, want 200", r>>8)
		}
	}

	code = Main(context.Background(), []string{"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-near", "1", "--base-far", "10",
		"--layer", p("l.png") + ":" + p("ld.png") + ":1:10:0.5", "--layer-gain", "1.2", "--out", p("gain-out.png")}, &o, &e)
	if code != 0 {
		t.Fatalf("--layer-gain: code %d: %s", code, e.String())
	}
	if got, _ := raster.Load(p("gain-out.png")); got != nil {
		if r, _, _, _ := got.At(0, 0).RGBA(); r>>8 != 160 {
			t.Errorf("the layer's 100 gained to 120, at 0.5 over 200: red %d, want 160", r>>8)
		}
	}

	for name, args := range map[string][]string{
		"bad gain":     {"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-near", "1", "--base-far", "10", "--layer-gain", "0", "--out", p("x.png")},
		"bad ink":      {"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-near", "1", "--base-far", "10", "--ink", "#282c34", "--out", p("x.png")},
		"no out":       {"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-near", "1", "--base-far", "10"},
		"no base-near": {"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-far", "10", "--out", p("x.png")},
		"inverted":     {"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-near", "10", "--base-far", "1", "--out", p("x.png")},
		"bad layer":    {"--base", p("base.png"), "--base-depth", p("bd.png"), "--base-near", "1", "--base-far", "10", "--layer", "nope", "--out", p("x.png")},
	} {
		if code := Main(context.Background(), args, &o, &e); code != 2 {
			t.Errorf("%s: code %d, want 2", name, code)
		}
	}
	if code := Main(context.Background(), []string{"--base", p("missing.png"), "--base-depth", p("bd.png"), "--base-near", "1", "--base-far", "10", "--out", p("x.png")}, &o, &e); code != 1 {
		t.Errorf("missing base: code %d, want 1", code)
	}
	if _, err := os.Stat(p("x.png")); err == nil {
		t.Error("a refused run wrote its output")
	}
}
