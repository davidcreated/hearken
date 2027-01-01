// Package tinyasr turns speech into text on the device with TinyASR, the
// Apache-2.0 recogniser from https://github.com/dkaraush/tinyasr.
//
// The event, transcript, context, model pin, download and WAV code is
// pure Go and always built. The bindings to the native library are behind
// the tinyasr build tag, so the rest of hearken builds without a C
// toolchain; see scripts/build-tinyasr.sh.
package tinyasr

import (
	"encoding/json"
	"fmt"
)

// Word is a recognised word with its punctuation. Start and End are
// seconds into the session. Join marks a word written straight after the
// one before it, without a space.
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Join  bool    `json:"join,omitempty"`
}

// Event is what a session reports after a push or at finish: Commit,
// Replace, Partial or EndOfTurn.
type Event interface{ event() }

// Commit is final words, appended to those already committed.
type Commit struct{ Words []Word }

// Replace replaces every committed word of the session. It comes at
// finish, and only when paragraph formatting is loaded.
type Replace struct{ Words []Word }

// Partial is words not final yet; each one replaces the partial before.
type Partial struct{ Open, Tail []Word }

// EndOfTurn is the end-of-turn model's answer at a pause, At seconds in:
// a Probability above EndOfTurnThreshold means the speaker has finished.
type EndOfTurn struct{ At, Probability float64 }

func (Commit) event()    {}
func (Replace) event()   {}
func (Partial) event()   {}
func (EndOfTurn) event() {}

type rawWord struct {
	Text  *string  `json:"text"`
	Start *float64 `json:"start"`
	End   *float64 `json:"end"`
	Join  bool     `json:"join"`
}

type rawEvent struct {
	Type  string     `json:"type"`
	Words *[]rawWord `json:"words"`
	Open  *[]rawWord `json:"open"`
	Tail  *[]rawWord `json:"tail"`
	At    *float64   `json:"at"`
	P     *float64   `json:"p"`
}

// words returns nil, false when a word lacks its text or times.
func words(raw []rawWord) ([]Word, bool) {
	out := make([]Word, 0, len(raw))
	for _, w := range raw {
		if w.Text == nil || w.Start == nil || w.End == nil {
			return nil, false
		}
		out = append(out, Word{Text: *w.Text, Start: *w.Start, End: *w.End, Join: w.Join})
	}
	return out, true
}

// ParseEvents reads the JSON array that push and finish return. An event
// type this package does not know is skipped, so a newer library still
// works; a known type with fields missing is an error.
func ParseEvents(data []byte) ([]Event, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("tinyasr events: %w", err)
	}
	events := make([]Event, 0, len(raw))
	for _, item := range raw {
		var r rawEvent
		if err := json.Unmarshal(item, &r); err != nil {
			return nil, fmt.Errorf("tinyasr event %s: %w", item, err)
		}
		var event Event
		switch r.Type {
		case "commit", "replace":
			if r.Words == nil {
				break
			}
			if w, ok := words(*r.Words); ok && r.Type == "commit" {
				event = Commit{Words: w}
			} else if ok {
				event = Replace{Words: w}
			}
		case "partial":
			if r.Open == nil || r.Tail == nil {
				break
			}
			open, okOpen := words(*r.Open)
			tail, okTail := words(*r.Tail)
			if okOpen && okTail {
				event = Partial{Open: open, Tail: tail}
			}
		case "eou":
			if r.At != nil && r.P != nil {
				event = EndOfTurn{At: *r.At, Probability: *r.P}
			}
		case "":
			return nil, fmt.Errorf("not a tinyasr event: %s", item)
		default:
			continue
		}
		if event == nil {
			return nil, fmt.Errorf("malformed tinyasr event: %s", item)
		}
		events = append(events, event)
	}
	return events, nil
}
