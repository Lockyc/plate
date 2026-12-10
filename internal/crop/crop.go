// Package crop cuts a box out of an image, measured on the image as it is
// displayed: its EXIF rotation applied first, so the box a person reads off
// the picture is the box cut. Everything else stays the source's: bit depth,
// colour profile and alpha.
package crop

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/lockyc/plate/internal/cli"
	"github.com/lockyc/plate/internal/engine"
	"github.com/lockyc/plate/internal/frame"
)

const usage = "crop --box X,Y,W,H <in> <out>\n\n" +
	"Cuts the W×H px box whose top-left corner is X,Y px from the image's top-left, as displayed.\n" +
	"The box must lie inside the image. The output's extension picks its format."

// Box is a crop in px.
type Box struct{ X, Y, W, H int }

// ParseBox reads X,Y,W,H: whole px, X and Y at least 0, W and H at least 1.
func ParseBox(s string) (Box, error) {
	f := strings.Split(s, ",")
	if len(f) != 4 {
		return Box{}, fmt.Errorf("--box %q: want X,Y,W,H", s)
	}
	var v [4]int
	for i, p := range f {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || (i >= 2 && n < 1) {
			return Box{}, fmt.Errorf("--box %q: X and Y are whole px from 0, W and H whole px from 1", s)
		}
		v[i] = n
	}
	return Box{v[0], v[1], v[2], v[3]}, nil
}

// Args is the magick command line that writes b of in to out.
func Args(in, out string, b Box) []string {
	return append(frame.Oriented(in), "-crop", fmt.Sprintf("%dx%d+%d+%d", b.W, b.H, b.X, b.Y), "+repage", out)
}

// Main runs `plate crop`.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.Flags("crop", usage, stderr)
	boxFlag := fs.String("box", "", "the box to keep, X,Y,W,H in px")
	rest, code, ok := cli.Parse(fs, args, 2)
	if !ok {
		return code
	}
	b, err := ParseBox(*boxFlag)
	if err != nil {
		return cli.Usage(stderr, "crop", "%v", err)
	}
	if err := run(ctx, rest[0], rest[1], b); err != nil {
		return cli.Fail(stderr, "crop", err)
	}
	fmt.Fprintf(stdout, "wrote %s (%dx%d)\n", rest[1], b.W, b.H)
	return 0
}

func run(ctx context.Context, in, out string, b Box) error {
	if engine.SameFile(in, out) {
		return fmt.Errorf("%s is both an input and an output", in)
	}
	info, err := frame.Probe(ctx, in)
	if err != nil {
		return err
	}
	if b.X+b.W > info.W || b.Y+b.H > info.H {
		return fmt.Errorf("the box %d,%d,%d,%d runs past %s, which is %dx%d", b.X, b.Y, b.W, b.H, in, info.W, info.H)
	}
	_, err = engine.Run(ctx, engine.Cmd{Engine: "magick", Args: Args(in, out, b), Inputs: []string{in}, Outputs: []string{out}})
	return err
}
