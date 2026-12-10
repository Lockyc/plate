package crop

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lockyc/plate/internal/enginetest"
)

// magickStub answers the size probe from $INFO and otherwise writes its last argument.
const magickStub = `for a in "$@"; do last=$a; done
if [ "$last" = info: ]; then printf '%s sRGB\n' "${INFO:-True 400 300}"; exit 0; fi
printf x > "$last"`

func call(t *testing.T, args ...string) (int, string, [][]string) {
	t.Helper()
	log := enginetest.Stub(t, "magick", magickStub)
	var o, e bytes.Buffer
	code := Main(context.Background(), args, &o, &e)
	return code, e.String(), enginetest.Calls(t, log)
}

func TestParseBox(t *testing.T) {
	if b, err := ParseBox("10, 20,30,40"); err != nil || b != (Box{10, 20, 30, 40}) {
		t.Errorf("ParseBox = %v, %v", b, err)
	}
	for _, s := range []string{"", "1,2,3", "1,2,3,4,5", "-1,0,1,1", "0,0,0,1", "0,0,1,0", "a,0,1,1", "0.5,0,1,1"} {
		if _, err := ParseBox(s); err == nil {
			t.Errorf("ParseBox(%q) took it", s)
		}
	}
}

// TestCrop: the box is cut from the upright image and the canvas reset, so the
// output starts at 0,0.
func TestCrop(t *testing.T) {
	out := filepath.Join(t.TempDir(), "o.png")
	code, stderr, calls := call(t, "--box", "10,20,100,50", "in.jpg", out)
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	want := []string{"in.jpg", "-auto-orient", "-crop", "100x50+10+20", "+repage", out}
	if !slices.Equal(calls[len(calls)-1], want) {
		t.Errorf("crop call = %q, want %q", calls[len(calls)-1], want)
	}
}

func TestCropRefusesABoxPastTheEdge(t *testing.T) {
	out := filepath.Join(t.TempDir(), "o.png")
	code, stderr, calls := call(t, "--box", "350,0,100,50", "in.jpg", out)
	if code == 0 || !strings.Contains(stderr, "400x300") {
		t.Errorf("code %d, stderr %q: want a refusal naming the image's size", code, stderr)
	}
	if len(calls) != 1 {
		t.Errorf("%d magick calls, want the probe alone", len(calls))
	}
}

func TestCropNeedsABox(t *testing.T) {
	if code, _, _ := call(t, "in.jpg", "o.png"); code != 2 {
		t.Errorf("code %d without --box, want 2", code)
	}
}
