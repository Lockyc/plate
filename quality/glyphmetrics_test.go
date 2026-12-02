package quality

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGlyphMetrics(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	sq := func(s string) string {
		return `{"advance":1,"glyphs":[{"char":"O","x":0,"shapes":[{"outer":[[0,0],[` + s + `,0],[` + s + `,` + s + `],[0,` + s + `]],"holes":[]}]}]}`
	}
	got, ref := write("got.json", sq("9")), write("ref.json", sq("10"))
	if v, err := Metrics["glyph-area-error"](Params{"got": got, "ref": ref}); err != nil || math.Abs(v-0.19) > 1e-9 {
		t.Errorf("area error %v %v", v, err)
	}
	pair := write("pair.json", `{"advance":15,"glyphs":[{"char":"A","x":0,"shapes":[]},{"char":"V","x":8,"shapes":[]}]}`)
	first := write("first.json", `{"advance":10,"glyphs":[{"char":"A","x":0,"shapes":[]}]}`)
	if v, err := Metrics["glyph-kern"](Params{"pair": pair, "first": first, "size": 10.0}); err != nil || math.Abs(v-0.2) > 1e-9 {
		t.Errorf("kern %v %v", v, err)
	}
	if _, err := Metrics["glyph-kern"](Params{"pair": first, "first": first, "size": 10.0}); err == nil {
		t.Error("a one-glyph pair must be refused")
	}
}
