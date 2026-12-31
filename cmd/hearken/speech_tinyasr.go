//go:build tinyasr && cgo

package main

import "github.com/davidcreated/hearken/tinyasr"

func recognise(modelsDir string, pcm []float32, c tinyasr.Context) (string, error) {
	models, err := tinyasr.LoadDir(modelsDir)
	if err != nil {
		return "", err
	}
	defer models.Close()
	return models.Transcribe(pcm, tinyasr.Language, c)
}
