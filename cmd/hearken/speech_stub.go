//go:build !(tinyasr && cgo)

package main

import (
	"errors"

	"github.com/davidcreated/hearken/tinyasr"
)

var errNoSpeech = errors.New("this hearken was built without speech recognition: " +
	"run scripts/build-tinyasr.sh, then build with -tags tinyasr")

func recognise(string, []float32, tinyasr.Context) (string, error) {
	return "", errNoSpeech
}
