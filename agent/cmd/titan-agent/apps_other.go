//go:build !canary || !linux

package main

import "errors"

// runApps answers that this agent has no --apps mode (ADR-0034): only the
// canary agent on Linux has it for now.
func runApps(string) error {
	return withCode(codeAppsUnsupported, errors.New("this agent has no remote apps mode"))
}
