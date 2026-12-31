package tinyasr

import (
	"strings"
	"unicode"
)

// EndOfTurnThreshold: above it the end-of-turn model says the sentence has
// ended; at or below it the speaker paused mid-thought.
const EndOfTurnThreshold = 0.5

// UnsurePauseSeconds is how much more audio, with no new words, ends a
// turn after an unsure end-of-turn answer. The model answers as a pause
// starts and once more about a quarter of a second later, then stays quiet
// however long the silence lasts, so without this a hesitant speaker would
// run on to the recogniser's hard stop.
const UnsurePauseSeconds = 2.5

// Transcript is one turn of speech as the recogniser has heard it so far,
// and whether it has ended. The zero value is ready to use.
type Transcript struct {
	committed   []Word
	pending     []Word
	heard       float64
	unsureSince float64
	unsure      bool
	ended       bool
}

// Text is the committed words followed by those not final yet, for a live
// caption.
func (t *Transcript) Text() string {
	return spoken(append(append([]Word(nil), t.committed...), t.pending...))
}

// FinalText is what was said once the session has finished: the committed
// words, or the last partial if nothing was ever committed.
func (t *Transcript) FinalText() string {
	if len(t.committed) == 0 {
		return t.Text()
	}
	return spoken(t.committed)
}

// Ended reports whether the speaker has finished the turn.
func (t *Transcript) Ended() bool { return t.ended }

// Add takes in events in the order the session sent them.
func (t *Transcript) Add(events ...Event) {
	for _, event := range events {
		before := letters(t.Text())
		switch e := event.(type) {
		case Commit:
			t.committed = append(t.committed, e.Words...)
			t.pending = nil
		case Replace:
			t.committed = append([]Word(nil), e.Words...)
			t.pending = nil
		case Partial:
			t.pending = append(append([]Word(nil), e.Open...), e.Tail...)
		case EndOfTurn:
			if t.Text() == "" {
				continue
			}
			if e.Probability > EndOfTurnThreshold {
				t.ended = true
			} else if !t.unsure {
				t.unsure, t.unsureSince = true, e.At
			}
		}
		if letters(t.Text()) != before {
			t.unsure = false
		}
	}
}

// Heard counts audio sent to the session, the clock the unsure pause runs
// on.
func (t *Transcript) Heard(seconds float64) {
	t.heard += seconds
	if t.unsure && t.heard-t.unsureSince >= UnsurePauseSeconds {
		t.ended = true
	}
}

func letters(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}

func spoken(words []Word) string {
	var b strings.Builder
	for _, w := range words {
		if b.Len() > 0 && !w.Join {
			b.WriteByte(' ')
		}
		b.WriteString(w.Text)
	}
	return strings.TrimSpace(b.String())
}
