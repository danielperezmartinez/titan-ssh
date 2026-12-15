//go:build linux

package kwin

import (
	"strings"
	"testing"
)

func TestGeometryScriptQuotesTheUUID(t *testing.T) {
	s := geometryScript(`{a"b}`, Rect{1, 2, 300, 400})
	if !strings.Contains(s, `=== "{a\"b}"`) {
		t.Errorf("uuid not quoted as a JS string: %s", s)
	}
	if !strings.Contains(s, "{x: 1, y: 2, width: 300, height: 400}") {
		t.Errorf("geometry: %s", s)
	}
}

func TestFrameForKeepsTheDecoration(t *testing.T) {
	w := Window{Geometry: Rect{10, 20, 800, 628}, Client: Rect{10, 48, 800, 600}}
	if got := FrameFor(w, 1000, 700); got != (Rect{10, 20, 1000, 728}) {
		t.Errorf("FrameFor = %v", got)
	}
}
