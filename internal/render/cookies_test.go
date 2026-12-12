package render

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeCookies(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cookies")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadCookiesJar(t *testing.T) {
	p := writeCookies(t, "# Netscape HTTP Cookie File\n\n"+
		"#HttpOnly_127.0.0.1\tFALSE\t/\tTRUE\t1900000000\tsession\tabc\n"+
		".example.org\tTRUE\t/app\tFALSE\t0\ttheme\tdark\n"+
		"example.org\tFALSE\t/\tTRUE\t0\tid\t42\n")
	got, err := readCookies(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []cookie{
		{Name: "session", Value: "abc", URL: "http://127.0.0.1/", Path: "/", Secure: true, HTTPOnly: true, Expires: 1900000000},
		{Name: "theme", Value: "dark", Domain: ".example.org", Path: "/app"},
		{Name: "id", Value: "42", URL: "https://example.org/", Path: "/", Secure: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestReadCookiesStorageState(t *testing.T) {
	p := writeCookies(t, `{"cookies":[{"name":"s","value":"v","domain":"localhost","path":"/","expires":-1,"httpOnly":true,"secure":true,"sameSite":"Lax"},
		{"name":"d","value":"w","domain":".example.org","path":"/","expires":1900000000,"httpOnly":false,"secure":false,"sameSite":"None"}],"origins":[]}`)
	got, err := readCookies(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []cookie{
		{Name: "s", Value: "v", URL: "http://localhost/", Path: "/", Secure: true, HTTPOnly: true, SameSite: "Lax"},
		{Name: "d", Value: "w", Domain: ".example.org", Path: "/", SameSite: "None", Expires: 1900000000},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestReadCookiesRefusesEmptyAndMalformed(t *testing.T) {
	for name, body := range map[string]string{
		"empty jar":   "# Netscape HTTP Cookie File\n",
		"empty state": `{"cookies":[]}`,
		"short line":  "example.org\tFALSE\t/\n",
		"bad expiry":  "example.org\tFALSE\t/\tFALSE\tsoon\tn\tv\n",
		"broken json": `{"cookies":`,
	} {
		if _, err := readCookies(writeCookies(t, body)); err == nil {
			t.Errorf("%s: read without error", name)
		}
	}
}

func TestRenderSetsCookiesBeforeLoad(t *testing.T) {
	e := setup(t, 100, 50)
	jar := writeCookies(t, "127.0.0.1\tFALSE\t/\tFALSE\t0\tsession\tabc\n")
	if code := e.run("--size", "100x50", "--cookies", jar, "--png", e.out("p.png"), e.page); code != 0 {
		t.Fatalf("code %d: %s", code, e.stderr.String())
	}
	methods := e.fake.Methods(t)
	set, nav := -1, -1
	for i, m := range methods {
		switch m {
		case "Network.setCookies":
			set = i
		case "Page.navigate":
			nav = i
		}
	}
	if set < 0 || nav < 0 || set > nav {
		t.Fatalf("Network.setCookies not called before Page.navigate: %q", methods)
	}
	cs, _ := e.call(t, "Network.setCookies").Params["cookies"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["value"] != "abc" {
		t.Errorf("cookies sent %v", cs)
	}
}

func TestRenderRefusesUnreadableCookies(t *testing.T) {
	e := setup(t, 100, 50)
	if code := e.run("--size", "100x50", "--cookies", e.out("missing"), "--png", e.out("p.png"), e.page); code == 0 {
		t.Fatal("rendered with a missing cookie file")
	}
	if !strings.Contains(e.stderr.String(), "missing") || len(e.fake.Methods(t)) != 0 {
		t.Errorf("stderr %q, chrome calls %q", e.stderr.String(), e.fake.Methods(t))
	}
}
