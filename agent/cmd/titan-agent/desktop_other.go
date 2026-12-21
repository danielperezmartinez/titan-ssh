//go:build !windows

package main

import (
	"errors"
	sharedclip "github.com/danielperezmartinez/titan-ssh/agent/internal/clip"

	"github.com/danielperezmartinez/titan-ssh/agent/internal/screen"
)

// Outside Windows there is no desktop helper yet: X11 and Wayland get their
// own injectors in their tasks (ADR-0016 §5).
const desktopSupported = false

func desktopSession() int { return 0 }

func launchDesktop(string) error {
	return withCode(codeInputUnsupported, errors.New("the mouse pad only supports Windows destinations for now"))
}

func startProgram(runRequest) (int, error) {
	return 0, errors.New("--desktop-run only supports Windows destinations for now")
}

func desktopTaskExists(string) bool  { return false }
func deleteDesktopTask(string) error { return nil }

func openDesktopScreen() (screen.Capturer, func(), error) {
	return nil, nil, withCode(codeScreenUnsupported, errors.New("no desktop helper serves the remote desktop on this system"))
}

// helperClipboard: there is no desktop helper here.
func helperClipboard() (sharedclip.Backend, func()) { return nil, func() {} }
