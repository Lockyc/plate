package gain

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/lockyc/plate/internal/raster"
)

func row(cs ...color.NRGBA) *image.RGBA64 {
	img := image.NewRGBA64(image.Rect(0, 0, len(cs), 1))
	for x, c := range cs {
		img.Set(x, 0, c)
	}
	return img
}

func at(img image.Image, x int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, 0)).(color.NRGBA)
}

func TestScale(t *testing.T) {
	in := row(color.NRGBA{200, 100, 10, 255}, color.NRGBA{200, 100, 10, 255}, color.NRGBA{200, 100, 10, 255}, color.NRGBA{9, 9, 9, 0})
	mask := row(color.NRGBA{255, 255, 255, 255}, color.NRGBA{90, 90, 90, 255}, color.NRGBA{40, 44, 52, 255}, color.NRGBA{255, 255, 255, 255})
	out := Scale(in, mask, 1.2, DefaultMaskMin)
	if c := at(out, 0); c != (color.NRGBA{240, 120, 12, 255}) {
		t.Errorf("a pixel the mask selects is scaled: %v", c)
	}
	if c := at(out, 1); c != (color.NRGBA{240, 120, 12, 255}) {
		t.Errorf("a dimly lit white in the mask still selects: %v", c)
	}
	if c := at(out, 2); c != (color.NRGBA{200, 100, 10, 255}) {
		t.Errorf("a dark mask pixel (black, or line ink) leaves the pixel alone: %v", c)
	}
	if c := at(out, 3); c.A != 0 {
		t.Errorf("a transparent pixel stays transparent: %v", c)
	}
	all := Scale(row(color.NRGBA{250, 100, 0, 255}), nil, 1.2, DefaultMaskMin)
	if c := at(all, 0); c != (color.NRGBA{255, 120, 0, 255}) {
		t.Errorf("with no mask every pixel is scaled, clamped at 255: %v", c)
	}
}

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

func TestMain(t *testing.T) {
	dir := t.TempDir()
	p := func(n string) string { return filepath.Join(dir, n) }
	writePNG(t, p("in.png"), row(color.NRGBA{100, 100, 100, 255}, color.NRGBA{100, 100, 100, 255}))
	writePNG(t, p("mask.png"), row(color.NRGBA{255, 255, 255, 255}, color.NRGBA{0, 0, 0, 255}))
	var o, e bytes.Buffer
	if code := Main(context.Background(), []string{"--by", "1.2", "--mask", p("mask.png"), "--out", p("out.png"), p("in.png")}, &o, &e); code != 0 {
		t.Fatalf("code %d: %s", code, e.String())
	}
	got, err := raster.Load(p("out.png"))
	if err != nil {
		t.Fatal(err)
	}
	if at(got, 0).R != 120 || at(got, 1).R != 100 {
		t.Errorf("got %v %v", at(got, 0), at(got, 1))
	}
	for name, args := range map[string][]string{
		"no by":    {"--out", p("x.png"), p("in.png")},
		"by zero":  {"--by", "0", "--out", p("x.png"), p("in.png")},
		"no out":   {"--by", "1.2", p("in.png")},
		"no input": {"--by", "1.2", "--out", p("x.png")},
		"bad min":  {"--by", "1.2", "--mask-min", "2", "--out", p("x.png"), p("in.png")},
	} {
		if code := Main(context.Background(), args, &o, &e); code != 2 {
			t.Errorf("%s: code %d, want 2", name, code)
		}
	}
	writePNG(t, p("small.png"), row(color.NRGBA{A: 255}))
	if code := Main(context.Background(), []string{"--by", "1.2", "--mask", p("small.png"), "--out", p("x.png"), p("in.png")}, &o, &e); code != 1 {
		t.Errorf("a mask of another size: code %d, want 1", code)
	}
}
