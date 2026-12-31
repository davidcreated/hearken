//go:build tinyasr && cgo

package tinyasr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func modelsDir() string {
	if dir := os.Getenv("HEARKEN_MODELS"); dir != "" {
		return dir
	}
	return "../.tinyasr/models"
}

func loadModels(t *testing.T) *Models {
	t.Helper()
	models, err := LoadDir(modelsDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(models.Close)
	return models
}

func TestTheLinkedLibrarySpeaksThisAPI(t *testing.T) {
	if Version() != APIVersion {
		t.Fatalf("library API %d, bindings %d", Version(), APIVersion)
	}
}

func TestSilenceIsNothingSaid(t *testing.T) {
	models := loadModels(t)
	models.SetThreads(2)
	heard, err := models.Transcribe(make([]float32, 2*SampleRate), Language, Context{Names: []string{"kitchen lights"}})
	if err != nil {
		t.Fatal(err)
	}
	if heard != "" {
		t.Fatalf("heard %q in silence", heard)
	}
}

func TestALanguageTheModelLacksIsAnError(t *testing.T) {
	if _, err := loadModels(t).NewSession("xx", 0); err == nil {
		t.Fatal("want an error")
	}
}

func TestACorruptModelIsAnError(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.tzf")
	if err := os.WriteFile(bad, []byte("not a model"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad, filepath.Join(modelsDir(), VAD.Name)); err == nil {
		t.Fatal("want an error")
	}
}

// TestASpokenCommand runs when HEARKEN_TEST_WAV names a 16 kHz mono
// recording and HEARKEN_TEST_SAY what is said in it. Audio isn't
// committed; see docs/DATA.md.
func TestASpokenCommand(t *testing.T) {
	path, say := os.Getenv("HEARKEN_TEST_WAV"), os.Getenv("HEARKEN_TEST_SAY")
	if path == "" || say == "" {
		t.Skip("set HEARKEN_TEST_WAV and HEARKEN_TEST_SAY")
	}
	recording, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer recording.Close()
	pcm, err := ReadWAV(recording)
	if err != nil {
		t.Fatal(err)
	}
	heard, err := loadModels(t).Transcribe(pcm, Language, Context{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(letters(heard), letters(say)) {
		t.Fatalf("heard %q, want %q", heard, say)
	}
}
