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
	obj          string
	m            matrix
	bbox         [4]float64
	xstep, ystep float64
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
	stepRe      = func(axis string) *regexp.Regexp { return regexp.MustCompile(`/` + axis + `Step\s+(-?[\d.]+)`) }
	xstepRe     = stepRe("X")
	ystepRe     = stepRe("Y")
	matrixKey   = regexp.MustCompile(`(?s)\s*/Matrix\s*\[[^\]]*\]`)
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
		var steps [2]float64
		if floats(matrixRe, dict, t.m[:]) && floats(bboxRe, dict, t.bbox[:]) &&
			floats(xstepRe, dict, steps[:1]) && floats(ystepRe, dict, steps[1:]) {
			t.xstep, t.ystep = steps[0], steps[1]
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

// maxInstances bounds the draws of one repeating fill; a fill needing more
// stays a pattern.
const maxInstances = 4000

// gstate is the part of the graphics state tileFills follows: the CTM and the
// bounding box, in the stream's own space, of the clip.
type gstate struct {
	ctm  matrix
	clip [4]float64
}

// tileFills rewrites the fills of tiles in the content s, whose visible area
// is shown, noting in used the tiles it drew as forms. A fill of a repeating
// tile draws the form once per cell its visible area meets.
func tileFills(s []byte, shown [4]float64, all map[string]tile, names map[string]string, used map[string]bool) ([]byte, int) {
	type edit struct {
		from, to int
		text     string
	}
	var (
		edits       []edit
		st          = gstate{identity, shown}
		saved       []gstate
		fill        string // the object of the tile the fill colour is
		pathFrom    = -1
		points      [][2]float64 // the path's points, in user space
		bounded     bool         // whether points holds all of them
		pendingClip bool         // W or W* is set for the path
	)
	num := func(b []byte) (float64, bool) {
		v, err := strconv.ParseFloat(string(b), 64)
		return v, err == nil
	}
	// pathBox is the path's bounding box in the stream's space, or everything
	// the stream shows when the path is not bounded.
	pathBox := func() [4]float64 {
		if !bounded || len(points) == 0 {
			return shown
		}
		box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		for _, p := range points {
			x, y := st.ctm.apply(p[0], p[1])
			box = [4]float64{math.Min(box[0], x), math.Min(box[1], y), math.Max(box[2], x), math.Max(box[3], y)}
		}
		return box
	}
	endPath := func() {
		if pendingClip && pathFrom >= 0 {
			st.clip = intersect(st.clip, pathBox())
		}
		pendingClip, pathFrom = false, -1
	}
	scanOps(s, func(op string, args [][]byte, start, end int) {
		switch op {
		case "q":
			saved = append(saved, st)
		case "Q":
			if len(saved) > 0 {
				st, saved = saved[len(saved)-1], saved[:len(saved)-1]
			}
		case "cm":
			var m matrix
			ok := len(args) == 6
			for i := 0; ok && i < 6; i++ {
				m[i], ok = num(args[i])
			}
			if ok {
				st.ctm = m.then(st.ctm)
			} else {
				st.ctm = matrix{math.NaN()}
			}
		case "cs", "sc", "g", "rg", "k":
			fill, pathFrom, pendingClip = "", -1, false
		case "scn":
			fill, pathFrom, pendingClip = "", -1, false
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
		case "W", "W*":
			pendingClip = pathFrom >= 0
		case "n":
			endPath()
		case "f", "F", "f*":
			t, isTile := all[fill]
			inv, invertible := st.ctm.inverse()
			if isTile && pathFrom >= 0 && invertible {
				if cells, ok := instances(t, intersect(intersect(shown, st.clip), pathBox())); ok {
					clip := "W"
					if op == "f*" {
						clip = "W*"
					}
					text := "q\n" + string(s[pathFrom:start]) + clip + " n\n"
					for _, c := range cells {
						text += "q\n" + cmOf(matrix{1, 0, 0, 1, c[0], c[1]}.then(t.m).then(inv)) + "\n/PlateTile" + t.obj + " Do\nQ\n"
					}
					edits = append(edits, edit{pathFrom, end, text + "Q"})
					used[t.obj] = true
				}
			}
			endPath()
		default:
			// Any other operator ends the path or uses it in a way that is
			// not a plain fill.
			pathFrom, pendingClip = -1, false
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

func intersect(a, b [4]float64) [4]float64 {
	return [4]float64{math.Max(a[0], b[0]), math.Max(a[1], b[1]), math.Min(a[2], b[2]), math.Min(a[3], b[3])}
}

// instances is the pattern-space offsets of the cells of tile t that a fill
// showing box (in the stream's space) meets, and false when the tile cannot
// stand in for the fill: cells overlap, or there are more than maxInstances.
// A box with nothing in it needs none.
func instances(t tile, box [4]float64) ([][2]float64, bool) {
	if box[0] >= box[2] || box[1] >= box[3] {
		return nil, true
	}
	inv, ok := t.m.inverse()
	if !ok {
		return nil, false
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, c := range [][2]float64{{box[0], box[1]}, {box[2], box[1]}, {box[0], box[3]}, {box[2], box[3]}} {
		x, y := inv.apply(c[0], c[1])
		if math.IsNaN(x) || math.IsNaN(y) {
			return nil, false
		}
		lo = [2]float64{math.Min(lo[0], x), math.Min(lo[1], y)}
		hi = [2]float64{math.Max(hi[0], x), math.Max(hi[1], y)}
	}
	const eps = 0.5
	bw, bh := t.bbox[2]-t.bbox[0], t.bbox[3]-t.bbox[1]
	cells := func(l, h, b0, b1, step float64) (int, int) {
		return int(math.Ceil((l - b1 - eps) / step)), int(math.Floor((h - b0 + eps) / step))
	}
	if t.xstep < bw-eps || t.ystep < bh-eps || t.xstep <= 0 || t.ystep <= 0 {
		// Overlapping cells draw in an order a form per cell would not keep,
		// unless the one cell is all there is.
		if lo[0] >= t.bbox[0]-eps && hi[0] <= t.bbox[2]+eps && lo[1] >= t.bbox[1]-eps && hi[1] <= t.bbox[3]+eps {
			return [][2]float64{{0, 0}}, true
		}
		return nil, false
	}
	i0, i1 := cells(lo[0], hi[0], t.bbox[0], t.bbox[2], t.xstep)
	j0, j1 := cells(lo[1], hi[1], t.bbox[1], t.bbox[3], t.ystep)
	if n := (i1 - i0 + 1) * (j1 - j0 + 1); n <= 0 || n > maxInstances {
		return nil, n <= 0
	}
	var out [][2]float64
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			out = append(out, [2]float64{float64(i) * t.xstep, float64(j) * t.ystep})
		}
	}
	return out, true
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
		// The form's Matrix is the identity: each draw's cm carries the
		// pattern matrix and the cell's offset.
		dict := tileKeys.ReplaceAll(qdf[sd.from:sd.to], nil)
		if m := matrixKey.FindIndex(dict); m != nil {
			dict = append(append([]byte{}, dict[:m[0]]...), dict[m[1]:]...)
		}
		dict = typePattern.ReplaceAll(dict, []byte("/Subtype /Form\n  /Type /XObject"))
		out = append(append(out, qdf[at:sd.from]...), dict...)
		at = sd.to
		entries += " /PlateTile" + sd.obj + " " + sd.obj + " 0 R"
	}
	out = append(out, qdf[at:]...)
	hasPatterns := func(qdf []byte, res int) bool { return keyIn(qdf, res, "/Pattern") >= 0 }
	return withEntries(out, "/XObject", entries, hasPatterns)
}
