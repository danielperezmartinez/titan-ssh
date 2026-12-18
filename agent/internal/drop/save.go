package drop

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// SaveToDownloads moves paths into the host's downloads folder, each under a
// name nobody uses there yet, and returns that folder.
func SaveToDownloads(paths []string) (string, error) {
	dir, err := DownloadsDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for _, p := range paths {
		if err := os.Rename(p, freeName(dir, filepath.Base(p))); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// freeName is dir/name, or "name (2).ext" and so on if that is taken.
func freeName(dir, name string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	p := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
	}
}

// DownloadsDir is the user's downloads folder: XDG_DOWNLOAD_DIR of
// user-dirs.dirs on Linux, ~/Downloads otherwise.
func DownloadsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		cfg := os.Getenv("XDG_CONFIG_HOME")
		if cfg == "" {
			cfg = filepath.Join(home, ".config")
		}
		if d := xdgDir(filepath.Join(cfg, "user-dirs.dirs"), "XDG_DOWNLOAD_DIR", home); d != "" {
			return d, nil
		}
	}
	return filepath.Join(home, "Downloads"), nil
}

// xdgDir reads key from a user-dirs.dirs file: `KEY="$HOME/Name"`.
func xdgDir(file, key, home string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		v, ok := strings.CutPrefix(line, key+"=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		v = strings.Replace(v, "$HOME", home, 1)
		if !filepath.IsAbs(v) || filepath.Clean(v) == filepath.Clean(home) {
			return ""
		}
		return v
	}
	return ""
}

// MIME types of what a drop offers on Linux.
const (
	MimeURIList = "text/uri-list"
	MimePNG     = "image/png"
)

// TextTypes are the MIME types the text goes as, the best first.
var TextTypes = []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "STRING", "TEXT"}

// Mimes are the MIME types c is offered as: its files as a URI list (and the
// one PNG as itself), and its text.
func (c Content) Mimes() []string {
	var m []string
	if len(c.Paths) > 0 {
		m = append(m, MimeURIList)
	}
	if c.Image != "" {
		m = append(m, MimePNG)
	}
	if c.HasText {
		m = append(m, TextTypes...)
	}
	return m
}

// Data is c as mime, or nil for a type it does not offer.
func (c Content) Data(mime string) []byte {
	switch {
	case mime == MimeURIList:
		var b strings.Builder
		for _, p := range c.Paths {
			b.WriteString(FileURI(p))
			b.WriteString("\r\n")
		}
		return []byte(b.String())
	case mime == MimePNG && c.Image != "":
		data, err := os.ReadFile(c.Image)
		if err != nil {
			return nil
		}
		return data
	case c.HasText:
		for _, t := range TextTypes {
			if t == mime {
				return []byte(c.Text)
			}
		}
	}
	return nil
}

// FileURI is the file: URI of an absolute path.
func FileURI(p string) string {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(p)}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	return u.String()
}
