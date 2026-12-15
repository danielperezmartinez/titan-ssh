// Package apps serves a remote apps session (ADR-0034): the windows of the
// apps the client published, each as its own stream of tiles, and the
// client's input aimed at one of them. The compositor side is a Backend
// (internal/kwin on KDE Plasma); this package also reads the host's catalog
// of apps from its desktop entries and starts them.
package apps

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// App is one entry of the host's catalog: a visible desktop entry.
type App struct {
	// ID is the desktop file id without ".desktop" ("org.kde.konsole").
	ID   string `json:"id"`
	Name string `json:"name"`
	// WMClass is StartupWMClass: what the app's windows call themselves when
	// it is not the id ("md.obsidian.Obsidian").
	WMClass string `json:"wmClass,omitempty"`
	// Exec is the entry's command line, field codes included.
	Exec string `json:"-"`
	// Icon is the app's icon file, base64, and its type ("png" or "svg");
	// empty when none was found.
	Icon     string `json:"icon,omitempty"`
	IconType string `json:"iconType,omitempty"`
	iconName string
}

// Matches reports whether a window with this app id and resource name (as
// the compositor reports them) belongs to the app, the way a task manager
// groups windows under launchers.
func (a App) Matches(appID, resource string) bool {
	for _, have := range []string{appID, resource} {
		if have == "" {
			continue
		}
		if strings.EqualFold(have, a.ID) || a.WMClass != "" && strings.EqualFold(have, a.WMClass) {
			return true
		}
	}
	return false
}

// DataDirs is where desktop entries and icons live: $XDG_DATA_HOME, then
// $XDG_DATA_DIRS (with Flatpak's exports, which its profile script adds to
// a login session but not to an SSH one).
func DataDirs(home string) []string {
	var dirs []string
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		dirs = append(dirs, d)
	} else if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "share"))
	}
	sys := os.Getenv("XDG_DATA_DIRS")
	if sys == "" {
		sys = "/usr/local/share:/usr/share"
	}
	for _, d := range strings.Split(sys, ":") {
		if filepath.IsAbs(d) {
			dirs = append(dirs, d)
		}
	}
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "share", "flatpak", "exports", "share"))
	}
	dirs = append(dirs, "/var/lib/flatpak/exports/share")
	return dedupe(dirs)
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// Catalog reads the visible desktop entries under dataDirs, an earlier dir
// hiding the same id in a later one. Icons are not loaded (LoadIcons).
func Catalog(dataDirs []string) []App {
	byID := map[string]App{}
	hidden := map[string]bool{}
	for _, dir := range dataDirs {
		root := filepath.Join(dir, "applications")
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".desktop") {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			id := strings.TrimSuffix(strings.ReplaceAll(rel, string(filepath.Separator), "-"), ".desktop")
			if _, done := byID[id]; done || hidden[id] {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			app, visible := parseEntry(id, data)
			if !visible {
				hidden[id] = true
				return nil
			}
			byID[id] = app
			return nil
		})
	}
	out := make([]App, 0, len(byID))
	for _, a := range byID {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// parseEntry reads the [Desktop Entry] group of a desktop file: visible is
// false for what a launcher would not list (not an application, NoDisplay,
// Hidden, no Exec, or only for other desktops is not checked: the host may
// run several).
func parseEntry(id string, data []byte) (App, bool) {
	app := App{ID: id}
	fields := map[string]string{}
	inMain := false
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			inMain = line == "[Desktop Entry]"
			continue
		}
		if !inMain {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	app.Name = localized(fields, "Name")
	app.WMClass = fields["StartupWMClass"]
	app.Exec = fields["Exec"]
	app.iconName = fields["Icon"]
	visible := fields["Type"] == "Application" && app.Exec != "" && app.Name != "" &&
		!isTrue(fields["NoDisplay"]) && !isTrue(fields["Hidden"])
	return app, visible
}

// localized is key in the user's language when the entry has it.
func localized(fields map[string]string, key string) string {
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		lang := os.Getenv(env)
		if lang == "" {
			continue
		}
		lang, _, _ = strings.Cut(lang, ".")
		lang, _, _ = strings.Cut(lang, "@")
		if v, ok := fields[key+"["+lang+"]"]; ok {
			return v
		}
		short, _, _ := strings.Cut(lang, "_")
		if v, ok := fields[key+"["+short+"]"]; ok {
			return v
		}
		break
	}
	return fields[key]
}

func isTrue(s string) bool { return s == "true" || s == "1" }

// maxIcon bounds an icon file sent in the catalog.
const maxIcon = 256 * 1024

// LoadIcons fills in each app's icon from the icon themes under dataDirs:
// a PNG of 48 to 256 pixels (512 as a last resort) in hicolor or the given theme, else a scalable
// SVG, else /usr/share/pixmaps.
func LoadIcons(apps []App, dataDirs []string, theme string) {
	for i := range apps {
		path, typ := findIcon(apps[i].iconName, dataDirs, theme)
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil || len(data) > maxIcon {
			continue
		}
		apps[i].Icon = base64.StdEncoding.EncodeToString(data)
		apps[i].IconType = typ
	}
}

func findIcon(name string, dataDirs []string, theme string) (string, string) {
	if name == "" {
		return "", ""
	}
	if filepath.IsAbs(name) {
		switch strings.ToLower(filepath.Ext(name)) {
		case ".png":
			return name, "png"
		case ".svg":
			return name, "svg"
		}
		return "", ""
	}
	themes := []string{"hicolor"}
	if theme != "" && theme != "hicolor" {
		themes = []string{theme, "hicolor"}
	}
	for _, size := range []string{"256x256", "128x128", "96x96", "64x64", "48x48", "512x512"} {
		for _, th := range themes {
			for _, dir := range dataDirs {
				p := filepath.Join(dir, "icons", th, size, "apps", name+".png")
				if fileExists(p) {
					return p, "png"
				}
			}
		}
	}
	for _, th := range themes {
		for _, dir := range dataDirs {
			for _, sub := range []string{"scalable/apps", "apps/48", "apps/64", "apps/32"} {
				p := filepath.Join(dir, "icons", th, sub, name+".svg")
				if fileExists(p) {
					return p, "svg"
				}
			}
		}
	}
	for _, ext := range []string{".png", ".svg"} {
		p := filepath.Join("/usr/share/pixmaps", name+ext)
		if fileExists(p) {
			return p, strings.TrimPrefix(ext, ".")
		}
	}
	return "", ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// ExecArgs turns a desktop entry's Exec into the program and its arguments,
// without a shell: quoting as the Desktop Entry spec has it, the file and
// URL field codes dropped (nothing is opened), %i, %c and %k dropped too,
// and %% kept as %. nil when the line cannot be parsed.
func ExecArgs(exec string) []string {
	var (
		args    []string
		cur     strings.Builder
		inQuote bool
		has     bool
	)
	r := []rune(exec)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case inQuote && c == '\\' && i+1 < len(r):
			i++
			cur.WriteRune(r[i])
		case c == '"':
			inQuote = !inQuote
			has = true
		case !inQuote && (c == ' ' || c == '\t'):
			if has {
				args = append(args, cur.String())
				cur.Reset()
				has = false
			}
		case c == '%' && i+1 < len(r):
			i++
			if r[i] == '%' {
				cur.WriteRune('%')
				has = true
			}
			// Any other field code expands to nothing here.
		default:
			cur.WriteRune(c)
			has = true
		}
	}
	if inQuote {
		return nil
	}
	if has {
		args = append(args, cur.String())
	}
	return args
}
