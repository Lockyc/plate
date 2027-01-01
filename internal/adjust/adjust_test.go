package adjust

import (
	"bytes"
	"context"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lockyc/plate/internal/enginetest"
)

const magickStub = `for a in "$@"; do last=$a; done
if [ "$last" = info: ]; then printf '%s sRGB\n' "${INFO:-True 400 300}"; exit 0; fi
printf x > "${last#*:}"`

func call(t *testing.T, args ...string) (int, string, [][]string) {
	t.Helper()
	log := enginetest.Stub(t, "magick", magickStub)
	var o, e bytes.Buffer
	code := Main(context.Background(), args, &o, &e)
	return code, e.String(), enginetest.Calls(t, log)
}

func linear(v float64) float64 { return toLinear(v) }

func TestNoToneIsTheSamePicture(t *testing.T) {
	for _, v := range []float64{0, 0.01, 0.2, 0.5, 0.8, 1} {
		got := Tone{}.At([3]float64{v, v / 2, 1 - v})
		for i, want := range []float64{v, v / 2, 1 - v} {
			if math.Abs(got[i]-want) > 1e-9 {
				t.Errorf("At(%v)[%d] = %v, want %v", v, i, got[i], want)
			}
		}
	}
}

func TestExposureIsStopsOfLinearLight(t *testing.T) {
	mid := toSRGB(0.18)
	if got := linear(Tone{Exposure: 1}.At([3]float64{mid, mid, mid})[0]); math.Abs(got-0.36) > 0.0036 {
		t.Errorf("one stop on mid grey = %v, want 0.36 within 1%%", got)
	}
	if got := linear(Tone{Exposure: -1}.At([3]float64{mid, mid, mid})[0]); math.Abs(got-0.09) > 0.0009 {
		t.Errorf("one stop down = %v, want 0.09 within 1%%", got)
	}
	// Brightening keeps the steps in a bright sky rather than clipping them all to white.
	a := Tone{Exposure: 1}.At([3]float64{0.85, 0.85, 0.85})[0]
	b := Tone{Exposure: 1}.At([3]float64{0.95, 0.95, 0.95})[0]
	if !(a < b && b < 1) {
		t.Errorf("a stop up puts 0.85 at %v and 0.95 at %v: want them apart and under white", a, b)
	}
}

func TestShadowsAndHighlightsMoveTheirOwnEnd(t *testing.T) {
	grey := func(tn Tone, v float64) float64 { return tn.At([3]float64{v, v, v})[0] }
	s := Tone{Shadows: 50}
	if d := grey(s, 0.2) - 0.2; d < 0.05 {
		t.Errorf("shadows 50 lifts 0.2 by %v, want at least 0.05", d)
	}
	if got := grey(s, 1); math.Abs(got-1) > 1e-9 {
		t.Errorf("shadows 50 moves white to %v", got)
	}
	if d := math.Abs(grey(s, 0.9) - 0.9); d > 0.01 {
		t.Errorf("shadows 50 moves 0.9 by %v", d)
	}
	h := Tone{Highlights: -50}
	if d := 0.8 - grey(h, 0.8); d < 0.05 {
		t.Errorf("highlights -50 brings 0.8 down by %v, want at least 0.05", d)
	}
	if d := math.Abs(grey(h, 0.1) - 0.1); d > 0.01 {
		t.Errorf("highlights -50 moves 0.1 by %v", d)
	}
}

// Tones never swap places, whatever the settings: a curve that turns back shows as bands.
func TestTonesKeepTheirOrder(t *testing.T) {
	for _, e := range []float64{-5, 0, 5} {
		for _, c := range []float64{-100, 0, 100} {
			for _, s := range []float64{-100, 0, 100} {
				for _, h := range []float64{-100, 0, 100} {
					tn := Tone{Exposure: e, Contrast: c, Shadows: s, Highlights: h}
					last := -1.0
					for i := 0; i <= 1000; i++ {
						v := float64(i) / 1000
						got := tn.At([3]float64{v, v, v})[0]
						if got < last-1e-9 || got < 0 || got > 1 {
							t.Fatalf("%+v at %v = %v after %v", tn, v, got, last)
						}
						last = got
					}
				}
			}
		}
	}
}

func TestColour(t *testing.T) {
	g := [3]float64{0.5, 0.5, 0.5}
	if w := (Tone{Warmth: 50}).At(g); !(w[0] > w[1] && w[1] > w[2]) {
		t.Errorf("warmth 50 on grey = %v, want red over green over blue", w)
	}
	if m := (Tone{Tint: 50}).At(g); !(m[0] > m[1] && m[2] > m[1]) {
		t.Errorf("tint 50 on grey = %v, want magenta", m)
	}
	lum := func(c [3]float64) float64 { return luma(linear(c[0]), linear(c[1]), linear(c[2])) }
	for _, tn := range []Tone{{Warmth: 80}, {Tint: -80}} {
		if math.Abs(lum(tn.At(g))-lum(g)) > 0.002 {
			t.Errorf("%+v changes how light grey is: %v to %v", tn, lum(g), lum(tn.At(g)))
		}
	}
	if c := (Tone{Saturation: -100}).At([3]float64{0.9, 0.3, 0.1}); math.Abs(c[0]-c[2]) > 1e-9 {
		t.Errorf("saturation -100 = %v, want grey", c)
	}
}

func TestInscribedStaysInsideTheTurnedPicture(t *testing.T) {
	for _, s := range [][2]int{{4000, 3000}, {3000, 4000}, {1000, 1000}, {4000, 900}} {
		for _, deg := range []float64{-15, -3, -0.2, 0.5, 7, 15} {
			w, h := Inscribed(s[0], s[1], deg)
			if (s[0]-w)%2 != 0 || (s[1]-h)%2 != 0 {
				t.Errorf("%v at %v: %dx%d is cut off centre by half a pixel", s, deg, w, h)
			}
			if d := float64(w) / float64(h) * float64(s[1]) / float64(s[0]); math.Abs(d-1) > 0.005 {
				t.Errorf("%v at %v: %dx%d is another shape", s, deg, w, h)
			}
			// Each corner, turned back, lies in the picture.
			a := deg * math.Pi / 180
			for _, c := range [][2]float64{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
				x, y := c[0]*float64(w)/2, c[1]*float64(h)/2
				bx, by := x*math.Cos(a)+y*math.Sin(a), -x*math.Sin(a)+y*math.Cos(a)
				if math.Abs(bx) > float64(s[0])/2 || math.Abs(by) > float64(s[1])/2 {
					t.Errorf("%v at %v: a corner of %dx%d is outside", s, deg, w, h)
				}
			}
		}
	}
}

func TestRotateTurnsThenCutsTheMiddle(t *testing.T) {
	out := filepath.Join(t.TempDir(), "o.jpg")
	code, stderr, calls := call(t, "--rotate", "-2", "in.jpg", out)
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	got := strings.Join(calls[len(calls)-1], " ")
	if !strings.Contains(got, "-auto-orient") || !strings.Contains(got, "-gravity center -crop") || !strings.Contains(got, "-clamp") || strings.Contains(got, "-hald-clut") {
		t.Errorf("call = %q", got)
	}
}

func TestRefusals(t *testing.T) {
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"in.jpg", "o.jpg"}, "nothing to adjust"},
		{[]string{"--rotate", "16", "in.jpg", "o.jpg"}, "--rotate"},
		{[]string{"--exposure", "6", "in.jpg", "o.jpg"}, "--exposure"},
		{[]string{"--shadows", "101", "in.jpg", "o.jpg"}, "--shadows"},
		{[]string{"--warmth", "-101", "in.jpg", "o.jpg"}, "--warmth"},
	} {
		if code, stderr, calls := call(t, c.args...); code != 2 || !strings.Contains(stderr, c.says) || len(calls) != 0 {
			t.Errorf("%q: code %d, stderr %q, %d calls", c.args, code, stderr, len(calls))
		}
	}
	p := filepath.Join(t.TempDir(), "a.jpg")
	if code, stderr, _ := call(t, "--rotate", "1", p, p); code != 1 || !strings.Contains(stderr, "both an input and an output") {
		t.Errorf("same file: code %d, %q", code, stderr)
	}
}

func TestToneRunsAsOneTableAndKeepsAlpha(t *testing.T) {
	t.Setenv("INFO", "False 400 300")
	out := filepath.Join(t.TempDir(), "o.png")
	code, stderr, calls := call(t, "--exposure", "0.3", "in.png", out)
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	last := calls[len(calls)-1]
	if !slices.Contains(last, "-hald-clut") || !slices.Contains(last, "CopyOpacity") {
		t.Errorf("call = %q", last)
	}
}
