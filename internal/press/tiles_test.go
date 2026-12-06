package press

import (
	"math"
	"strings"
	"testing"
)

// tileQDF is a page whose content fills a rectangle with tiling pattern
// /P6, drawn by object 5, a tile as large as the page; fill is the content.
func tileQDF(fill, bbox string) string {
	return `%PDF-1.7
1 0 obj
<<
  /Contents 4 0 R
  /MediaBox [
    0
    0
    100
    100
  ]
  /Resources <<
    /Pattern <<
      /P6 5 0 R
    >>
    /ProcSet [
      /PDF
    ]
  >>
  /Type /Page
>>
endobj

4 0 obj
<<
  /Length 6 0 R
>>
stream
.5 0 0 -.5 0 100 cm
q
2 0 0 2 0 0 cm
/Pattern cs/P6 scn
` + fill + `
f
Q
endstream
endobj

5 0 obj
<<
  /BBox [
    ` + bbox + `
  ]
  /Matrix [
    1
    0
    0
    -1
    0
    100
  ]
  /PaintType 1
  /PatternType 1
  /Resources <<
    /XObject <<
      /X4 7 0 R
    >>
  >>
  /TilingType 1
  /Type /Pattern
  /XStep 102
  /YStep 102
  /Length 8 0 R
>>
stream
/X4 Do
endstream
endobj
`
}

func TestWithTileFormsRedrawsAFillAsAForm(t *testing.T) {
	out, n, err := withTileForms([]byte(tileQDF("10 10 80 80 re", "0 0 100 100")))
	if err != nil || n != 1 {
		t.Fatalf("n %d, err %v", n, err)
	}
	s := string(out)
	// The pattern matrix flips the page and the CTM at the fill flips it
	// back, so the draw's cm is the identity.
	for _, want := range []string{
		"q\n10 10 80 80 re\nW n\nq\n1 0 0 1 0 0 cm\n/PlateTile5 Do\nQ\nQ",
		"/Subtype /Form\n  /Type /XObject",
		"/XObject << /PlateTile5 5 0 R >>",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q:\n%s", want, s)
		}
	}
	for _, gone := range []string{"/Matrix", "/PatternType", "/PaintType", "/TilingType", "/XStep", "/YStep", "/Type /Pattern\n"} {
		if strings.Contains(s, gone) {
			t.Errorf("output still has %q", gone)
		}
	}
}

func TestWithTileFormsMergesIntoXObject(t *testing.T) {
	q := strings.Replace(tileQDF("10 10 80 80 re", "0 0 100 100"), "    /ProcSet [", "    /XObject <<\n      /Im1 9 0 R\n    >>\n    /ProcSet [", 1)
	out, n, err := withTileForms([]byte(q))
	if err != nil || n != 1 {
		t.Fatalf("n %d, err %v", n, err)
	}
	if !strings.Contains(string(out), "/XObject << /PlateTile5 5 0 R\n      /Im1 9 0 R") {
		t.Errorf("the page's /XObject lacks the tile beside /Im1:\n%s", out)
	}
}

func TestWithTileFormsDrawsARepeatPerCell(t *testing.T) {
	q := strings.NewReplacer("/XStep 102", "/XStep 32", "/YStep 102", "/YStep 32").Replace(tileQDF("10 10 80 80 re", "0 0 30 30"))
	out, n, err := withTileForms([]byte(q))
	if err != nil || n != 1 {
		t.Fatalf("n %d, err %v", n, err)
	}
	// Cells 0 to 2 on each axis meet the fill, 3 by 3.
	if got := strings.Count(string(out), "/PlateTile5 Do"); got != 9 {
		t.Errorf("%d draws, want 9:\n%s", got, out)
	}
}

func TestWithTileFormsClipsToTheCurrentClip(t *testing.T) {
	// The fill reaches past the tile, but a clip of 10..30 keeps it inside.
	q := strings.Replace(tileQDF("10 10 280 80 re", "0 0 100 100"), "/Pattern cs/P6 scn", "0 0 40 100 re W n\n/Pattern cs/P6 scn", 1)
	if _, n, err := withTileForms([]byte(q)); err != nil || n != 1 {
		t.Errorf("n %d, err %v", n, err)
	}
}

func TestWithTileFormsLeavesWhatItCannotProve(t *testing.T) {
	for name, q := range map[string]string{
		// Cells that overlap draw in an order a form per cell would not keep.
		"overlap": strings.NewReplacer("/XStep 102", "/XStep 20").Replace(tileQDF("10 10 80 80 re", "0 0 30 30")),
		"many":    strings.NewReplacer("/XStep 102", "/XStep 1", "/YStep 102", "/YStep 1").Replace(tileQDF("10 10 80 80 re", "0 0 1 1")),
		// Strokes and curves it cannot bound stay patterns.
		"stroked": strings.Replace(tileQDF("10 10 80 80 re", "0 0 100 100"), "\nf\n", "\nS\n", 1),
		"split":   strings.Replace(tileQDF("10 10 80 80 re", "0 0 100 100"), "/Contents 4 0 R", "/Contents [4 0 R 4 0 R]", 1),
	} {
		out, n, err := withTileForms([]byte(q))
		if err != nil || n != 0 || string(out) != q {
			t.Errorf("%s: n %d, err %v, changed %v", name, n, err, string(out) != q)
		}
	}
}

func TestMatrixInverse(t *testing.T) {
	m := matrix{3.9, 0, 0, -3.9, 12, 840}
	inv, ok := m.inverse()
	if !ok {
		t.Fatal("not invertible")
	}
	x, y := m.then(inv).apply(7, 9)
	if math.Abs(x-7) > 1e-9 || math.Abs(y-9) > 1e-9 {
		t.Errorf("m then its inverse moved (7,9) to (%g,%g)", x, y)
	}
	if _, ok := (matrix{1, 2, 2, 4, 0, 0}).inverse(); ok {
		t.Error("a singular matrix inverted")
	}
}
