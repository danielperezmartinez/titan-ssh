package apps

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExecArgs(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"/usr/bin/obsidian %U", []string{"/usr/bin/obsidian"}},
		{"konsole --new-tab", []string{"konsole", "--new-tab"}},
		{`"/opt/My App/run" --name "a \"b\"" 100%%`, []string{"/opt/My App/run", "--name", `a "b"`, "100%"}},
		{"app %f %i %c %k", []string{"app"}},
		{`"unterminated`, nil},
		{"", nil},
	} {
		if got := ExecArgs(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("ExecArgs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMatchesByIDOrWMClass(t *testing.T) {
	obsidian := App{ID: "obsidian", WMClass: "md.obsidian.Obsidian"}
	if !obsidian.Matches("md.obsidian.Obsidian", "electron") {
		t.Error("Obsidian's window by WMClass")
	}
	konsole := App{ID: "org.kde.konsole", WMClass: "konsole"}
	if !konsole.Matches("org.kde.konsole", "konsole") || !konsole.Matches("", "Konsole") {
		t.Error("Konsole's window")
	}
	if konsole.Matches("org.kde.dolphin", "dolphin") || (App{ID: "x"}).Matches("", "") {
		t.Error("a window of another app")
	}
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCatalog(t *testing.T) {
	t.Setenv("LANG", "es_ES.UTF-8")
	user, sys := t.TempDir(), t.TempDir()
	write(t, filepath.Join(sys, "applications", "org.kde.konsole.desktop"),
		"[Desktop Entry]\nType=Application\nName=Konsole\nName[es]=Konsola\nExec=konsole\nIcon=term\nStartupWMClass=konsole\n"+
			"[Desktop Action NewTab]\nName=Nueva pestaña\nExec=konsole --new-tab\n")
	write(t, filepath.Join(sys, "applications", "hidden.desktop"), "[Desktop Entry]\nType=Application\nName=H\nExec=h\nNoDisplay=true\n")
	write(t, filepath.Join(sys, "applications", "link.desktop"), "[Desktop Entry]\nType=Link\nName=L\nURL=x\n")
	write(t, filepath.Join(sys, "applications", "kde", "sub.desktop"), "[Desktop Entry]\nType=Application\nName=Sub\nExec=sub\n")
	// The user's entry hides the system one with the same id.
	write(t, filepath.Join(user, "applications", "hidden.desktop"), "[Desktop Entry]\nType=Application\nName=Mine\nExec=mine\n")
	write(t, filepath.Join(sys, "icons", "hicolor", "48x48", "apps", "term.png"), "PNG")

	apps := Catalog([]string{user, sys})
	LoadIcons(apps, []string{user, sys}, "")
	got := map[string]App{}
	for _, a := range apps {
		got[a.ID] = a
	}
	if len(apps) != 3 || got["hidden"].Name != "Mine" || got["kde-sub"].Exec != "sub" {
		t.Fatalf("catalog = %+v", apps)
	}
	k := got["org.kde.konsole"]
	if k.Name != "Konsola" || k.WMClass != "konsole" || k.Exec != "konsole" || k.IconType != "png" || k.Icon != "UE5H" {
		t.Errorf("konsole = %+v", k)
	}
}
