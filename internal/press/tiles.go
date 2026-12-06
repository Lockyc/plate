package press

import (
	"bytes"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// A tiling pattern Chrome writes for a CSS gradient or a background image is
// one tile as large as the page, filled once. Such a fill is the tile's
// content drawn in page space inside the filled path, so withTileForms turns
// each such pattern into a form XObject and each fill into "path W n, undo
// the CTM, Do". With no tiling pattern left, pdfwrite keeps the transparency
// live, its text stays vector, and Quartz has no pattern to place wrongly.

// matrix is a PDF matrix [a b c d e f], applied to a row vector.
type matrix [6]float64

var identity = matrix{1, 0, 0, 1, 0, 0}

// then is the transform that applies m, then n.
func (m matrix) then(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

func (m matrix) apply(x, y float64) (float64, float64) {
	return x*m[0] + y*m[2] + m[4], x*m[1] + y*m[3] + m[5]
}

// inverse is false for a matrix that collapses the plane.
func (m matrix) inverse() (matrix, bool) {
	det := m[0]*m[3] - m[1]*m[2]
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return matrix{}, false
	}
	return matrix{
		m[3] / det, -m[1] / det,
		-m[2] / det, m[0] / det,
		(m[2]*m[5] - m[3]*m[4]) / det, (m[1]*m[4] - m[0]*m[5]) / det,
	}, true
}

// tile is a paint-type-1 tiling pattern: its object, matrix and tile box.
type tile struct {
	obj  string
	m    matrix
	bbox [4]float64
}

// numbers matches key and n numbers in an array after it.
func numbers(key string, n int) *regexp.Regexp {
	return regexp.MustCompile(`/` + key + `\s*\[` + string(bytes.Repeat([]byte(`\s*(-?[\d.]+)`), n)) + `\s*\]`)
}

var (
	patternType = regexp.MustCompile(`/PatternType\s+1\b`)
	paintType   = regexp.MustCompile(`/PaintType\s+1\b`)
	matrixRe    = numbers("Matrix", 6)
	bboxRe      = numbers("BBox", 4)
	tileKeys    = regexp.MustCompile(`(?m)^\s*/(PatternType|PaintType|TilingType|XStep|YStep)\s+[-\d.]+\n`)
	typePattern = regexp.MustCompile(`/Type\s*/Pattern\b`)
	patternDict = regexp.MustCompile(`/Pattern\s*<<([^>]*)>>`)
	nameRef     = regexp.MustCompile(`(/[^\s/<>\[\]()]+)\s+(\d+) 0 R`)
	arrayKey    = regexp.MustCompile(`/Contents\s*\[`)
)

func floats(re *regexp.Regexp, dict []byte, out []float64) bool {
	m := re.FindSubmatch(dict)
	if m == nil {
		return false
	}
	for i := range out {
		v, err := strconv.ParseFloat(string(m[i+1]), 64)
		if err != nil {
			return false
		}
		out[i] = v
	}
	return true
}

// streamDict is a stream object's number and where its dictionary lies in
// qdf, between the << and the >> that precede "stream".
type streamDict struct {
	obj      string
	from, to int
}

func streamDicts(qdf []byte) []streamDict {
	var out []streamDict
	for _, m := range objHead.FindAllSubmatchIndex(qdf, -1) {
		body := qdf[m[1]:]
		end := bytes.Index(body, []byte("\nendobj"))
		s := bytes.Index(body, []byte("\nstream\n"))
		if s < 0 || (end >= 0 && end < s) || !bytes.HasPrefix(body, []byte("<<")) {
			continue
		}
		out = append(out, streamDict{string(qdf[m[2]:m[3]]), m[1] + 2, m[1] + s - 2})
	}
	return out
}

// tilesOf is the paint-type-1 tiling patterns in qdf, by object number.
func tilesOf(qdf []byte) map[string]tile {
	out := map[string]tile{}
	for _, sd := range streamDicts(qdf) {
		dict := qdf[sd.from:sd.to]
		if !patternType.Match(dict) || !paintType.Match(dict) {
			continue
		}
		t := tile{obj: sd.obj}
		if floats(matrixRe, dict, t.m[:]) && floats(bboxRe, dict, t.bbox[:]) {
			out[t.obj] = t
		}
	}
	return out
}

// withTileForms rewrites every fill of a tile in each page's content and
// each form's to a form draw, turns the tiles it used into forms, and returns
// how many fills it rewrote. A tile is used only where it spans everything
// the stream shows (the page's MediaBox, a form's BBox), so no other tile
// could be seen. A page whose content is split over several streams, and any
// use of a pattern but a plain fill, stay as they are.
func withTileForms(qdf []byte) ([]byte, int, error) {
	all := tilesOf(qdf)
	if len(all) == 0 || arrayKey.Match(qdf) {
		return qdf, 0, nil
	}
	objs := objectBodies(qdf)
	pages := pagesOf(objs)
	used := map[string]bool{}
	total := 0
	out := eachStream(qdf, func(num, dict, data []byte, image bool) []byte {
		if image {
			return data
		}
		var shown [4]float64
		owner := dict
		if p, isPage := pages[string(num)]; isPage {
			shown, owner = p.box, p.body
		} else if !formDict.Match(dict) || !floats(bboxRe, dict, shown[:]) {
			return data
		}
		b, n := tileFills(data, shown, all, patternNames(owner, objs), used)
		total += n
		return b
	})
	if total == 0 {
		return qdf, 0, nil
	}
	out, err := asForms(out, used)
	return out, total, err
}

// objectBodies is each object's text, by object number, to its stream or
// endobj.
func objectBodies(qdf []byte) map[string][]byte {
	out := map[string][]byte{}
	for _, m := range objHead.FindAllSubmatchIndex(qdf, -1) {
		body := qdf[m[1]:]
		for _, stop := range []string{"\nstream\n", "\nendobj"} {
			if e := bytes.Index(body, []byte(stop)); e >= 0 {
				body = body[:e]
			}
		}
		out[string(qdf[m[2]:m[3]])] = body
	}
	return out
}

var (
	pageType   = regexp.MustCompile(`/Type\s*/Page\b`)
	mediaBox   = numbers("MediaBox", 4)
	pageStream = regexp.MustCompile(`/Contents\s*(\d+) 0 R`)
)

type page struct {
	box  [4]float64
	body []byte
}

// pagesOf is each page's MediaBox and dictionary, by the object number of
// its one content stream.
func pagesOf(objs map[string][]byte) map[string]page {
	out := map[string]page{}
	for _, body := range objs {
		c := pageStream.FindSubmatch(body)
		var p page
		if c != nil && pageType.Match(body) && floats(mediaBox, body, p.box[:]) {
			p.body = body
			out[string(c[1])] = p
		}
	}
	return out
}

// patternNames is the tile each /Pattern resource name of the page or form
// dictionary owner stands for, by name, following an indirect /Resources.
func patternNames(owner []byte, objs map[string][]byte) map[string]string {
	res := owner
	if m := resKey.FindSubmatchIndex(owner); m != nil && m[2] < 0 {
		res = objs[string(owner[m[4]:m[5]])]
	}
	names := map[string]string{}
	if m := patternDict.FindSubmatch(res); m != nil {
		for _, r := range nameRef.FindAllSubmatch(m[1], -1) {
			names[string(r[1])] = string(r[2])
		}
	}
	return names
}

// tileFills rewrites the fills of tiles in the content s, whose visible area
// is shown, noting in used the tiles it drew as forms.
func tileFills(s []byte, shown [4]float64, all map[string]tile, names map[string]string, used map[string]bool) ([]byte, int) {
	type edit struct {
		from, to int
		text     string
	}
	var (
		edits    []edit
		ctm      = identity
		saved    []matrix
		fill     string // the object of the tile the fill colour is
		pathFrom = -1
		points   [][2]float64 // the path's points, in user space
		bounded  bool         // whether points holds all of them
	)
	num := func(b []byte) (float64, bool) {
		v, err := strconv.ParseFloat(string(b), 64)
		return v, err == nil
	}
	scanOps(s, func(op string, args [][]byte, start, end int) {
		switch op {
		case "q":
			saved = append(saved, ctm)
		case "Q":
			if len(saved) > 0 {
				ctm, saved = saved[len(saved)-1], saved[:len(saved)-1]
			}
		case "cm":
			var m matrix
			ok := len(args) == 6
			for i := 0; ok && i < 6; i++ {
				m[i], ok = num(args[i])
			}
			if ok {
				ctm = m.then(ctm)
			} else {
				ctm = matrix{math.NaN()}
			}
		case "cs", "sc", "g", "rg", "k":
			fill, pathFrom = "", -1
		case "scn":
			fill, pathFrom = "", -1
			if len(args) == 1 && len(args[0]) > 0 && args[0][0] == '/' {
				fill = names[string(args[0])]
			}
		case "m", "l", "v", "y", "c", "re", "h":
			if pathFrom < 0 {
				pathFrom = start
				points, bounded = nil, true
			}
			v := make([]float64, len(args))
			for i, a := range args {
				var ok bool
				if v[i], ok = num(a); !ok {
					bounded = false
				}
			}
			switch {
			case op == "re" && len(v) == 4:
				points = append(points, [2]float64{v[0], v[1]}, [2]float64{v[0] + v[2], v[1]}, [2]float64{v[0], v[1] + v[3]}, [2]float64{v[0] + v[2], v[1] + v[3]})
			case op == "h":
			case len(v) > 0 && len(v)%2 == 0 && op != "re":
				for i := 0; i < len(v); i += 2 {
					points = append(points, [2]float64{v[i], v[i+1]})
				}
			default:
				bounded = false
			}
		case "f", "F", "f*":
			t, isTile := all[fill]
			inv, invertible := ctm.inverse()
			if isTile && pathFrom >= 0 && invertible && holds(t, ctm, points, bounded, shown) {
				clip := "W"
				if op == "f*" {
					clip = "W*"
				}
				edits = append(edits, edit{pathFrom, end, "q\n" + string(s[pathFrom:start]) + clip + " n\n" +
					cmOf(inv) + "\n/PlateTile" + t.obj + " Do\nQ"})
				used[t.obj] = true
			}
			pathFrom = -1
		default:
			// Any other operator ends the path or uses it in a way that is
			// not a plain fill.
			pathFrom = -1
		}
	})
	if len(edits) == 0 {
		return s, 0
	}
	var out []byte
	at := 0
	for _, e := range edits {
		out = append(append(out, s[at:e.from]...), e.text...)
		at = e.to
	}
	return append(out, s[at:]...), len(edits)
}

func cmOf(m matrix) string {
	var b strings.Builder
	for _, v := range m {
		s := strings.TrimRight(strconv.FormatFloat(v, 'f', 8, 64), "0")
		s = strings.TrimSuffix(s, ".")
		if s == "-0" {
			s = "0"
		}
		b.WriteString(s + " ")
	}
	return b.String() + "cm"
}

// holds reports whether tile t's box spans what a fill of the path shows: the
// path's bounding box under ctm cut to the area the stream shows (all of it
// when the path is not bounded), to half a unit. Nothing outside the one tile
// is then seen, so one draw of the form is the pattern.
func holds(t tile, ctm matrix, points [][2]float64, bounded bool, shown [4]float64) bool {
	inv, ok := t.m.inverse()
	if !ok {
		return false
	}
	box := shown
	if bounded {
		if len(points) == 0 {
			return false
		}
		lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
		for _, p := range points {
			x, y := ctm.apply(p[0], p[1])
			lo = [2]float64{math.Min(lo[0], x), math.Min(lo[1], y)}
			hi = [2]float64{math.Max(hi[0], x), math.Max(hi[1], y)}
		}
		box = [4]float64{math.Max(lo[0], shown[0]), math.Max(lo[1], shown[1]), math.Min(hi[0], shown[2]), math.Min(hi[1], shown[3])}
		if box[0] > box[2] || box[1] > box[3] {
			return true // nothing of it is shown
		}
	}
	for _, c := range [][2]float64{{box[0], box[1]}, {box[2], box[1]}, {box[0], box[3]}, {box[2], box[3]}} {
		x, y := inv.apply(c[0], c[1])
		if math.IsNaN(x) || x < t.bbox[0]-0.5 || y < t.bbox[1]-0.5 || x > t.bbox[2]+0.5 || y > t.bbox[3]+0.5 {
			return false
		}
	}
	return true
}

// asForms turns each used tile into a form XObject in place, and lists it
// as /PlateTile<obj> under /XObject in every resource dictionary that
// lists patterns.
func asForms(qdf []byte, used map[string]bool) ([]byte, error) {
	var out []byte
	at := 0
	var entries string
	for _, sd := range streamDicts(qdf) {
		if !used[sd.obj] {
			continue
		}
		dict := tileKeys.ReplaceAll(qdf[sd.from:sd.to], nil)
		dict = typePattern.ReplaceAll(dict, []byte("/Subtype /Form\n  /Type /XObject"))
		out = append(append(out, qdf[at:sd.from]...), dict...)
		at = sd.to
		entries += " /PlateTile" + sd.obj + " " + sd.obj + " 0 R"
	}
	out = append(out, qdf[at:]...)
	hasPatterns := func(qdf []byte, res int) bool { return keyIn(qdf, res, "/Pattern") >= 0 }
	return withEntries(out, "/XObject", entries, hasPatterns)
}
