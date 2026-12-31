package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/davidcreated/hearken"
	"github.com/davidcreated/hearken/tinyasr"
)

const defaultModels = ".tinyasr/models"

func fetchModels(args []string, out io.Writer) error {
	if len(args) == 0 || len(args) > 2 || args[0] != "fetch" {
		return fmt.Errorf("%s", usage)
	}
	dir := defaultModels
	if len(args) == 2 {
		dir = args[1]
	}
	if err := tinyasr.FetchModels(context.Background(), dir); err != nil {
		return err
	}
	for _, file := range tinyasr.ModelFiles {
		fmt.Fprintln(out, filepath.Join(dir, file.Name))
	}
	return nil
}

func transcribeFile(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("transcribe", flag.ContinueOnError)
	homePath := flags.String("home", "", "home JSON file, to bias recognition towards its names and match the command")
	models := flags.String("models", defaultModels, "folder with the TinyASR models (hearken models fetch)")
	wake := flags.String("wake", "", "wake phrase pattern to ignore (a regular expression)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("%s", usage)
	}
	parser, err := hearken.NewParser(*wake)
	if err != nil {
		return fmt.Errorf("--wake: %w", err)
	}
	var home hearken.Home
	if *homePath != "" {
		if home, err = readHome(*homePath); err != nil {
			return err
		}
	}
	recording, err := os.Open(flags.Arg(0))
	if err != nil {
		return err
	}
	defer recording.Close()
	pcm, err := tinyasr.ReadWAV(recording)
	if err != nil {
		return err
	}
	heard, err := recognise(*models, pcm, contextOf(home))
	if err != nil {
		return err
	}
	result := map[string]any{"heard": heard}
	if command, ok := parser.Parse(heard); ok {
		result["command"] = command
		if *homePath != "" {
			result["target"] = describe(hearken.Resolve(command, home))
		}
	}
	return write(out, result)
}

func contextOf(home hearken.Home) tinyasr.Context {
	var c tinyasr.Context
	for _, d := range home.Devices {
		c.Names = append(c.Names, d.Name)
	}
	for _, s := range home.Spaces {
		c.Names = append(c.Names, s.Name)
	}
	for _, m := range home.Modes {
		c.Modes = append(c.Modes, m.Name, m.VoiceName)
	}
	return c
}
