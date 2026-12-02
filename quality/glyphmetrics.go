package quality

import (
	"encoding/json"
	"fmt"
	"math"
	"os"

	"github.com/lockyc/plate/internal/glyphs"
)

func init() {
	Metrics["glyph-area-error"] = glyphAreaError
	Metrics["glyph-kern"] = glyphKern
}

func readGlyphs(p Params, key string) (*glyphs.Result, error) {
	path, err := p.Path(key)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r glyphs.Result
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &r, nil
}

// inkArea is the area the glyphs' outers cover less their holes.
func inkArea(r *glyphs.Result) float64 {
	ring := func(p []glyphs.Point) float64 {
		s := 0.0
		for i := range p {
			j := (i + 1) % len(p)
			s += p[i][0]*p[j][1] - p[j][0]*p[i][1]
		}
		return math.Abs(s) / 2
	}
	total := 0.0
	for _, g := range r.Glyphs {
		for _, s := range g.Shapes {
			total += ring(s.Outer)
			for _, h := range s.Holes {
				total -= ring(h)
			}
		}
	}
	return total
}

// glyphAreaError is the relative difference in ink area between the
// flattened glyphs in `got` and the same text flattened far finer in `ref`:
// how far the polygon strays from the curve.
func glyphAreaError(p Params) (float64, error) {
	got, err := readGlyphs(p, "got")
	if err != nil {
		return 0, err
	}
	ref, err := readGlyphs(p, "ref")
	if err != nil {
		return 0, err
	}
	want := inkArea(ref)
	if want <= 0 {
		return 0, fmt.Errorf("glyph-area-error: the reference has no ink")
	}
	return math.Abs(inkArea(got)-want) / want, nil
}

// glyphKern is how far, as a fraction of the em size `size`, the second
// glyph of the two-glyph text in `pair` sits left of where the first glyph's
// plain advance (in `first`, that glyph alone) would put it.
func glyphKern(p Params) (float64, error) {
	pair, err := readGlyphs(p, "pair")
	if err != nil {
		return 0, err
	}
	first, err := readGlyphs(p, "first")
	if err != nil {
		return 0, err
	}
	size, err := p.Float("size", 0)
	if err != nil || size <= 0 {
		return 0, fmt.Errorf("glyph-kern: want the em size")
	}
	if len(pair.Glyphs) != 2 {
		return 0, fmt.Errorf("glyph-kern: want a two-glyph text")
	}
	return (first.Advance - pair.Glyphs[1].X) / size, nil
}
