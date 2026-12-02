package glyphs

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

func goFont(t *testing.T) *sfnt.Font {
	t.Helper()
	f, err := sfnt.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestOHasOneOuterAndOneHole(t *testing.T) {
	r, err := Layout(goFont(t), "O", 100, 0.1)
	if err != nil {
		t.Fatal(err)
	}
	shapes := r.Glyphs[0].Shapes
	if len(shapes) != 1 || len(shapes[0].Holes) != 1 {
		t.Fatalf("O: %d shapes, holes %v", len(shapes), shapes)
	}
	if area(shapes[0].Outer) <= 0 || area(shapes[0].Holes[0]) >= 0 {
		t.Errorf("outer must wind counter-clockwise and the hole clockwise: %v %v",
			area(shapes[0].Outer), area(shapes[0].Holes[0]))
	}
	if first, last := shapes[0].Outer[0], shapes[0].Outer[len(shapes[0].Outer)-1]; first == last {
		t.Error("a ring must not repeat its first point")
	}
}

func TestSeparateShapes(t *testing.T) {
	r, err := Layout(goFont(t), "i", 100, 0.1)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(r.Glyphs[0].Shapes); n != 2 {
		t.Errorf("i is a stem and a dot: %d shapes", n)
	}
	r, _ = Layout(goFont(t), "B", 100, 0.1)
	if s := r.Glyphs[0].Shapes; len(s) != 1 || len(s[0].Holes) != 2 {
		t.Errorf("B: one outer with two holes, got %+v", len(s))
	}
}

func TestKerningPullsAVCloser(t *testing.T) {
	f, err := Load("Arial")
	if err != nil {
		t.Skip("Arial is not installed")
	}
	av, err := Layout(f, "AV", 100, 0.1)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := Layout(f, "A", 100, 0.1)
	if av.Glyphs[1].X >= a.Advance-0.5 {
		t.Errorf("V sits at %.2f, A advances %.2f: no kerning applied", av.Glyphs[1].X, a.Advance)
	}
	if av.Glyphs[0].X != 0 {
		t.Errorf("first glyph at %v", av.Glyphs[0].X)
	}
}

func TestFontWithoutKernTableAdvancesPlainly(t *testing.T) {
	f := goFont(t)
	av, _ := Layout(f, "AV", 100, 0.1)
	a, _ := Layout(f, "A", 100, 0.1)
	if math.Abs(av.Glyphs[1].X-a.Advance) > 1e-9 {
		t.Errorf("V at %v, A advances %v", av.Glyphs[1].X, a.Advance)
	}
}

func TestSizeScalesEverything(t *testing.T) {
	f := goFont(t)
	a, _ := Layout(f, "AV", 50, 0.05)
	b, _ := Layout(f, "AV", 100, 0.1)
	if math.Abs(b.Advance-2*a.Advance) > 1e-9 || math.Abs(b.Ascent-2*a.Ascent) > 1e-9 || a.Ascent <= 0 || a.Descent <= 0 {
		t.Errorf("advance %v vs %v, ascent %v vs %v, descent %v", a.Advance, b.Advance, a.Ascent, b.Ascent, a.Descent)
	}
}

func TestSpaceAdvancesWithoutShapes(t *testing.T) {
	r, err := Layout(goFont(t), "I I", 100, 0.1)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Glyphs[1].Shapes) != 0 || r.Glyphs[2].X <= r.Glyphs[1].X {
		t.Errorf("space: %+v", r.Glyphs[1])
	}
}

func TestRefusals(t *testing.T) {
	f := goFont(t)
	if _, err := Layout(f, "a\nb", 100, 0.1); err == nil || !strings.Contains(err.Error(), "one line") {
		t.Errorf("newline: %v", err)
	}
	if _, err := Layout(f, "\U0001F600", 100, 0.1); err == nil || !strings.Contains(err.Error(), "no glyph") {
		t.Errorf("missing glyph: %v", err)
	}
	if _, err := Layout(f, "a", 0, 0.1); err == nil {
		t.Error("zero size")
	}
}

// dist is the distance from p to segment a-b.
func dist(p, a, b Point) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := 0.0
	if l := dx*dx + dy*dy; l > 0 {
		t = math.Max(0, math.Min(1, ((p[0]-a[0])*dx+(p[1]-a[1])*dy)/l))
	}
	return math.Hypot(p[0]-a[0]-t*dx, p[1]-a[1]-t*dy)
}

func TestFlatteningRespectsTolerance(t *testing.T) {
	p0, p1, p2, p3 := Point{0, 0}, Point{0, 100}, Point{100, 100}, Point{100, 0}
	for _, tol := range []float64{5, 0.5, 0.05, 0.005} {
		quad := append([]Point{p0}, flattenQuad(p0, p1, p3, tol)...)
		cube := append([]Point{p0}, flattenCubic(p0, p1, p2, p3, tol)...)
		for name, c := range map[string]struct {
			poly []Point
			at   func(t float64) Point
		}{
			"quad": {quad, func(t float64) Point {
				u := 1 - t
				return Point{u*u*p0[0] + 2*u*t*p1[0] + t*t*p3[0], u*u*p0[1] + 2*u*t*p1[1] + t*t*p3[1]}
			}},
			"cubic": {cube, func(t float64) Point {
				u := 1 - t
				a, b, cc, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
				return Point{a*p0[0] + b*p1[0] + cc*p2[0] + d*p3[0], a*p0[1] + b*p1[1] + cc*p2[1] + d*p3[1]}
			}},
		} {
			worst := 0.0
			for i := 0; i <= 2000; i++ {
				p := c.at(float64(i) / 2000)
				best := math.Inf(1)
				for j := 1; j < len(c.poly); j++ {
					best = math.Min(best, dist(p, c.poly[j-1], c.poly[j]))
				}
				worst = math.Max(worst, best)
			}
			if worst > tol {
				t.Errorf("%s at tolerance %v strays %v (%d points)", name, tol, worst, len(c.poly))
			}
		}
	}
}

func TestTighterToleranceGivesMorePoints(t *testing.T) {
	count := func(tol float64) int {
		r, err := Layout(goFont(t), "O", 100, tol)
		if err != nil {
			t.Fatal(err)
		}
		return len(r.Glyphs[0].Shapes[0].Outer)
	}
	if loose, tight := count(2), count(0.01); tight <= loose {
		t.Errorf("points: %d at 2, %d at 0.01", loose, tight)
	}
}

func TestMainWritesJSON(t *testing.T) {
	font := filepath.Join(t.TempDir(), "go.ttf")
	if err := os.WriteFile(font, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := Main(nil, []string{"--font", font, "--size", "20", "--tolerance", "0.05", "OK"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	var r Result
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Glyphs) != 2 || r.Glyphs[0].Char != "O" || r.Advance <= 0 || r.Ascent <= 0 {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(out.String(), `"holes":[]`) {
		t.Error("a shape with no holes must carry an empty list")
	}
	dest := filepath.Join(t.TempDir(), "o.json")
	out.Reset()
	if code := Main(nil, []string{"--font", font, "--size", "20", "--json", dest, "O"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if b, err := os.ReadFile(dest); err != nil || !json.Valid(b) {
		t.Errorf("json file: %v", err)
	}
}

func TestMainUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--size", "10", "A"},
		{"--font", "x", "A"},
		{"--font", "x", "--size", "10", "--tolerance", "-1", "A"},
		{"--font", "no such family anywhere", "--size", "10", "A"},
	} {
		var out, errb bytes.Buffer
		if code := Main(nil, args, &out, &errb); code == 0 {
			t.Errorf("%v succeeded", args)
		}
	}
}

func TestFamilyLookupFindsTTCMember(t *testing.T) {
	var ttc string
	for _, dir := range fontDirs() {
		m, _ := filepath.Glob(filepath.Join(dir, "*.ttc"))
		if len(m) > 0 {
			ttc = m[0]
			break
		}
	}
	if ttc == "" {
		t.Skip("no .ttc on this machine")
	}
	data, err := os.ReadFile(ttc)
	if err != nil {
		t.Skip(err)
	}
	c, err := sfnt.ParseCollection(data)
	if err != nil || c.NumFonts() == 0 {
		t.Skip("unparseable collection")
	}
	// Look up the last member by its full name: it only resolves if the
	// collection's members are each searched.
	var buf sfnt.Buffer
	f, _ := c.Font(c.NumFonts() - 1)
	full, err := f.Name(&buf, sfnt.NameIDFull)
	if err != nil || full == "" {
		t.Skip("member has no full name")
	}
	got, err := byName(full, []string{filepath.Dir(ttc)})
	if err != nil {
		t.Fatalf("family %q in %s: %v", full, ttc, err)
	}
	if n, _ := got.Name(&buf, sfnt.NameIDFull); !strings.EqualFold(n, full) {
		t.Errorf("resolved %q, want %q", n, full)
	}
}
