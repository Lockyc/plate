package render

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lockyc/plate/internal/chrometest"
	"github.com/lockyc/plate/internal/enginetest"
	"github.com/lockyc/plate/internal/raster"
)

func TestMain(m *testing.M) { chrometest.Main(m) }

func fixturePNG(t *testing.T, w, h int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fixture.png")
	f, _ := os.Create(p)
	png.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h)))
	f.Close()
	return p
}

type env struct {
	chrome, dir, page string // chrome is the log of Chrome's starts
	fake              chrometest.Fake
	stdout, stderr    bytes.Buffer
}

func setup(t *testing.T, fixW, fixH int) *env {
	t.Helper()
	fake := chrometest.Stub(t)
	e := &env{chrome: fake.Launches, fake: fake, dir: t.TempDir()}
	t.Setenv("FIXTURE_PNG", fixturePNG(t, fixW, fixH))
	t.Setenv("FIXTURE_DOM", "<html><body>fine</body></html>")
	t.Setenv("CHROME_EXIT", "0")
	e.page = filepath.Join(e.dir, "page.html")
	os.WriteFile(e.page, []byte("<html></html>"), 0o644)
	enginetest.Stub(t, "pdfinfo", `printf 'Pages: 1\nPage size: %s\n' "${PDF_BOX:-900 x 675 pts}"`)
	enginetest.Stub(t, "pdftotext", `printf '%s' "$PDF_TEXT"`)
	return e
}

func (e *env) run(args ...string) int {
	return Main(context.Background(), args, &e.stdout, &e.stderr)
}

func (e *env) out(name string) string { return filepath.Join(e.dir, name) }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestRenderPNG(t *testing.T) {
	e := setup(t, 200, 100)
	if code := e.run("--size", "100x50", "--scale", "2", "--png", e.out("p.png"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	if d, _ := raster.DPI(e.out("p.png")); d < 191.99 || d > 192.01 {
		t.Errorf("DPI %v, want 192", d)
	}
	calls := enginetest.Calls(t, e.chrome)
	if len(calls) != 1 || e.dumped(t) {
		t.Fatalf("chrome started %d times, dumped the DOM %v; want once without a dump (no --fail-if)", len(calls), e.dumped(t))
	}
	for _, want := range []string{"--hide-scrollbars", "--proxy-bypass-list=<-loopback>"} {
		if !slices.Contains(calls[0], want) {
			t.Errorf("chrome args lack %s: %q", want, calls[0])
		}
	}
	if p := e.call(t, "Emulation.setDeviceMetricsOverride").Params; p["width"] != 100.0 || p["height"] != 50.0 || p["deviceScaleFactor"] != 2.0 {
		t.Errorf("viewport %v, want 100x50 at scale 2", p)
	}
	if p := e.call(t, "Emulation.setVirtualTimePolicy").Params; p["budget"] != 5000.0 || p["policy"] != "pauseIfNetworkFetchesPending" {
		t.Errorf("virtual time %v, want a 5000 ms budget paused on fetches", p)
	}
	for _, a := range calls[0] {
		if strings.HasPrefix(a, "--user-data-dir") {
			t.Error("--user-data-dir passed; headless Chrome hangs after the shot with it")
		}
	}
}

func TestRenderFractionalScale(t *testing.T) {
	e := setup(t, 1200, 150)
	if code := e.run("--size", "800x100", "--scale", "1.5", "--png", e.out("p.png"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	if d, _ := raster.DPI(e.out("p.png")); d < 143.99 || d > 144.01 {
		t.Errorf("DPI %v, want 144", d)
	}
}

func TestRenderRefusesBeyondVerified(t *testing.T) {
	e := setup(t, 1, 1)
	stale := e.out("p.png")
	os.WriteFile(stale, []byte("stale"), 0o644)
	if code := e.run("--size", "8200x8200", "--scale", "2", "--png", stale, e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(e.stderr.String(), "MP") {
		t.Errorf("stderr %q", e.stderr.String())
	}
	if exists(stale) {
		t.Error("stale output survived a refused render")
	}
	if len(enginetest.Calls(t, e.chrome)) != 0 {
		t.Error("chrome ran for a refused render")
	}
}

func TestRenderWrongSizeFails(t *testing.T) {
	e := setup(t, 100, 100)
	if code := e.run("--size", "100x50", "--scale", "2", "--png", e.out("p.png"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(e.stderr.String(), "rendered 100x100, expected 200x100") || exists(e.out("p.png")) {
		t.Errorf("stderr %q, file left: %v", e.stderr.String(), exists(e.out("p.png")))
	}
	// The PNG is checked under a temporary name; the error names the file
	// asked for.
	if s := e.stderr.String(); !strings.Contains(s, e.out("p.png")+": ") || strings.Contains(s, ".plate-") {
		t.Errorf("stderr %q does not name %s, or names the temporary file", s, e.out("p.png"))
	}
}

func TestRenderKilledChromeLeavesNothing(t *testing.T) {
	e := setup(t, 200, 100)
	t.Setenv("CHROME_EXIT", "144")
	if code := e.run("--size", "100x50", "--scale", "2", "--png", e.out("p.png"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if exists(e.out("p.png")) {
		t.Error("output of a killed Chrome survived")
	}
}

func TestRenderNoOutput(t *testing.T) {
	e := setup(t, 200, 100)
	t.Setenv("FIXTURE_PNG", "")
	if code := e.run("--size", "100x50", "--scale", "2", "--png", e.out("p.png"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if s := e.stderr.String(); !strings.Contains(s, "produced no output at "+e.out("p.png")) || strings.Contains(s, ".plate-") {
		t.Errorf("stderr %q", s)
	}
}

func TestRenderFailIfDOM(t *testing.T) {
	e := setup(t, 200, 100)
	t.Setenv("FIXTURE_DOM", `<p data-source-error>could not be read</p>`)
	if code := e.run("--size", "100x50", "--scale", "2", "--fail-if", "could not be read", "--png", e.out("p.png"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(e.stderr.String(), `"could not be read"`) || exists(e.out("p.png")) {
		t.Errorf("stderr %q", e.stderr.String())
	}
	if n := len(enginetest.Calls(t, e.chrome)); n != 1 || !e.dumped(t) {
		t.Errorf("chrome started %d times, dumped the DOM %v; want one screenshot that also dumps the DOM", n, e.dumped(t))
	}
}

func TestRenderPDF(t *testing.T) {
	e := setup(t, 1, 1)
	if code := e.run("--size", "1200x900", "--pdf", e.out("p.pdf"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	p := e.call(t, "Page.printToPDF").Params
	if p["displayHeaderFooter"] != false || p["printBackground"] != true || p["preferCSSPageSize"] != true {
		t.Errorf("printed with %v, want backgrounds and the page's @page size, without header and footer", p)
	}
}

// TestCaptureWaitsForSettle: every capture, screenshot, print or DOM, is
// taken once the page has nothing pending and has been painted since.
func TestCaptureWaitsForSettle(t *testing.T) {
	for name, c := range map[string]struct {
		args    []string
		capture string
	}{
		"png":  {[]string{"--size", "100x50", "--scale", "2", "--png"}, "Page.captureScreenshot"},
		"pdf":  {[]string{"--pdf"}, "Page.printToPDF"},
		"html": {[]string{"--html"}, "Runtime.evaluate"},
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t, 200, 100)
			t.Setenv("PDF_BOX", "75 x 37.5 pts")
			if code := e.run(append(c.args, e.out("p."+name), e.page)...); code != 0 {
				t.Fatalf("code %d: %s", code, e.stderr.String())
			}
			var order []string
			for _, call := range e.fake.Calls(t) {
				expr, _ := call.Params["expression"].(string)
				switch {
				case call.Method == "Page.navigate", call.Method == "Emulation.setVirtualTimePolicy":
					order = append(order, call.Method)
				case strings.Contains(expr, "__plateSettle.pending"):
					order = append(order, "pending")
				case strings.Contains(expr, "__plateSettle.painted"):
					order = append(order, "painted")
				case call.Method == c.capture && (c.capture != "Runtime.evaluate" || strings.Contains(expr, "outerHTML")):
					order = append(order, "capture")
				}
			}
			want := []string{"Page.navigate", "Emulation.setVirtualTimePolicy", "pending", "painted", "pending", "capture"}
			if !slices.Equal(order, want) {
				t.Errorf("calls %q, want %q", order, want)
			}
			var sources []any
			for _, c := range e.fake.Calls(t) {
				if c.Method == "Page.addScriptToEvaluateOnNewDocument" {
					sources = append(sources, c.Params["source"])
				}
			}
			if !slices.Contains(sources, any(SettleJS)) || !slices.Contains(sources, any(errorsJS)) {
				t.Error("settle.js and the error recorder were not both added to every document")
			}
		})
	}
}

// TestRenderRefusesUnsettledPage: a page still loading something once the
// budget has run fails, naming what, and leaves no output.
func TestRenderRefusesUnsettledPage(t *testing.T) {
	e := setup(t, 200, 100)
	t.Setenv("FIXTURE_PENDING", "fonts,img /late.png")
	if code := e.run("--budget", "50", "--size", "100x50", "--scale", "2", "--png", e.out("p.png"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if s := e.stderr.String(); !strings.Contains(s, "page not settled after 50 ms: fonts, img /late.png") {
		t.Errorf("stderr %q", s)
	}
	if exists(e.out("p.png")) {
		t.Error("an unsettled page's screenshot was written")
	}
}

func TestRenderPDFPageMismatch(t *testing.T) {
	e := setup(t, 1, 1)
	t.Setenv("PDF_BOX", "612 x 792 pts (letter)")
	if code := e.run("--size", "1200x900", "--pdf", e.out("p.pdf"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(e.stderr.String(), "@page") || exists(e.out("p.pdf")) {
		t.Errorf("stderr %q", e.stderr.String())
	}
}

// A named @page sizes one page apart from the first.
func TestRenderPDFLaterPageMismatch(t *testing.T) {
	e := setup(t, 1, 1)
	enginetest.Stub(t, "pdfinfo", `printf 'Pages: 2\nPage size: 900 x 675 pts\nPage    1 size: 900 x 675 pts\nPage    2 size: 612 x 792 pts\n'`)
	if code := e.run("--size", "1200x900", "--pdf", e.out("p.pdf"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(e.stderr.String(), "PDF page 2 is 612x792 pt") || exists(e.out("p.pdf")) {
		t.Errorf("stderr %q", e.stderr.String())
	}
}

func TestRenderPDFFailIf(t *testing.T) {
	e := setup(t, 1, 1)
	t.Setenv("PDF_TEXT", "Lot 4 nothing matches")
	if code := e.run("--fail-if", "nothing matches", "--pdf", e.out("p.pdf"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if exists(e.out("p.pdf")) {
		t.Error("sentinel PDF survived")
	}
}

func TestRenderPDFWarnsOffGrid(t *testing.T) {
	e := setup(t, 1, 1)
	t.Setenv("PDF_BOX", "903 x 675 pts")
	if code := e.run("--size", "1204x900", "--pdf", e.out("p.pdf"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	if !strings.Contains(e.stderr.String(), "multiples of 8") {
		t.Errorf("no warning: %q", e.stderr.String())
	}
}

func TestRenderUsage(t *testing.T) {
	e := setup(t, 1, 1)
	for _, args := range [][]string{
		{e.page},
		{"--png", e.out("p.png"), e.page},
		{"--size", "0x5", "--png", e.out("p.png"), e.page},
		{"--size", "100x50", "--scale", "0", "--png", e.out("p.png"), e.page},
	} {
		if code := e.run(args...); code != 2 {
			t.Errorf("%q: code %d, want 2", args, code)
		}
	}
}

func TestRenderRefusesPageAsOutput(t *testing.T) {
	for _, flag := range []string{"--png", "--pdf"} {
		e := setup(t, 1, 1)
		if code := e.run("--size", "100x50", flag, e.page, e.page); code != 1 {
			t.Fatalf("%s: code %d", flag, code)
		}
		if b, err := os.ReadFile(e.page); err != nil || string(b) != "<html></html>" {
			t.Errorf("%s: page destroyed: %q %v", flag, b, err)
		}
		if len(enginetest.Calls(t, e.chrome)) != 0 {
			t.Errorf("%s: chrome ran", flag)
		}
	}
}

func TestRenderBadScale(t *testing.T) {
	e := setup(t, 1, 1)
	for _, sc := range []string{"NaN", "Inf", "1e30"} {
		code := e.run("--size", "100x50", "--scale", sc, "--png", e.out("p.png"), e.page)
		want := 2
		if sc == "1e30" {
			want = 1
		}
		if code != want {
			t.Errorf("--scale %s: code %d, want %d", sc, code, want)
		}
	}
	if len(enginetest.Calls(t, e.chrome)) != 0 {
		t.Error("chrome ran")
	}
}

func TestRenderSameOutputPath(t *testing.T) {
	e := setup(t, 1, 1)
	if code := e.run("--size", "100x50", "--png", e.out("x"), "--pdf", e.out("x"), e.page); code != 2 {
		t.Errorf("code %d, want 2", code)
	}
}

func TestPageURLEscapes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a b#c%d")
	os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "page.html")
	os.WriteFile(p, nil, 0o644)
	got, _, _, err := pageURL(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "file:///") || !strings.Contains(got, "a%20b%23c%25d/page.html") {
		t.Errorf("pageURL = %q", got)
	}
	if u, l, _, _ := pageURL("https://example.org/x"); l != "" || u != "https://example.org/x" {
		t.Errorf("https URL rewritten to %q", u)
	}
	if _, _, _, err := pageURL(filepath.Join(t.TempDir(), "missing.html")); err == nil {
		t.Error("missing page accepted")
	}
	if u, l, _, err := pageURL(got); err != nil || l != p {
		t.Errorf("file URL to an existing page: %q, %q, %v", u, l, err)
	}
	// The proxy records the cleaned path it served; the cache looks the
	// page up by this one.
	dotted := (&url.URL{Scheme: "file", Path: filepath.ToSlash(dir) + "/./x/../page.html"}).String()
	if _, l, _, err := pageURL(dotted); err != nil || l != p {
		t.Errorf("non-canonical file URL: local %q, %v; want %q", l, err, p)
	}
	missing := (&url.URL{Scheme: "file", Path: filepath.Join(t.TempDir(), "typo.html")}).String()
	if _, _, _, err := pageURL(missing); err == nil {
		t.Error("file URL to a missing page accepted")
	}
}

func TestRenderSameOutputPathSpelledDifferently(t *testing.T) {
	e := setup(t, 1, 1)
	t.Chdir(e.dir)
	if code := e.run("--size", "100x50", "--png", "./x", "--pdf", "x", e.page); code != 2 {
		t.Errorf("code %d, want 2", code)
	}
}

func TestHTMLWritesSettledDOM(t *testing.T) {
	e := setup(t, 100, 50)
	t.Setenv("FIXTURE_DOM", "<html><body>quoted</body></html>")
	if code := e.run("--html", e.out("p.html"), e.page); code != 0 {
		t.Fatalf("exit %d: %s", code, e.stderr.String())
	}
	got, _ := os.ReadFile(e.out("p.html"))
	if string(got) != "<html><body>quoted</body></html>" {
		t.Errorf("html = %q", got)
	}
}

func TestHTMLIgnoresChromeExitWhenPageComplete(t *testing.T) {
	e := setup(t, 100, 50)
	t.Setenv("CHROME_EXIT", "2")
	if code := e.run("--html", e.out("p.html"), e.page); code != 0 {
		t.Fatalf("exit %d, want 0 for a complete page: %s", code, e.stderr.String())
	}
}

func TestHTMLRefusesTruncatedPage(t *testing.T) {
	e := setup(t, 100, 50)
	t.Setenv("FIXTURE_DOM", "<html><body>cut sh")
	if code := e.run("--html", e.out("p.html"), e.page); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if exists(e.out("p.html")) {
		t.Error("truncated page left on disk")
	}
}

func TestHTMLFailIf(t *testing.T) {
	e := setup(t, 100, 50)
	t.Setenv("FIXTURE_DOM", "<html><body>QUOTE FAILED: x</body></html>")
	if code := e.run("--fail-if", "QUOTE FAILED", "--html", e.out("p.html"), e.page); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if exists(e.out("p.html")) {
		t.Error("page with a sentinel left on disk")
	}
}

func TestRenderTransparent(t *testing.T) {
	e := setup(t, 200, 100)
	if code := e.run("--size", "100x50", "--scale", "2", "--transparent", "--png", e.out("p.png"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	if n := len(enginetest.Calls(t, e.chrome)); n != 1 || !e.transparent(t) {
		t.Fatalf("chrome started %d times, transparent %v; want once with a transparent default background", n, e.transparent(t))
	}
}

func TestRenderOpaqueByDefault(t *testing.T) {
	e := setup(t, 200, 100)
	if code := e.run("--size", "100x50", "--scale", "2", "--png", e.out("p.png"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	if slices.Contains(e.fake.Methods(t), "Emulation.setDefaultBackgroundColorOverride") {
		t.Error("chrome's background overridden without --transparent")
	}
}

// transparent reports whether Chrome was given a transparent default
// background.
func (e *env) transparent(t *testing.T) bool {
	t.Helper()
	for _, c := range e.fake.Calls(t) {
		if c.Method == "Emulation.setDefaultBackgroundColorOverride" {
			col, _ := c.Params["color"].(map[string]any)
			return col["a"] == 0.0
		}
	}
	return false
}

// dumped reports whether the page's DOM was read.
func (e *env) dumped(t *testing.T) bool {
	t.Helper()
	for _, c := range e.fake.Calls(t) {
		if expr, _ := c.Params["expression"].(string); strings.Contains(expr, "outerHTML") {
			return true
		}
	}
	return false
}

// call is the first protocol call to method.
func (e *env) call(t *testing.T, method string) chrometest.Call {
	t.Helper()
	for _, c := range e.fake.Calls(t) {
		if c.Method == method {
			return c
		}
	}
	t.Fatalf("no %s call in %q", method, e.fake.Methods(t))
	return chrometest.Call{}
}

func TestRenderTransparentRefusesOpaqueResult(t *testing.T) {
	e := setup(t, 200, 100)
	p := filepath.Join(t.TempDir(), "opaque.png")
	f, _ := os.Create(p)
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	png.Encode(f, img)
	f.Close()
	t.Setenv("FIXTURE_PNG", p)
	if code := e.run("--size", "100x50", "--scale", "2", "--transparent", "--png", e.out("p.png"), e.page); code != 1 {
		t.Fatalf("code %d, want 1", code)
	}
	if !strings.Contains(e.stderr.String(), "alpha") || exists(e.out("p.png")) {
		t.Errorf("stderr %q, file left: %v", e.stderr.String(), exists(e.out("p.png")))
	}
}

func TestRenderTransparentNeedsPNG(t *testing.T) {
	e := setup(t, 1, 1)
	for _, args := range [][]string{
		{"--transparent", "--pdf", e.out("p.pdf"), e.page},
		{"--transparent", "--html", e.out("p.html"), e.page},
	} {
		if code := e.run(args...); code != 2 {
			t.Errorf("%q: code %d, want 2", args, code)
		}
	}
	if !strings.Contains(e.stderr.String(), "--transparent") {
		t.Errorf("stderr %q", e.stderr.String())
	}
	if len(enginetest.Calls(t, e.chrome)) != 0 {
		t.Error("chrome ran")
	}
}

func chromeArgs(t *testing.T, e *env) []string {
	t.Helper()
	calls := enginetest.Calls(t, e.chrome)
	if len(calls) == 0 {
		t.Fatal("chrome never ran")
	}
	return calls[0]
}

func TestRenderLoadsRecorded(t *testing.T) {
	e := setup(t, 1, 1)
	css := filepath.Join(e.dir, "a.css")
	os.WriteFile(css, []byte("body{}"), 0o644)
	t.Setenv("FIXTURE_LOADS", css+" "+filepath.Join(e.dir, "nope.js"))
	u, local, query, err := pageURL(e.page)
	if err != nil {
		t.Fatal(err)
	}
	j := job{local: local, pdf: e.out("p.pdf"), scale: 1, budget: DefaultBudget, warn: &e.stderr}
	got, _, err := loadPage(context.Background(), u, local, query, j.run)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(slices.Sorted(maps.Keys(got.Files)), []string{css, e.page}) || !slices.Equal(got.Missing, []string{filepath.Join(e.dir, "nope.js")}) {
		t.Errorf("loads = %+v", got)
	}
}

func TestRenderLoadsRealPathOfAwkwardDir(t *testing.T) {
	e := setup(t, 1, 1)
	dir := filepath.Join(e.dir, "a b%c")
	os.MkdirAll(dir, 0o755)
	page := filepath.Join(dir, "page.html")
	css := filepath.Join(dir, "x.css")
	os.WriteFile(page, []byte("<html></html>"), 0o644)
	os.WriteFile(css, []byte("body{}"), 0o644)
	t.Setenv("FIXTURE_LOADS", "/"+strings.TrimPrefix((&url.URL{Path: css}).EscapedPath(), "/"))
	u, local, query, err := pageURL(page)
	if err != nil {
		t.Fatal(err)
	}
	j := job{local: local, pdf: e.out("p.pdf"), scale: 1, budget: DefaultBudget, warn: &e.stderr}
	got, _, err := loadPage(context.Background(), u, local, query, j.run)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(slices.Sorted(maps.Keys(got.Files)), []string{page, css}) || len(got.Missing) != 0 {
		t.Errorf("loads = %+v, want Files [%s %s]", got, page, css)
	}
}

func TestRenderNoFileAccessFlag(t *testing.T) {
	e := setup(t, 1, 1)
	if code := e.run("--pdf", e.out("p.pdf"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	args := chromeArgs(t, e)
	if !slices.Contains(args, "--proxy-bypass-list=<-loopback>") {
		t.Errorf("no proxy bypass list: %q", args)
	}
	if !slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--proxy-server=http://127.0.0.1:") }) {
		t.Errorf("no proxy server: %q", args)
	}
	if slices.Contains(args, "--allow-file-access-from-files") {
		t.Errorf("file access flag still passed: %q", args)
	}
}

func TestRenderPDFFailIfReadsDOM(t *testing.T) {
	e := setup(t, 1, 1)
	t.Setenv("FIXTURE_DOM", `<html><p data-source-error="yes">x</p></html>`)
	t.Setenv("PDF_TEXT", "fine")
	if code := e.run("--pdf", e.out("p.pdf"), "--fail-if", `data-source-error="yes"`, e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if !strings.Contains(e.stderr.String(), `data-source-error=\"yes\"`) || exists(e.out("p.pdf")) {
		t.Errorf("stderr %q, pdf left: %v", e.stderr.String(), exists(e.out("p.pdf")))
	}
	if n := len(enginetest.Calls(t, e.chrome)); n != 1 || !e.dumped(t) {
		t.Errorf("chrome started %d times, dumped the DOM %v; want one print that also dumps the DOM", n, e.dumped(t))
	}
}

// Chrome loads a local page on the run's own random subdomain of plate.invalid.
func TestRenderPageURLIsPlateOrigin(t *testing.T) {
	e := setup(t, 1, 1)
	arg := (&url.URL{Scheme: "file", Path: e.page, RawQuery: "x=1"}).String()
	if code := e.run("--pdf", e.out("p.pdf"), arg); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	last, _ := e.call(t, "Page.navigate").Params["url"].(string)
	u, err := url.Parse(last)
	if err != nil || !strings.HasSuffix(u.Hostname(), ".plate.invalid") || !strings.HasSuffix(last, "page.html?x=1") {
		t.Errorf("page URL = %q", last)
	}
}

func TestRenderRemotePageSkipsProxy(t *testing.T) {
	e := setup(t, 1, 1)
	j := job{pdf: e.out("p.pdf"), scale: 1, budget: DefaultBudget, warn: &e.stderr}
	got, _, err := loadPage(context.Background(), "https://example.org/x", "", "", j.run)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files)+len(got.Missing)+len(got.External) != 0 {
		t.Errorf("loads = %+v", got)
	}
	for _, a := range chromeArgs(t, e) {
		if strings.HasPrefix(a, "--proxy") {
			t.Errorf("remote page given %s", a)
		}
	}
}

// magickStub is ImageMagick writing its last argument.
const magickStub = `for a in "$@"; do out=$a; done; printf jpeg > "$out"`

func TestRenderJPEGOnly(t *testing.T) {
	e := setup(t, 100, 50)
	magick := enginetest.Stub(t, "magick", magickStub)
	if code := e.run("--size", "100x50", "--jpeg", e.out("p.jpg"), "--quality", "88", e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	calls := enginetest.Calls(t, magick)
	if len(calls) != 1 || len(calls[0]) != 5 || calls[0][1] != "-strip" || calls[0][2] != "-quality" || calls[0][3] != "88" {
		t.Fatalf("magick calls %q, want <png> -strip -quality 88 <jpg>", calls)
	}
	if got, _ := os.ReadFile(e.out("p.jpg")); string(got) != "jpeg" {
		t.Errorf("p.jpg = %q", got)
	}
	left, _ := filepath.Glob(filepath.Join(e.dir, "*.png"))
	hidden, _ := filepath.Glob(filepath.Join(e.dir, ".plate-*"))
	if len(left)+len(hidden) != 0 {
		t.Errorf("PNG or temp left beside the output: %q %q", left, hidden)
	}
}

func TestRenderJPEGAndPNG(t *testing.T) {
	e := setup(t, 100, 50)
	magick := enginetest.Stub(t, "magick", magickStub)
	if code := e.run("--size", "100x50", "--png", e.out("p.png"), "--jpeg", e.out("p.jpg"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	if n := len(enginetest.Calls(t, e.chrome)); n != 1 {
		t.Errorf("chrome ran %d times, want 1", n)
	}
	if calls := enginetest.Calls(t, magick); len(calls) != 1 || calls[0][3] != "90" {
		t.Errorf("magick calls %q, want quality 90", calls)
	}
	if !exists(e.out("p.png")) || !exists(e.out("p.jpg")) {
		t.Error("an output is missing")
	}
}

func TestRenderQualityRange(t *testing.T) {
	e := setup(t, 1, 1)
	enginetest.Stub(t, "magick", magickStub)
	for _, args := range [][]string{
		{"--size", "100x50", "--jpeg", e.out("p.jpg"), "--quality", "0", e.page},
		{"--size", "100x50", "--jpeg", e.out("p.jpg"), "--quality", "101", e.page},
		{"--size", "100x50", "--png", e.out("p.png"), "--quality", "80", e.page},
		{"--jpeg", e.out("p.jpg"), e.page},
		{"--size", "100x50", "--transparent", "--jpeg", e.out("p.jpg"), e.page},
	} {
		if code := e.run(args...); code != 2 {
			t.Errorf("%q: code %d, want 2", args, code)
		}
	}
	if len(enginetest.Calls(t, e.chrome)) != 0 {
		t.Error("chrome ran")
	}
}

func TestRenderJPEGFailureLeavesNothing(t *testing.T) {
	e := setup(t, 100, 50)
	enginetest.Stub(t, "magick", `echo boom >&2; exit 3`)
	if code := e.run("--size", "100x50", "--jpeg", e.out("p.jpg"), e.page); code != 1 {
		t.Fatalf("code %d", code)
	}
	if strings.Contains(e.stderr.String(), ".plate-") {
		t.Errorf("error names a temp: %s", e.stderr.String())
	}
	if left, _ := filepath.Glob(filepath.Join(e.dir, ".plate-*")); len(left) != 0 || exists(e.out("p.jpg")) {
		t.Errorf("left behind: %q", left)
	}
}

func TestRenderTransparentRefusesJPEG(t *testing.T) {
	e := setup(t, 1, 1)
	enginetest.Stub(t, "magick", magickStub)
	if code := e.run("--size", "100x50", "--transparent", "--png", e.out("p.png"), "--jpeg", e.out("p.jpg"), e.page); code != 2 {
		t.Fatalf("code %d, want 2", code)
	}
	if !strings.Contains(e.stderr.String(), "--transparent can't be combined with --jpeg: a JPEG has no alpha channel") {
		t.Errorf("stderr %q", e.stderr.String())
	}
}

func TestRenderExplicitZeroQualityNeedsJPEG(t *testing.T) {
	e := setup(t, 1, 1)
	if code := e.run("--size", "100x50", "--png", e.out("p.png"), "--quality", "0", e.page); code != 2 {
		t.Errorf("code %d, want 2", code)
	}
}

func TestPNGAlphaIsTransparent(t *testing.T) {
	e := setup(t, 200, 100)
	if err := PNGAlpha(context.Background(), e.page, e.out("a.png"), 100, 50, 2); err != nil {
		t.Fatal(err)
	}
	if !e.transparent(t) {
		t.Error("chrome not given a transparent background")
	}
}

func TestPNGAlphaRefusesOpaqueResult(t *testing.T) {
	e := setup(t, 200, 100)
	p := filepath.Join(t.TempDir(), "opaque.png")
	f, _ := os.Create(p)
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	png.Encode(f, img)
	f.Close()
	t.Setenv("FIXTURE_PNG", p)
	err := PNGAlpha(context.Background(), e.page, e.out("a.png"), 100, 50, 2)
	if err == nil || !strings.Contains(err.Error(), "alpha") || exists(e.out("a.png")) {
		t.Errorf("err %v, file left: %v", err, exists(e.out("a.png")))
	}
}

func TestPixels(t *testing.T) {
	for _, c := range []struct {
		w, h   int
		scale  float64
		pw, ph int
	}{{541, 960, 1, 541, 960}, {540, 961, 2, 1080, 1922}, {3, 5, 1.5, 5, 8}} {
		if pw, ph := Pixels(c.w, c.h, c.scale); pw != c.pw || ph != c.ph {
			t.Errorf("Pixels(%d, %d, %g) = %dx%d, want %dx%d", c.w, c.h, c.scale, pw, ph, c.pw, c.ph)
		}
	}
	for _, scale := range []float64{2, 1e300} {
		if err := CheckSize(10000, 10000, scale); err == nil || !strings.Contains(err.Error(), "verified whole") {
			t.Errorf("CheckSize at scale %g: %v", scale, err)
		}
	}
	if err := CheckSize(16384, 16384, 1); err != nil {
		t.Error(err)
	}
}
