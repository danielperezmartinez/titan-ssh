//go:build !linux

package main

import (
	"errors"
	"io"
)

func serveNested(string, string, string) (io.WriteCloser, io.Reader, error) {
	return nil, nil, errors.New("-display needs Linux")
}

func listenNested(string, string, string, string) error { return errors.New("-listen needs Linux") }
