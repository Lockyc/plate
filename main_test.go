package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lockyc/plate/internal/pins"
)

func TestRun(t *testing.T) {
	cases := []struct {
		args     []string
		code     int
		inStdout string
		inStderr string
	}{
		{nil, 2, "", "usage: plate"},
		{[]string{"version"}, 0, version, ""},
		{[]string{"help"}, 0, "usage: plate", ""},
		{[]string{"help"}, 0, "version", ""},
		{[]string{"nope"}, 2, "", `unknown command "nope"`},
	}
	for _, c := range cases {
		var out, errb bytes.Buffer
		if got := run(context.Background(), c.args, &out, &errb); got != c.code {
			t.Errorf("run(%q) = %d, want %d", c.args, got, c.code)
		}
		if !strings.Contains(out.String(), c.inStdout) {
			t.Errorf("run(%q) stdout %q lacks %q", c.args, out.String(), c.inStdout)
		}
		if !strings.Contains(errb.String(), c.inStderr) {
			t.Errorf("run(%q) stderr %q lacks %q", c.args, errb.String(), c.inStderr)
		}
	}
}

func TestEveryCommandIsInUsage(t *testing.T) {
	u := usage()
	for _, c := range commands {
		if !strings.Contains(u, "  "+c.name+" ") {
			t.Errorf("usage lacks %q", c.name)
		}
	}
}

// doctor names an engine's UsedBy as the commands that will not run without
// it, so each entry must be a command plate dispatches.
func TestEngineUsedByNamesCommands(t *testing.T) {
	known := map[string]bool{}
	for _, c := range commands {
		known[c.name] = true
	}
	for _, e := range pins.Engines {
		for _, u := range e.UsedBy {
			if !known[u] {
				t.Errorf("%s: UsedBy names %q, which is not a plate command", e.Name, u)
			}
		}
	}
	chrome, _ := pins.Lookup("chrome-headless-shell")
	for _, want := range []string{"doc", "slides"} {
		if !slices.Contains(chrome.UsedBy, want) {
			t.Errorf("chrome-headless-shell UsedBy %q lacks %q, which renders through Chrome", chrome.UsedBy, want)
		}
	}
	// build renders through render and imposes a 2up target through
	// impose, so whatever either runs, build runs.
	for _, e := range pins.Engines {
		if (slices.Contains(e.UsedBy, "render") || slices.Contains(e.UsedBy, "impose")) && !slices.Contains(e.UsedBy, "build") {
			t.Errorf("%s UsedBy %q lacks build", e.Name, e.UsedBy)
		}
	}
}

// engineImports are the imports through which a command's package runs an
// engine, whichever of its functions they call.
var engineImports = map[string][]string{
	`"github.com/lockyc/plate/internal/ml"`:     {"uv"},
	`"github.com/lockyc/plate/internal/video"`:  {"ffmpeg", "ffprobe"},
	`"github.com/lockyc/plate/internal/frames"`: {"ffmpeg", "ffprobe"},
	`"github.com/lockyc/plate/internal/frame"`:  {"magick"},
	`"github.com/lockyc/plate/internal/render"`: {"chrome-headless-shell"},
	`"github.com/lockyc/plate/internal/cdp"`:    {"chrome-headless-shell"},
	`"github.com/lockyc/plate/internal/sheet"`:  {"qpdf", "pdfinfo"},
	`"github.com/lockyc/plate/internal/pdf"`:    {"pdfinfo"},
}

var engineCall = regexp.MustCompile(`Engine:\s*"([a-z-]+)"`)

// A command whose package runs an engine, directly or through an engineImports
// package, is in that engine's UsedBy, so doctor names it.
func TestEngineUsedByNamesEveryCaller(t *testing.T) {
	for _, c := range commands {
		files, _ := filepath.Glob(filepath.Join("internal", c.name, "*.go"))
		need := map[string]bool{}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for imp, engines := range engineImports {
				if bytes.Contains(b, []byte(imp)) {
					for _, e := range engines {
						need[e] = true
					}
				}
			}
			for _, m := range engineCall.FindAllSubmatch(b, -1) {
				need[string(m[1])] = true
			}
		}
		for e := range need {
			p, ok := pins.Lookup(e)
			if !ok {
				t.Fatalf("no engine %q", e)
			}
			if !slices.Contains(p.UsedBy, c.name) {
				t.Errorf("%s runs %s, whose UsedBy %q lacks it", c.name, e, p.UsedBy)
			}
		}
	}
}

// Help is not a usage error, whether a command has verbs or flags.
// The usage line each command's -h prints is the one source; docs/commands.md's Usage column
// carries each verbatim (with `|` escaped as `\|`).
func TestCommandsDocCarriesEveryUsageLine(t *testing.T) {
	doc, err := os.ReadFile("docs/commands.md")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	verbs := map[string][]string{"clip": {"check", "render"}, "walkthrough": {"check", "render"}, "generate": {"accept"}}
	for _, c := range commands {
		calls := [][]string{{c.name, "-h"}}
		for _, v := range verbs[c.name] {
			calls = append(calls, []string{c.name, v, "-h"})
		}
		for _, args := range calls {
			var out, errb bytes.Buffer
			run(context.Background(), args, &out, &errb)
			for _, l := range synopses(out.String()+errb.String(), c.name) {
				if strings.Contains(l, "<check|render>") {
					continue
				}
				if !bytes.Contains(doc, []byte(strings.ReplaceAll(l, "|", `\|`))) {
					t.Errorf("docs/commands.md lacks %q", l)
				}
			}
		}
	}
}

// synopses are the usage lines in a command's -h output: each line that
// starts "plate ", and each line of the usage block (from "usage: " to the
// first blank line) that starts, unindented, with the command's name, as
// count's second form does, read as "plate <line>".
func synopses(help, name string) []string {
	var out []string
	block := false
	for _, line := range strings.Split(help, "\n") {
		l := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(l, "usage: "):
			block = true
			l = strings.TrimPrefix(l, "usage: ")
		case l == "":
			block = false
		case block && strings.HasPrefix(line, name+" "):
			l = "plate " + l
		}
		// A note after two spaces (diff's "(two images, or two clips…)") is help text, not usage.
		l, _, _ = strings.Cut(l, "  ")
		if strings.HasPrefix(l, "plate ") {
			out = append(out, l)
		}
	}
	return out
}

func TestSynopses(t *testing.T) {
	for _, c := range []struct {
		help, name string
		want       []string
	}{
		{"usage: plate count [--a] <x>\ncount --track <d> [--b]\n\ncount --track is described here.\n  -a\tflag\n",
			"count", []string{"plate count [--a] <x>", "plate count --track <d> [--b]"}},
		{"usage: plate render [--force]\n  -force\n    \trender even when nothing changed\n",
			"render", []string{"plate render [--force]"}},
	} {
		if got := synopses(c.help, c.name); !slices.Equal(got, c.want) {
			t.Errorf("synopses(%q) = %q, want %q", c.help, got, c.want)
		}
	}
}

func TestHelpExitsZero(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, c := range commands {
		var out, errb bytes.Buffer
		if code := run(context.Background(), []string{c.name, "-h"}, &out, &errb); code != 0 {
			t.Errorf("%s -h: code %d, %q", c.name, code, errb.String())
		}
	}
}

func TestSynthesisPolicy(t *testing.T) {
	t.Chdir(t.TempDir())
	os.WriteFile("plate.toml", []byte(`synthesis = "forbid"`), 0o644)
	for _, c := range commands {
		var out, errb bytes.Buffer
		code := run(context.Background(), []string{c.name, "-h"}, &out, &errb)
		forbidden := code == 1 && strings.Contains(errb.String(), "forbid")
		if forbidden != c.synthesises {
			t.Errorf("%s under synthesis = forbid: code %d, %q", c.name, code, errb.String())
		}
	}
	if !strings.Contains(usage(), "upscale    enlarge 4x with DAT (synthesises pixels)") {
		t.Errorf("usage does not mark the synthesising commands:\n%s", usage())
	}
	// A hosted model's image is pixels no source had.
	var errb bytes.Buffer
	if code := run(context.Background(), []string{"generate", "-h"}, &bytes.Buffer{}, &errb); code != 1 || !strings.Contains(errb.String(), "forbid") {
		t.Errorf("generate under synthesis = forbid: code %d, %q", code, errb.String())
	}
}
