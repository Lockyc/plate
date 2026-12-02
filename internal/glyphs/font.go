package glyphs

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/image/font/sfnt"
)

// fontDirs lists where a family name is looked up, in order.
func fontDirs() []string {
	dirs := []string{"/System/Library/Fonts", "/System/Library/Fonts/Supplemental", "/Library/Fonts"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Library", "Fonts"))
		if runtime.GOOS != "darwin" {
			dirs = append(dirs, filepath.Join(home, ".local", "share", "fonts"), filepath.Join(home, ".fonts"))
		}
	}
	if runtime.GOOS != "darwin" {
		dirs = append(dirs, "/usr/share/fonts", "/usr/local/share/fonts")
	}
	return dirs
}

var fontExts = map[string]bool{".ttf": true, ".otf": true, ".ttc": true, ".otc": true}

// Load resolves spec, a font file path or a family name (or full name such
// as "Arial Bold"), and parses it. Within a .ttc the member that matches is
// used, or the first for a path.
func Load(spec string) (*sfnt.Font, error) {
	if st, err := os.Stat(spec); err == nil && !st.IsDir() {
		data, err := os.ReadFile(spec)
		if err != nil {
			return nil, err
		}
		return firstFont(data, spec)
	}
	return byName(spec, fontDirs())
}

func firstFont(data []byte, label string) (*sfnt.Font, error) {
	c, err := sfnt.ParseCollection(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	f, err := c.Font(0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	return f, nil
}

// byName finds the best match in dirs: a full name equal to want, else the
// family's regular style, else any style of the family.
func byName(want string, dirs []string) (*sfnt.Font, error) {
	var buf sfnt.Buffer
	var family, any *sfnt.Font
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !fontExts[strings.ToLower(filepath.Ext(e.Name()))] {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			c, err := sfnt.ParseCollection(data)
			if err != nil {
				continue
			}
			for i := 0; i < c.NumFonts(); i++ {
				f, err := c.Font(i)
				if err != nil {
					continue
				}
				name := func(id sfnt.NameID) string {
					s, err := f.Name(&buf, id)
					if err != nil {
						return ""
					}
					return s
				}
				if strings.EqualFold(name(sfnt.NameIDFull), want) {
					return f, nil
				}
				if strings.EqualFold(name(sfnt.NameIDFamily), want) {
					switch strings.ToLower(name(sfnt.NameIDSubfamily)) {
					case "regular", "roman", "book", "normal":
						if family == nil {
							family = f
						}
					}
					if any == nil {
						any = f
					}
				}
			}
		}
	}
	if family != nil {
		return family, nil
	}
	if any != nil {
		return any, nil
	}
	return nil, fmt.Errorf("no font file or installed family named %q", want)
}
