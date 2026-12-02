package glyphs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"

	"github.com/lockyc/plate/internal/atomicfile"
	"github.com/lockyc/plate/internal/cli"
)

const usage = "glyphs --font PATH|FAMILY --size EM [--tolerance T] [--json out.json] <text>"

// Main runs `plate glyphs`.
func Main(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.Flags("glyphs", usage, stderr)
	spec := fs.String("font", "", "a font file, or an installed family or full name (required)")
	size := cli.Float(fs, "size", 0, "the em size, in the output's units (required)")
	tol := cli.Float(fs, "tolerance", 0, "the most a curve may stray from its polygon, in the same units (default size/1000)")
	out := fs.String("json", "", "write the JSON here instead of stdout")
	rest, code, ok := cli.Parse(fs, args, 1)
	if !ok {
		return code
	}
	usageErr := func(format string, a ...any) int { return cli.Usage(stderr, "glyphs", format, a...) }
	if *spec == "" {
		return usageErr("--font is required")
	}
	if !(*size > 0) {
		return usageErr("--size is required and must be positive")
	}
	if *tol == 0 {
		*tol = *size / 1000
	}
	if !(*tol > 0) {
		return usageErr("--tolerance must be positive")
	}
	f, err := Load(*spec)
	if err != nil {
		return cli.Fail(stderr, "glyphs", err)
	}
	res, err := Layout(f, rest[0], *size, *tol)
	if err != nil {
		return cli.Fail(stderr, "glyphs", err)
	}
	roundResult(res)
	data, err := json.Marshal(res)
	if err != nil {
		return cli.Fail(stderr, "glyphs", err)
	}
	data = append(data, '\n')
	if *out == "" {
		_, _ = stdout.Write(data)
		return 0
	}
	if err := atomicfile.WriteFile(*out, data, 0o644); err != nil {
		return cli.Fail(stderr, "glyphs", err)
	}
	fmt.Fprintf(stdout, "wrote %s\n", *out)
	return 0
}

// roundResult trims coordinates to a millionth of a unit, which keeps the
// JSON small without moving a point further than any sane tolerance.
func roundResult(r *Result) {
	rd := func(v float64) float64 { return math.Round(v*1e6)/1e6 + 0 } // + 0 turns -0 into 0
	r.Ascent, r.Descent, r.CapHeight, r.Advance = rd(r.Ascent), rd(r.Descent), rd(r.CapHeight), rd(r.Advance)
	ring := func(p []Point) {
		for i := range p {
			p[i] = Point{rd(p[i][0]), rd(p[i][1])}
		}
	}
	for gi := range r.Glyphs {
		g := &r.Glyphs[gi]
		g.X = rd(g.X)
		for si := range g.Shapes {
			ring(g.Shapes[si].Outer)
			for _, h := range g.Shapes[si].Holes {
				ring(h)
			}
		}
	}
}
