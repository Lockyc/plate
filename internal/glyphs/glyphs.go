// Package glyphs turns a line of text into its glyph outlines as polygons:
// curves flattened to a tolerance, kerning applied, each outer contour
// carrying the holes nested inside it. A caller that extrudes lettering in a
// 3D tool reads the JSON; nothing here rasterises.
//
// Units are those of Size, y is up, the baseline is y = 0. Every contour is
// an open ring (the closing point is not repeated), outers counter-clockwise
// and holes clockwise.
package glyphs

import (
	"fmt"
	"math"
	"sort"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Point is [x, y].
type Point [2]float64

// Shape is one outer contour and the holes inside it.
type Shape struct {
	Outer []Point   `json:"outer"`
	Holes [][]Point `json:"holes"`
}

// Glyph is one character. X is its pen position, kerning included; its
// shapes' coordinates are relative to X.
type Glyph struct {
	Char   string  `json:"char"`
	X      float64 `json:"x"`
	Shapes []Shape `json:"shapes"`
}

// Result is a laid-out line.
type Result struct {
	Ascent    float64 `json:"ascent"`
	Descent   float64 `json:"descent"` // distance below the baseline, positive
	CapHeight float64 `json:"capHeight"`
	Advance   float64 `json:"advance"`
	Glyphs    []Glyph `json:"glyphs"`
}

// maxSteps bounds one curve's subdivision against a degenerate tolerance.
const maxSteps = 512

// Layout flattens text set in f at size (the em size) to within tolerance of
// the true outline, both in output units.
func Layout(f *sfnt.Font, text string, size, tolerance float64) (*Result, error) {
	if !(size > 0) || !(tolerance > 0) {
		return nil, fmt.Errorf("size and tolerance must be positive")
	}
	var buf sfnt.Buffer
	upem := float64(f.UnitsPerEm())
	ppem := fixed.Int26_6(upem * 64) // one font unit per pixel, so the outline stays in font units
	k := size / upem
	m, err := f.Metrics(&buf, ppem, font.HintingNone)
	if err != nil {
		return nil, fmt.Errorf("font metrics: %w", err)
	}
	res := &Result{
		Ascent:    float64(m.Ascent) / 64 * k,
		Descent:   float64(m.Descent) / 64 * k,
		CapHeight: float64(m.CapHeight) / 64 * k,
		Glyphs:    []Glyph{},
	}
	pen := 0.0 // font units
	var prev sfnt.GlyphIndex
	for i, r := range []rune(text) {
		if r < 0x20 || r == 0x7f {
			return nil, fmt.Errorf("control character U+%04X: the text must be one line", r)
		}
		gi, err := f.GlyphIndex(&buf, r)
		if err != nil {
			return nil, err
		}
		if gi == 0 {
			return nil, fmt.Errorf("the font has no glyph for %q (U+%04X)", r, r)
		}
		if i > 0 {
			kern, err := f.Kern(&buf, prev, gi, ppem, font.HintingNone)
			if err != nil && err != sfnt.ErrNotFound {
				return nil, err
			}
			if err == nil {
				pen += float64(kern) / 64
			}
		}
		segs, err := f.LoadGlyph(&buf, gi, ppem, nil)
		if err != nil {
			return nil, err
		}
		g := Glyph{Char: string(r), X: pen * k, Shapes: group(contours(segs, k, tolerance))}
		res.Glyphs = append(res.Glyphs, g)
		adv, err := f.GlyphAdvance(&buf, gi, ppem, font.HintingNone)
		if err != nil {
			return nil, err
		}
		pen += float64(adv) / 64
		prev = gi
	}
	res.Advance = pen * k
	return res, nil
}

// contours flattens a glyph's segments, scaled by k, into rings.
func contours(segs sfnt.Segments, k, tol float64) [][]Point {
	var out [][]Point
	var cur []Point
	flush := func() {
		if len(cur) > 1 && cur[0] == cur[len(cur)-1] {
			cur = cur[:len(cur)-1]
		}
		if len(cur) > 2 {
			out = append(out, cur)
		}
		cur = nil
	}
	pt := func(p fixed.Point26_6) Point { // sfnt y is down
		return Point{float64(p.X) / 64 * k, -float64(p.Y) / 64 * k}
	}
	add := func(p Point) {
		if n := len(cur); n > 0 && math.Hypot(p[0]-cur[n-1][0], p[1]-cur[n-1][1]) < 1e-9 {
			return
		}
		cur = append(cur, p)
	}
	for _, s := range segs {
		switch s.Op {
		case sfnt.SegmentOpMoveTo:
			flush()
			add(pt(s.Args[0]))
		case sfnt.SegmentOpLineTo:
			add(pt(s.Args[0]))
		case sfnt.SegmentOpQuadTo:
			for _, p := range flattenQuad(cur[len(cur)-1], pt(s.Args[0]), pt(s.Args[1]), tol) {
				add(p)
			}
		case sfnt.SegmentOpCubeTo:
			for _, p := range flattenCubic(cur[len(cur)-1], pt(s.Args[0]), pt(s.Args[1]), pt(s.Args[2]), tol) {
				add(p)
			}
		}
	}
	flush()
	return out
}

func norm(a Point) float64 { return math.Hypot(a[0], a[1]) }

// steps is the subdivision count that keeps the chord error under tol when
// the curve's second derivative is at most m: error <= m / (8 n^2).
func steps(m, tol float64) int {
	n := int(math.Ceil(math.Sqrt(m / (8 * tol))))
	return min(max(n, 1), maxSteps)
}

// flattenQuad returns the points after p0 of the quadratic's polyline.
func flattenQuad(p0, p1, p2 Point, tol float64) []Point {
	d := Point{p0[0] - 2*p1[0] + p2[0], p0[1] - 2*p1[1] + p2[1]}
	n := steps(2*norm(d), tol)
	out := make([]Point, 0, n)
	for j := 1; j <= n; j++ {
		t := float64(j) / float64(n)
		u := 1 - t
		out = append(out, Point{
			u*u*p0[0] + 2*u*t*p1[0] + t*t*p2[0],
			u*u*p0[1] + 2*u*t*p1[1] + t*t*p2[1]})
	}
	return out
}

// flattenCubic returns the points after p0 of the cubic's polyline.
func flattenCubic(p0, p1, p2, p3 Point, tol float64) []Point {
	d1 := Point{p0[0] - 2*p1[0] + p2[0], p0[1] - 2*p1[1] + p2[1]}
	d2 := Point{p1[0] - 2*p2[0] + p3[0], p1[1] - 2*p2[1] + p3[1]}
	n := steps(6*math.Max(norm(d1), norm(d2)), tol)
	out := make([]Point, 0, n)
	for j := 1; j <= n; j++ {
		t := float64(j) / float64(n)
		u := 1 - t
		a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		out = append(out, Point{
			a*p0[0] + b*p1[0] + c*p2[0] + d*p3[0],
			a*p0[1] + b*p1[1] + c*p2[1] + d*p3[1]})
	}
	return out
}

// area is the signed area, positive counter-clockwise (y up).
func area(p []Point) float64 {
	s := 0.0
	for i := range p {
		j := (i + 1) % len(p)
		s += p[i][0]*p[j][1] - p[j][0]*p[i][1]
	}
	return s / 2
}

// inside reports whether p lies inside ring (even-odd).
func inside(p Point, ring []Point) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// within reports whether most of ring's vertices lie inside outer.
func within(ring, outer []Point) bool {
	n := 0
	for _, p := range ring {
		if inside(p, outer) {
			n++
		}
	}
	return n*2 > len(ring)
}

// group nests rings by containment, not by winding: TrueType and CFF wind
// outers opposite ways. A ring inside an even number of others is an outer; one
// inside an odd number is a hole of its innermost container.
func group(rings [][]Point) []Shape {
	// Larger rings first, so a ring's containers precede it.
	sort.SliceStable(rings, func(i, j int) bool { return math.Abs(area(rings[i])) > math.Abs(area(rings[j])) })
	parent := make([]int, len(rings))
	depth := make([]int, len(rings))
	for i := range rings {
		parent[i] = -1
		for j := i - 1; j >= 0; j-- {
			if within(rings[i], rings[j]) {
				if parent[i] < 0 {
					parent[i] = j
				}
				depth[i]++
			}
		}
	}
	shapeOf := map[int]int{}
	shapes := []Shape{}
	for i, r := range rings {
		if depth[i]%2 == 0 {
			shapeOf[i] = len(shapes)
			shapes = append(shapes, Shape{Outer: orient(r, true), Holes: [][]Point{}})
		}
	}
	for i, r := range rings {
		if depth[i]%2 == 1 {
			s := &shapes[shapeOf[parent[i]]]
			s.Holes = append(s.Holes, orient(r, false))
		}
	}
	return shapes
}

// orient returns ring wound counter-clockwise (ccw) or clockwise.
func orient(r []Point, ccw bool) []Point {
	if (area(r) > 0) == ccw {
		return r
	}
	out := make([]Point, len(r))
	for i, p := range r {
		out[len(r)-1-i] = p
	}
	return out
}
