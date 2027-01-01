//go:build !(tinyasr && cgo)

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTranscribeExplainsHowToBuildWithSpeech(t *testing.T) {
	recording := filepath.Join(t.TempDir(), "silence.wav")
	header := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x00\x00\x00\x00")
	if err := os.WriteFile(recording, header, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"transcribe", recording}, &bytes.Buffer{}); !errors.Is(err, errNoSpeech) {
		t.Fatalf("got %v, want the build instructions", err)
	}
}

func TestModelsNeedsFetch(t *testing.T) {
	if err := run([]string{"models", "download"}, &bytes.Buffer{}); err == nil {
		t.Fatal("want the usage")
	}
}
