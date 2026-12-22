// Package blend composites translucent render layers over an opaque render
// with a per-pixel depth test. Hew's rasterizer draws every material opaque,
// so a translucent part is rendered on its own, transparent and with its
// depth, and laid over the opaque pass here.
//
// Depth PNGs are grayscale, near white and no geometry 0: the stored value v
// of max (255 for 8-bit, 65535 for 16-bit) is the distance
// far - (v-1)/(max-1)*(far-near).
package blend

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/png" // depth passes decode through image.Decode
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/lockyc/plate/internal/cli"
	"github.com/lockyc/plate/internal/gain"
	"github.com/lockyc/plate/internal/raster"
)

const usage = "blend --base base.png --base-depth depth.png --base-near N --base-far F [--layer layer.png:depth.png:near:far:alpha[:layers]]... [--ink RRGGBB] [--layer-gain F] [--lines lines.png] --out out.png"

// depthTolerance is how much farther than the base a layer may sit and still
// count as in front of it, in metres: both passes quantise depth, so a
// surface they share differs by a step.
const depthTolerance = 1e-3

// Depth is a decoded depth pass: metres per pixel, +Inf where nothing was drawn.
type Depth struct {
	W, H int
	M    []float64
}

// ReadDepth decodes a grayscale depth PNG whose values span near..far.
func ReadDepth(path string, near, far float64) (*Depth, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	b := img.Bounds()
	d := &Depth{W: b.Dx(), H: b.Dy(), M: make([]float64, b.Dx()*b.Dy())}
	var max float64
	var val func(x, y int) float64
	switch g := img.(type) {
	case *image.Gray:
		max, val = 255, func(x, y int) float64 { return float64(g.GrayAt(x, y).Y) }
	case *image.Gray16:
		max, val = 65535, func(x, y int) float64 { return float64(g.Gray16At(x, y).Y) }
	default:
		return nil, fmt.Errorf("%s: a depth pass is a grayscale PNG, 8 or 16 bit", path)
	}
	for y := range d.H {
		for x := range d.W {
			v := val(b.Min.X+x, b.Min.Y+y)
			if v == 0 {
				d.M[y*d.W+x] = math.Inf(1)
				continue
			}
			d.M[y*d.W+x] = far - (v-1)/(max-1)*(far-near)
		}
	}
	return d, nil
}

// Layer is a translucent pass: its colour, its depth and how opaque it is.
type Layer struct {
	Img    *image.RGBA64
	Depth  *Depth
	Alpha  float64 // one face's opacity, 0..1
	Layers int     // faces a ray crosses: a closed solid has two
}

// Opacity is what a pixel of the layer contributes at full coverage:
// 1-(1-Alpha)^Layers.
func (l Layer) Opacity() float64 { return 1 - math.Pow(1-l.Alpha, float64(l.Layers)) }

// Composite lays the layers over base, farthest first at each pixel. A layer
// pixel lands only where it has colour and geometry and is no farther than
// the base's depth; translucent layers do not hide one another. Base pixels
// keep their own alpha, so a transparent base stays transparent where no
// layer lands.
//
// lines, when not nil, are edges seen through the layers: where a layer
// lands, a line pixel is laid on the farthest surface there (the base, or
// the farthest layer over no base geometry), under every nearer layer, so a
// translucent face dims what it is in front of, lines included. Where no
// layer lands the lines are left out: the caller draws its visible edges.
func Composite(base *image.RGBA64, baseDepth *Depth, layers []Layer, lines *image.RGBA64) (*image.NRGBA, error) {
	b := base.Bounds()
	w, h := b.Dx(), b.Dy()
	if baseDepth.W != w || baseDepth.H != h {
		return nil, fmt.Errorf("base depth is %dx%d, base is %dx%d", baseDepth.W, baseDepth.H, w, h)
	}
	if lines != nil && (lines.Bounds().Dx() != w || lines.Bounds().Dy() != h) {
		return nil, fmt.Errorf("the lines are not %dx%d like the base", w, h)
	}
	for i, l := range layers {
		lb := l.Img.Bounds()
		if lb.Dx() != w || lb.Dy() != h || l.Depth.W != w || l.Depth.H != h {
			return nil, fmt.Errorf("layer %d is not %dx%d like the base", i+1, w, h)
		}
	}
	out := image.NewNRGBA(b)
	type hit struct {
		depth float64
		c     [3]float64
		a     float64
	}
	var hits []hit
	for y := range h {
		for x := range w {
			i := y*w + x
			bc := color.NRGBAModel.Convert(base.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			hits = hits[:0]
			for _, l := range layers {
				d := l.Depth.M[i]
				if math.IsInf(d, 1) || d > baseDepth.M[i]+depthTolerance {
					continue
				}
				lc := color.NRGBAModel.Convert(l.Img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				a := float64(lc.A) / 255 * l.Opacity()
				if a == 0 {
					continue
				}
				hits = append(hits, hit{d, [3]float64{float64(lc.R), float64(lc.G), float64(lc.B)}, a})
			}
			sort.SliceStable(hits, func(p, q int) bool { return hits[p].depth > hits[q].depth })
			c := [3]float64{float64(bc.R), float64(bc.G), float64(bc.B)}
			A := float64(bc.A) / 255
			over := func(tc [3]float64, ta float64) {
				na := ta + A*(1-ta)
				if na == 0 {
					return
				}
				for k := range c {
					c[k] = (ta*tc[k] + A*(1-ta)*c[k]) / na
				}
				A = na
			}
			line := func() {
				if lines == nil {
					return
				}
				lc := color.NRGBAModel.Convert(lines.At(lines.Bounds().Min.X+x, lines.Bounds().Min.Y+y)).(color.NRGBA)
				over([3]float64{float64(lc.R), float64(lc.G), float64(lc.B)}, float64(lc.A)/255)
			}
			onBase := len(hits) > 0 && !math.IsInf(baseDepth.M[i], 1)
			if onBase {
				line()
			}
			for k, t := range hits {
				over(t.c, t.a)
				if k == 0 && !onBase {
					line()
				}
			}
			out.SetNRGBA(b.Min.X+x, b.Min.Y+y, color.NRGBA{
				R: uint8(math.Round(c[0])), G: uint8(math.Round(c[1])), B: uint8(math.Round(c[2])), A: uint8(math.Round(A * 255))})
		}
	}
	return out, nil
}

// inkReach is how far, in px, DropInk looks for a surface pixel: a renderer's
// lines are a px or two wide, and two lines a px apart leave the middle one
// two px from either face.
const inkReach = 3

// DropInk returns img with its line ink taken out: a pixel of exactly ink
// that d marks as surface takes the colour of the nearest surface pixel that
// is not ink, within inkReach px. A layer's colour then is its surfaces'
// alone, so the lines a renderer drew over them (an imported mesh's facet
// edges among them) don't land at the layer's alpha. Ink with no surface
// under it is left as it is; Composite's depth test drops it.
func DropInk(img *image.RGBA64, d *Depth, ink color.NRGBA) *image.RGBA64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	at := func(x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
	}
	surface := func(x, y int) bool {
		return x >= 0 && y >= 0 && x < w && y < h && !math.IsInf(d.M[y*w+x], 1) && at(x, y) != ink
	}
	out := image.NewRGBA64(b)
	for y := range h {
		for x := range w {
			c := at(x, y)
			if c == ink && !math.IsInf(d.M[y*w+x], 1) {
				best := inkReach*inkReach + 1
				for dy := -inkReach; dy <= inkReach; dy++ {
					for dx := -inkReach; dx <= inkReach; dx++ {
						if r := dx*dx + dy*dy; r < best && surface(x+dx, y+dy) {
							best, c = r, at(x+dx, y+dy)
						}
					}
				}
			}
			out.Set(b.Min.X+x, b.Min.Y+y, c)
		}
	}
	return out
}

// InkDepth returns d with each pixel of exactly ink as near as the nearest
// surface touching it. A renderer's depth pass holds its faces alone, so a
// line on a face's rim, a pixel past the face, has the depth of what is
// behind: a layer between the two would land on a line that is in front of it.
func InkDepth(img *image.RGBA64, d *Depth, ink color.NRGBA) *Depth {
	b := img.Bounds()
	out := &Depth{W: d.W, H: d.H, M: append([]float64(nil), d.M...)}
	for y := range d.H {
		for x := range d.W {
			if color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA) != ink {
				continue
			}
			for ny := max(0, y-1); ny <= min(d.H-1, y+1); ny++ {
				for nx := max(0, x-1); nx <= min(d.W-1, x+1); nx++ {
					out.M[y*d.W+x] = min(out.M[y*d.W+x], d.M[ny*d.W+nx])
				}
			}
		}
	}
	return out
}

// parseLayer reads path.png:depth.png:near:far:alpha[:layers]. Paths hold no
// colon.
func parseLayer(spec string) (img, depth string, near, far, alpha float64, layers int, err error) {
	p := strings.Split(spec, ":")
	if len(p) != 5 && len(p) != 6 {
		err = fmt.Errorf("want layer.png:depth.png:near:far:alpha[:layers]")
		return
	}
	img, depth, layers = p[0], p[1], 1
	for i, n := range []*float64{&near, &far, &alpha} {
		v, perr := strconv.ParseFloat(p[2+i], 64)
		if perr != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			err = fmt.Errorf("%q is not a number", p[2+i])
			return
		}
		*n = v
	}
	if len(p) == 6 {
		n, perr := strconv.Atoi(p[5])
		if perr != nil || n < 1 {
			err = fmt.Errorf("layers %q: want a whole number of at least 1", p[5])
			return
		}
		layers = n
	}
	if alpha < 0 || alpha > 1 {
		err = fmt.Errorf("alpha %v: want 0..1", alpha)
	}
	return
}

func toRGBA64(img image.Image) *image.RGBA64 {
	out := image.NewRGBA64(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// Main runs `plate blend`.
func Main(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.Flags("blend", usage, stderr)
	base := fs.String("base", "", "the opaque render, PNG (required)")
	baseDepth := fs.String("base-depth", "", "the base's depth pass, grayscale PNG (required)")
	baseNear := cli.Float(fs, "base-near", 0, "depth_near of the base's depth pass, metres (required)")
	baseFar := cli.Float(fs, "base-far", 0, "depth_far of the base's depth pass, metres (required)")
	var specs cli.Multi
	fs.Var(&specs, "layer", "a translucent pass, laid over far to near: layer.png:depth.png:near:far:alpha[:layers]; alpha is one face's, applied `layers` times (default 1; a closed solid has 2)")
	inkHex := fs.String("ink", "", "the colour the renderer draws its lines in, RRGGBB: taken out of every layer, so a layer lands as its surfaces alone, and in the base as near as the surface it edges")
	layerGain := cli.Float(fs, "layer-gain", 1, "a factor every layer's colour is multiplied by, clamped at 255, after --ink: a renderer's lighting made brighter after shading")
	linesPath := fs.String("lines", "", "a PNG of edges seen through the layers, the base's size: laid on the farthest surface under the layers, only where a layer lands")
	out := fs.String("out", "", "the PNG to write (required)")
	_, code, ok := cli.Parse(fs, args, 0)
	if !ok {
		return code
	}
	usageErr := func(format string, a ...any) int { return cli.Usage(stderr, "blend", format, a...) }
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	for _, n := range []string{"base", "base-depth", "base-near", "base-far", "out"} {
		if !set[n] {
			return usageErr("--%s is required", n)
		}
	}
	if *baseNear >= *baseFar {
		return usageErr("--base-near %v is not nearer than --base-far %v", *baseNear, *baseFar)
	}
	if *layerGain <= 0 {
		return usageErr("--layer-gain %v: want a factor above 0", *layerGain)
	}
	var ink *color.NRGBA
	if *inkHex != "" {
		v, err := strconv.ParseUint(*inkHex, 16, 32)
		if err != nil || len(*inkHex) != 6 {
			return usageErr("--ink %q: want RRGGBB", *inkHex)
		}
		ink = &color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
	}
	img, err := raster.Load(*base)
	if err != nil {
		return cli.Fail(stderr, "blend", err)
	}
	bd, err := ReadDepth(*baseDepth, *baseNear, *baseFar)
	if err != nil {
		return cli.Fail(stderr, "blend", err)
	}
	if ink != nil && bd.W == img.Bounds().Dx() && bd.H == img.Bounds().Dy() {
		bd = InkDepth(img, bd, *ink)
	}
	var layers []Layer
	for _, s := range specs {
		lp, dp, near, far, alpha, n, err := parseLayer(s)
		if err != nil {
			return usageErr("--layer %q: %v", s, err)
		}
		if near >= far {
			return usageErr("--layer %q: near %v is not nearer than far %v", s, near, far)
		}
		li, err := raster.Load(lp)
		if err != nil {
			return cli.Fail(stderr, "blend", err)
		}
		ld, err := ReadDepth(dp, near, far)
		if err != nil {
			return cli.Fail(stderr, "blend", err)
		}
		if ink != nil {
			li = DropInk(li, ld, *ink)
		}
		if *layerGain != 1 {
			li = toRGBA64(gain.Scale(li, nil, *layerGain, 0))
		}
		layers = append(layers, Layer{li, ld, alpha, n})
	}
	var lines *image.RGBA64
	if *linesPath != "" {
		if lines, err = raster.Load(*linesPath); err != nil {
			return cli.Fail(stderr, "blend", err)
		}
	}
	res, err := Composite(img, bd, layers, lines)
	if err != nil {
		return cli.Fail(stderr, "blend", err)
	}
	if err := raster.SavePNG(*out, res); err != nil {
		return cli.Fail(stderr, "blend", err)
	}
	fmt.Fprintf(stdout, "wrote %s (%dx%d, %d layers)\n", *out, bd.W, bd.H, len(layers))
	return 0
}
