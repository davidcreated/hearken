//go:build tinyasr && cgo

package tinyasr

/*
#cgo CFLAGS: -I${SRCDIR}/include
#cgo LDFLAGS: -ltinyasr
#include <stdlib.h>
#include "tinyasr.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"
)

// APIVersion is the TinyASR C API these bindings were written for.
const APIVersion = 10

const errorLength = 512

// Version is the API version of the TinyASR library linked in.
func Version() uint32 { return uint32(C.tinyasr_version()) }

// Models are loaded TinyASR models. They can serve several sessions, but a
// Session itself is not safe for concurrent use.
type Models struct{ m *C.tinyasr_models }

// LoadDir loads the pinned Recognizer and VAD from dir, as FetchModels
// leaves them.
func LoadDir(dir string) (*Models, error) {
	return Load(filepath.Join(dir, Recognizer.Name), filepath.Join(dir, VAD.Name))
}

// Load loads a recogniser model and the Silero VAD. TinyASR checks the
// files as it loads them, so a corrupt or mismatched file is an error.
func Load(recognizerPath, vadPath string) (*Models, error) {
	if v := Version(); v != APIVersion {
		return nil, fmt.Errorf("tinyasr: the library speaks API %d, these bindings %d", v, APIVersion)
	}
	for _, path := range []string{recognizerPath, vadPath} {
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("tinyasr: %w (run: hearken models fetch)", err)
		}
	}
	asr, vad := C.CString(recognizerPath), C.CString(vadPath)
	defer C.free(unsafe.Pointer(asr))
	defer C.free(unsafe.Pointer(vad))
	buf := (*C.char)(C.calloc(errorLength, 1))
	defer C.free(unsafe.Pointer(buf))
	m := C.tinyasr_load_file(asr, vad, buf, errorLength)
	if m == nil {
		return nil, fmt.Errorf("tinyasr: %s", C.GoString(buf))
	}
	return &Models{m: m}, nil
}

// SetThreads sets how many threads decoding uses. TinyASR suggests the
// cores of the fastest cluster; two is a good start on a phone.
func (m *Models) SetThreads(n int) { C.tinyasr_set_threads(m.m, C.uint32_t(n)) }

// Close frees the models. Close every session first.
func (m *Models) Close() {
	C.tinyasr_free(m.m)
	m.m = nil
}

// Session recognises one stream of live audio.
type Session struct{ s *C.tinyasr_session }

// NewSession starts recognising lang, a language the model has. beam is
// the width of the full-context passes: 0 for the default, 1 for greedy.
func (m *Models) NewSession(lang string, beam int) (*Session, error) {
	code := C.CString(lang)
	defer C.free(unsafe.Pointer(code))
	buf := (*C.char)(C.calloc(errorLength, 1))
	defer C.free(unsafe.Pointer(buf))
	s := C.tinyasr_session_new(m.m, code, nil, C.uint32_t(beam), 0, buf, errorLength)
	if s == nil {
		return nil, fmt.Errorf("tinyasr: %s", C.GoString(buf))
	}
	return &Session{s: s}, nil
}

// SetContext biases recognition towards the names in c.
func (s *Session) SetContext(c Context) {
	title, description, caption := C.CString(c.Title()), C.CString(c.Description()), C.CString(c.Caption())
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(description))
	defer C.free(unsafe.Pointer(caption))
	C.tinyasr_session_set_context(s.s, title, description, caption, 0)
}

// Push feeds 16 kHz mono samples in [-1, 1] and returns what changed.
func (s *Session) Push(pcm []float32) ([]Event, error) {
	if len(pcm) == 0 {
		return nil, nil
	}
	return events(C.tinyasr_session_push(s.s, (*C.float)(unsafe.Pointer(&pcm[0])), C.size_t(len(pcm))))
}

// Finish ends the stream and returns the last events, from the
// full-context pass over everything said.
func (s *Session) Finish() ([]Event, error) {
	return events(C.tinyasr_session_finish(s.s))
}

// Close frees the session.
func (s *Session) Close() {
	C.tinyasr_session_free(s.s)
	s.s = nil
}

func events(json *C.char) ([]Event, error) {
	if json == nil {
		return nil, errors.New("tinyasr: no events")
	}
	return ParseEvents([]byte(C.GoString(json)))
}

// chunkSamples is 100 ms of audio, about what a microphone delivers at a
// time.
const chunkSamples = SampleRate / 10

// Transcribe recognises a whole recording the way a live session would,
// 100 ms at a time, and returns what was said.
func (m *Models) Transcribe(pcm []float32, lang string, c Context) (string, error) {
	session, err := m.NewSession(lang, 0)
	if err != nil {
		return "", err
	}
	defer session.Close()
	session.SetContext(c)
	var transcript Transcript
	for start := 0; start < len(pcm); start += chunkSamples {
		chunk := pcm[start:min(start+chunkSamples, len(pcm))]
		events, err := session.Push(chunk)
		if err != nil {
			return "", err
		}
		transcript.Add(events...)
		transcript.Heard(float64(len(chunk)) / SampleRate)
	}
	events, err := session.Finish()
	if err != nil {
		return "", err
	}
	transcript.Add(events...)
	return transcript.FinalText(), nil
}
