// Package gain scales a render's colours by a factor, where a mask selects:
// for a renderer whose lighting is darker than the one it stands in for by a
// constant factor, applied to the shaded pixels so a bright surface still
// gets brighter, and only where the mask says the factor belongs.
package gain

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"

	"github.com/lockyc/plate/internal/cli"
	"github.com/lockyc/plate/internal/raster"
)

const usage = "gain --by F [--mask mask.png [--mask-min M]] --out out.png in.png"

// DefaultMaskMin is the luminance, 0..1, from which a mask pixel selects: a
// white surface shaded as dark as a quarter still counts, while black and a
// renderer's dark line ink don't.
const DefaultMaskMin = 0.25

// Scale returns img with each opaque pixel's colour multiplied by by and
// clamped at 255, where mask is nil or its pixel is opaque and at least min
// in luminance. Alpha is kept.
func Scale(img, mask *image.RGBA64, by, min float64) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A > 0 && selects(mask, x-b.Min.X, y-b.Min.Y, min) {
				c.R, c.G, c.B = scale(c.R, by), scale(c.G, by), scale(c.B, by)
			}
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

func selects(mask *image.RGBA64, x, y int, min float64) bool {
	if mask == nil {
		return true
	}
	m := color.NRGBAModel.Convert(mask.At(mask.Bounds().Min.X+x, mask.Bounds().Min.Y+y)).(color.NRGBA)
	lum := (0.2126*float64(m.R) + 0.7152*float64(m.G) + 0.0722*float64(m.B)) / 255
	return m.A > 0 && lum >= min
}

func scale(v uint8, by float64) uint8 {
	return uint8(math.Min(255, math.Round(float64(v)*by)))
}

// Main runs `plate gain`.
func Main(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.Flags("gain", usage, stderr)
	by := cli.Float(fs, "by", 0, "the factor each selected pixel's colour is multiplied by, clamped at 255 (required)")
	maskPath := fs.String("mask", "", "a PNG the size of the input: a pixel is scaled where the mask's is opaque and at least --mask-min in luminance; without one every pixel is")
	min := cli.Float(fs, "mask-min", DefaultMaskMin, "the mask luminance, 0..1, from which a pixel is scaled")
	out := fs.String("out", "", "the PNG to write (required)")
	rest, code, ok := cli.Parse(fs, args, -1)
	if !ok {
		return code
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	usageErr := func(format string, a ...any) int { return cli.Usage(stderr, "gain", format, a...) }
	switch {
	case !set["by"] || *by <= 0:
		return usageErr("--by: want a factor above 0")
	case *out == "":
		return usageErr("--out is required")
	case len(rest) != 1:
		return usageErr("want one input PNG")
	case *min < 0 || *min > 1:
		return usageErr("--mask-min %v: want 0..1", *min)
	}
	img, err := raster.Load(rest[0])
	if err != nil {
		return cli.Fail(stderr, "gain", err)
	}
	var mask *image.RGBA64
	if *maskPath != "" {
		if mask, err = raster.Load(*maskPath); err != nil {
			return cli.Fail(stderr, "gain", err)
		}
		if mask.Bounds().Size() != img.Bounds().Size() {
			return cli.Fail(stderr, "gain", fmt.Errorf("the mask is %v, the input %v", mask.Bounds().Size(), img.Bounds().Size()))
		}
	}
	if err := raster.SavePNG(*out, Scale(img, mask, *by, *min)); err != nil {
		return cli.Fail(stderr, "gain", err)
	}
	fmt.Fprintf(stdout, "wrote %s\n", *out)
	return 0
}
