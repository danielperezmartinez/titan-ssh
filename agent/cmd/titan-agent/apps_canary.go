//go:build canary && linux

package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/apps"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/graphical"
	"github.com/danielperezmartinez/titan-ssh/agent/internal/kwin"
)

// runApps is the --apps mode (ADR-0034): only in the canary agent while the
// session type is experimental. The first backend is KDE Plasma on Wayland.
func runApps(stateDir string) error {
	if err := ensureStateDir(stateDir); err != nil {
		return withCode(codeStateDir, err)
	}
	s, err := findDesktop()
	if err != nil {
		return err
	}
	if s.Kind != graphical.Wayland || s.Family() != graphical.FamilyKDE {
		return withCode(codeAppsUnsupported, errors.New("remote apps do not support "+s.Describe()+" yet"))
	}
	b, err := apps.NewKDE(s, stateDir, appName())
	if errors.Is(err, kwin.ErrUnsupported) {
		return withCode(codeAppsUnsupported, err)
	}
	if err != nil {
		return withCode(codeScreenCapture, err)
	}
	defer b.Close()
	if os.Getenv("TITAN_AGENT_DEBUG") != "" {
		apps.Debugf = func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }
	}
	return apps.Serve(stdio(), b, apps.Options{DropDir: dropDir()})
}
