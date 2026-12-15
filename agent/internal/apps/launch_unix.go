//go:build linux

package apps

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/graphical"
)

// unitSafe is what a desktop id may hold to name a systemd unit as is.
var unitSafe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// Launch starts the app on the user's desktop the way KDE does: as a
// transient app-<id>@<random>.service of the user's systemd, which runs it
// with the graphical session's environment (not the SSH session's) and
// keeps it running when the SSH connection ends. Without a user systemd it
// starts the program itself with the session's display variables. The
// program comes from the host's own desktop entry, never through a shell.
func Launch(app App, s graphical.Session) error {
	args := ExecArgs(app.Exec)
	if len(args) == 0 {
		return fmt.Errorf("apps: %s has no command to run", app.ID)
	}
	if path, err := exec.LookPath("systemd-run"); err == nil {
		id := app.ID
		if !unitSafe.MatchString(id) {
			id = "titan"
		}
		suffix := make([]byte, 8)
		_, _ = rand.Read(suffix)
		unit := "app-" + id + "@titan" + hex.EncodeToString(suffix) + ".service"
		cmd := exec.Command(path, append([]string{"--user", "--quiet", "--collect",
			"--unit=" + unit, "--property=WorkingDirectory=~", "--"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		if !noUserManager.Match(out) {
			return fmt.Errorf("apps: start %s: %w (%s)", app.ID, err, strings.TrimSpace(string(out)))
		}
	}
	return launchDirect(args, s)
}

// noUserManager is what systemd-run says when there is no user manager to
// talk to, as opposed to a unit that failed to start.
var noUserManager = regexp.MustCompile(`(?i)failed to connect to (user )?bus|no medium found`)

func launchDirect(args []string, s graphical.Session) error {
	cmd := exec.Command(args[0], args[1:]...)
	env := os.Environ()
	set := func(k, v string) {
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	set("XDG_RUNTIME_DIR", s.RuntimeDir)
	set("WAYLAND_DISPLAY", s.WaylandDisplay)
	set("DISPLAY", s.Display)
	set("XAUTHORITY", s.Xauthority)
	set("DBUS_SESSION_BUS_ADDRESS", s.DBusAddress)
	set("XDG_CURRENT_DESKTOP", s.Desktop)
	if s.Kind == graphical.Wayland {
		set("XDG_SESSION_TYPE", "wayland")
	}
	cmd.Env = env
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
