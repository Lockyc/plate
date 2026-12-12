package render

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// cookie is one cookie as Network.setCookies takes it. A host-only cookie
// is given by URL, since a domain makes Chrome widen it to subdomains.
type cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	URL      string  `json:"url,omitempty"`
	Domain   string  `json:"domain,omitempty"`
	Path     string  `json:"path,omitempty"`
	Secure   bool    `json:"secure,omitempty"`
	HTTPOnly bool    `json:"httpOnly,omitempty"`
	SameSite string  `json:"sameSite,omitempty"`
	Expires  float64 `json:"expires,omitempty"`
}

// readCookies reads the cookie file at path: a Netscape cookie jar, as
// `curl -c` writes it, or a JSON file with a "cookies" array, as
// Playwright's storageState writes it. A file that holds no cookie is
// refused, since a render that expected a session would otherwise shoot
// the signed-out page.
func readCookies(path string) ([]cookie, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cs []cookie
	if t := bytes.TrimSpace(b); len(t) > 0 && t[0] == '{' {
		cs, err = storageCookies(t)
	} else {
		cs, err = jarCookies(b)
	}
	if err != nil {
		return nil, fmt.Errorf("--cookies %s: %w", path, err)
	}
	if len(cs) == 0 {
		return nil, fmt.Errorf("--cookies %s: no cookies in the file", path)
	}
	return cs, nil
}

// jarCookies parses a Netscape cookie jar: one cookie a line, seven
// tab-separated fields (domain, subdomains, path, secure, expiry, name,
// value). A `#HttpOnly_` prefix on the domain marks an HttpOnly cookie;
// every other line starting `#` is a comment.
func jarCookies(b []byte) ([]cookie, error) {
	var cs []cookie
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimRight(sc.Text(), "\r")
		httpOnly := strings.HasPrefix(line, "#HttpOnly_")
		if httpOnly {
			line = strings.TrimPrefix(line, "#HttpOnly_")
		} else if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 7 {
			return nil, fmt.Errorf("line %d: %d tab-separated fields, want 7", n, len(f))
		}
		exp, err := strconv.ParseFloat(f[4], 64)
		if err != nil {
			return nil, fmt.Errorf("line %d: expiry %q is not a number", n, f[4])
		}
		cs = append(cs, place(cookie{Name: f[5], Value: f[6], Path: f[2], Secure: f[3] == "TRUE", HTTPOnly: httpOnly, Expires: exp},
			f[0], f[1] == "TRUE"))
	}
	return cs, sc.Err()
}

// storageCookies parses the cookies of a Playwright storage state, whose
// domain starts with a dot for a cookie its subdomains share.
func storageCookies(b []byte) ([]cookie, error) {
	var st struct {
		Cookies []struct {
			Name     string  `json:"name"`
			Value    string  `json:"value"`
			Domain   string  `json:"domain"`
			Path     string  `json:"path"`
			Expires  float64 `json:"expires"`
			HTTPOnly bool    `json:"httpOnly"`
			Secure   bool    `json:"secure"`
			SameSite string  `json:"sameSite"`
		} `json:"cookies"`
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	var cs []cookie
	for _, c := range st.Cookies {
		cs = append(cs, place(cookie{Name: c.Name, Value: c.Value, Path: c.Path, Secure: c.Secure, HTTPOnly: c.HTTPOnly,
			SameSite: c.SameSite, Expires: c.Expires}, c.Domain, strings.HasPrefix(c.Domain, ".")))
	}
	return cs, nil
}

// place sets c's domain, or its URL for a host-only cookie, and drops an
// expiry of 0 or below: both formats write a session cookie that way.
func place(c cookie, domain string, subdomains bool) cookie {
	if c.Path == "" {
		c.Path = "/"
	}
	if c.Expires <= 0 {
		c.Expires = 0
	}
	host := strings.TrimPrefix(domain, ".")
	if subdomains {
		c.Domain = "." + host
		return c
	}
	// Chrome binds a cookie to the scheme it was set from, and serves a
	// Secure one over plain http on a loopback host, where dev servers run.
	scheme := "http"
	if c.Secure && !loopback(host) {
		scheme = "https"
	}
	c.URL = scheme + "://" + host + c.Path
	return c
}

// loopback reports whether host names this machine.
func loopback(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasPrefix(host, "127.") || host == "[::1]" || host == "::1"
}
