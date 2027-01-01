// Package adjust straightens a photo and sets its light and colour. The turn
// is one resample, cut to the largest box of the picture's own shape with
// nothing from outside the frame in it. Light and colour are one lookup
// table, worked out here (Tone) and run through ImageMagick, so every pixel
// is the source's own, moved or recoloured, and none is made up.
package adjust

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/lockyc/plate/internal/cli"
	"github.com/lockyc/plate/internal/engine"
	"github.com/lockyc/plate/internal/frame"
	"github.com/lockyc/plate/internal/icc"
)

const usage = "adjust [--rotate DEG] [--exposure STOPS] [--contrast N] [--highlights N] [--shadows N] [--warmth N] [--tint N] [--saturation N] <in> <out>\n\n" +
	"Straightens a photo and sets its light and colour, creating no pixels. Each N is -100 to 100, and 0 changes nothing.\n" +
	"A turn is cut to the largest box of the same shape inside it. Light and colour are written in sRGB.\n" +
	"The output's extension picks its format."

// Filter is the turn's resampling filter; quality/cases.toml's adjust-rotate
// case holds the measurement that chose it.
const Filter = "LanczosSharp"

const (
	maxRotate   = 15.0
	maxExposure = 5.0
	// hald is the table's level: a cube of hald² steps a side.
	hald = 8
)

// Tone is a photo's light and colour, zero for no change. Exposure is in
// stops; the rest run -100 to 100.
type Tone struct {
	Exposure, Contrast, Highlights, Shadows, Warmth, Tint, Saturation float64
}

func toLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func toSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

func luma(r, g, b float64) float64 { return 0.2126*r + 0.7152*g + 0.0722*b }

// shoulder brings light brightened past white back under it: as it is up to
// half of white, then eased so the brightest, most, lands on white. A plain
// gain would clip every step of a bright sky to the same white.
func shoulder(v, most float64) float64 {
	const from = 0.5
	if most <= 1 || v <= from {
		return v
	}
	k := 1/(1-from) - 1/(most-from)
	return from + (v-from)/(1+(v-from)*k)
}

// lift moves the dark end of v, 0..1, by up to amount (-1 to 1) of its
// reach, most at a quarter of the way up and nothing at either end. The
// reach down is the shorter, since a deeper one would turn the curve back.
func lift(v, amount float64) float64 {
	reach := 0.2
	if amount < 0 {
		reach = 0.1
	}
	return v + amount*reach*v*math.Pow(1-v, 3)/0.10546875
}

// curve is the highlights, shadows and contrast of one channel, 0..1. Each
// step rises throughout, so together they do.
func (t Tone) curve(v float64) float64 {
	v = lift(v, t.Shadows/100)
	v = 1 - lift(1-v, -t.Highlights/100)
	return v + t.Contrast/100*0.45*4*v*(1-v)*(v-0.5)
}

// At is the colour c, sRGB 0..1, under t.
func (t Tone) At(c [3]float64) [3]float64 {
	gain := [3]float64{math.Exp2(t.Warmth / 100 * 0.4), math.Exp2(-t.Tint / 100 * 0.3), math.Exp2(-t.Warmth / 100 * 0.4)}
	// The colour of the light moves and how light grey is stays.
	same := math.Exp2(t.Exposure) / luma(gain[0], gain[1], gain[2])
	most := math.Exp2(t.Exposure)
	var l [3]float64
	for i := range l {
		gain[i] *= same
		most = math.Max(most, gain[i])
	}
	for i := range l {
		l[i] = shoulder(toLinear(c[i])*gain[i], most)
	}
	y, s := luma(l[0], l[1], l[2]), 1+t.Saturation/100
	for i := range l {
		v := math.Min(1, math.Max(0, y+(l[i]-y)*s))
		l[i] = math.Min(1, math.Max(0, t.curve(toSRGB(v))))
	}
	return l
}

// Inscribed is the largest w×h-shaped box, in whole px, that stays inside a
// w×h picture turned deg degrees about its middle.
func Inscribed(w, h int, deg float64) (int, int) {
	a := math.Abs(deg) * math.Pi / 180
	fw, fh := float64(w), float64(h)
	s := 1 / (math.Cos(a) + math.Max(fw/fh, fh/fw)*math.Sin(a))
	// The filter reads a few px round each one it writes, and a side cut by an
	// odd number of px would sit half a px off the middle it was turned about.
	const margin = 4
	side := func(whole, other float64) int {
		n := int(whole*s - margin*math.Min(1, whole/other))
		return max(1, n-(int(whole)-n)%2)
	}
	return side(fw, fh), side(fh, fw)
}

// writeTable writes t as a 16-bit HALD CLUT at path.
func writeTable(path string, t Tone) error {
	const n, side = hald * hald, hald * hald * hald
	img := image.NewNRGBA64(image.Rect(0, 0, side, side))
	for i := 0; i < side*side; i++ {
		out := t.At([3]float64{float64(i%n) / (n - 1), float64(i/n%n) / (n - 1), float64(i/n/n) / (n - 1)})
		to := func(v float64) uint16 { return uint16(math.Round(v * 65535)) }
		img.SetNRGBA64(i%side, i/side, color.NRGBA64{R: to(out[0]), G: to(out[1]), B: to(out[2]), A: 65535})
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Main runs `plate adjust`.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.Flags("adjust", usage, stderr)
	var t Tone
	var deg float64
	settings := []struct {
		name string
		to   *float64
		most float64
		says string
	}{
		{"rotate", &deg, maxRotate, "turn clockwise by this many degrees, to straighten"},
		{"exposure", &t.Exposure, maxExposure, "brighten by this many stops of light"},
		{"contrast", &t.Contrast, 100, "push light and dark apart"},
		{"highlights", &t.Highlights, 100, "brighten the bright end; below 0 brings a bright sky down"},
		{"shadows", &t.Shadows, 100, "brighten the dark end"},
		{"warmth", &t.Warmth, 100, "towards orange; below 0 towards blue"},
		{"tint", &t.Tint, 100, "towards magenta; below 0 towards green"},
		{"saturation", &t.Saturation, 100, "strengthen colours; -100 is grey"},
	}
	values := make([]*float64, len(settings))
	for i, s := range settings {
		values[i] = cli.Float(fs, s.name, 0, s.says)
	}
	rest, code, ok := cli.Parse(fs, args, 2)
	if !ok {
		return code
	}
	for i, s := range settings {
		if math.Abs(*values[i]) > s.most {
			return cli.Usage(stderr, "adjust", "--%s runs from %g to %g", s.name, -s.most, s.most)
		}
		*s.to = *values[i]
	}
	if deg == 0 && t == (Tone{}) {
		return cli.Usage(stderr, "adjust", "nothing to adjust: give at least one setting")
	}
	w, h, err := run(ctx, rest[0], rest[1], deg, t)
	if err != nil {
		return cli.Fail(stderr, "adjust", err)
	}
	fmt.Fprintf(stdout, "wrote %s (%dx%d)\n", rest[1], w, h)
	return 0
}

func run(ctx context.Context, in, out string, deg float64, t Tone) (w, h int, err error) {
	if engine.SameFile(in, out) {
		return 0, 0, fmt.Errorf("%s is both an input and an output", in)
	}
	src, err := frame.Probe(ctx, in)
	if err != nil {
		return 0, 0, err
	}
	w, h = src.W, src.H
	args := frame.Oriented(in)
	if t != (Tone{}) {
		srgb, err := icc.SRGB()
		if err != nil {
			return 0, 0, err
		}
		args = frame.SRGBArgs(in, srgb)
	}
	if deg != 0 {
		w, h = Inscribed(src.W, src.H, deg)
		args = append(args, "-virtual-pixel", "edge", "-filter", Filter, "-distort", "SRT", fmt.Sprintf("%g", deg),
			// The filter overshoots past black and white, which the table has no entry for.
			"-clamp", "-gravity", "center", "-crop", fmt.Sprintf("%dx%d+0+0", w, h), "+repage", "+gravity")
	}
	if t != (Tone{}) {
		dir, err := os.MkdirTemp("", "plate-adjust-")
		if err != nil {
			return 0, 0, err
		}
		defer os.RemoveAll(dir)
		table := filepath.Join(dir, "tone.png")
		if err := writeTable(table, t); err != nil {
			return 0, 0, err
		}
		if src.Opaque {
			args = append(args, "-alpha", "off", table, "-hald-clut")
		} else {
			// -hald-clut returns an opaque picture, so the alpha is put back.
			args = append(args, "-write", "mpr:src", "-alpha", "off", table, "-hald-clut",
				"(", "mpr:src", "-alpha", "extract", ")", "-alpha", "off", "-compose", "CopyOpacity", "-composite")
		}
	}
	if ext := strings.ToLower(filepath.Ext(out)); ext == ".jpg" || ext == ".jpeg" {
		args = append(args, "-quality", "95")
	}
	args = append(args, out)
	_, err = engine.Run(ctx, engine.Cmd{Engine: "magick", Args: args, Inputs: []string{in}, Outputs: []string{out}})
	return w, h, err
}
