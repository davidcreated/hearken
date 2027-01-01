package session

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

type sessionSpec struct {
	Config   Config `json:"config"`
	Sessions []struct {
		Name  string `json:"name"`
		Steps []struct {
			Event   string   `json:"event"`
			Effects []string `json:"effects"`
			State   string   `json:"state"`
		} `json:"steps"`
	} `json:"sessions"`
	Failures map[string]FailureKind `json:"failures"`
	ToneHint []struct {
		Commands int  `json:"commands"`
		Show     bool `json:"show"`
	} `json:"tone_hint"`
}

func readSessionSpec(t *testing.T) sessionSpec {
	t.Helper()
	raw, err := os.ReadFile("../spec/session.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec sessionSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("spec/session.json: %v", err)
	}
	if spec.Config.Greeting == "" || len(spec.Sessions) == 0 || len(spec.Failures) == 0 || len(spec.ToneHint) == 0 {
		t.Fatal("spec/session.json is missing a section")
	}
	return spec
}

func eventOf(t *testing.T, text string, timers map[TimerKind]Timer) Event {
	t.Helper()
	kind, rest, _ := strings.Cut(text, " ")
	words := strings.Fields(rest)
	switch kind {
	case "start":
		start := Start{Woken: slices.Contains(words, "woken"), Route: Online}
		if slices.Contains(words, "on-device") {
			start.Route = OnDevice
		}
		return start
	case "spoken":
		return SpeechFinished{}
	case "listening":
		return RecognizerListening{}
	case "partial":
		return Result{Words: rest}
	case "final":
		return Result{Words: rest, Final: true}
	case "done":
		return RecognizerDone{}
	case "failed":
		return Failed{Kind: FailureKind(words[0]), Permanent: slices.Contains(words, "permanent")}
	case "timer":
		timer, ok := timers[TimerKind(rest)]
		if !ok {
			t.Fatalf("%q: the session never asked for that timer", text)
		}
		return TimerFired{Timer: timer}
	case "reply", "reply-listen", "reply-open":
		message, say, _ := strings.Cut(rest, " | ")
		then := map[string]Then{"reply": Close, "reply-listen": KeepListening, "reply-open": KeepOpen}[kind]
		return Reply{Message: message, Say: say, Then: then}
	case "cancel":
		return Cancel{}
	}
	t.Fatalf("unknown event %q", text)
	return nil
}

func describeEffect(e Effect) string {
	switch e := e.(type) {
	case Prepare:
		return "prepare"
	case Speak:
		return "speak " + e.Text
	case StopSpeaking:
		return "stop-speaking"
	case StartRecognizer:
		return "start " + string(e.Route)
	case CancelRecognizer:
		return "cancel-recognizer"
	case PlayChime:
		return "chime"
	case Haptic:
		return "haptic"
	case After:
		return fmt.Sprintf("after %d %s", e.Delay.Milliseconds(), e.Timer.Kind)
	case Handle:
		return "handle " + e.Text
	case Release:
		return "release"
	}
	return fmt.Sprintf("unknown %T", e)
}

func describeState(s State) string {
	switch s := s.(type) {
	case Idle:
		return "idle"
	case Listening:
		out := "listening"
		if s.Phase == GettingReady {
			out = "getting-ready"
		}
		if s.Retrying {
			out += " retrying"
		}
		return out
	case Working:
		return "working " + s.Heard
	case Replied:
		return "replied " + s.Message
	}
	return fmt.Sprintf("unknown %T", s)
}

func TestSessions(t *testing.T) {
	spec := readSessionSpec(t)
	for _, session := range spec.Sessions {
		t.Run(session.Name, func(t *testing.T) {
			m := New(spec.Config)
			timers := map[TimerKind]Timer{}
			for i, step := range session.Steps {
				var got []string
				for _, effect := range m.Step(eventOf(t, step.Event, timers)) {
					if after, ok := effect.(After); ok {
						timers[after.Timer.Kind] = after.Timer
					}
					got = append(got, describeEffect(effect))
				}
				if !slices.Equal(got, step.Effects) && (len(got) != 0 || len(step.Effects) != 0) {
					t.Fatalf("step %d %q: effects %q, want %q", i+1, step.Event, got, step.Effects)
				}
				if state := describeState(m.State()); state != step.State {
					t.Fatalf("step %d %q: state %q, want %q", i+1, step.Event, state, step.State)
				}
			}
		})
	}
}

func TestClassify(t *testing.T) {
	for code, want := range readSessionSpec(t).Failures {
		if got := Classify(code); got != want {
			t.Errorf("Classify(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestShowToneHint(t *testing.T) {
	for _, c := range readSessionSpec(t).ToneHint {
		if got := ShowToneHint(c.Commands); got != c.Show {
			t.Errorf("ShowToneHint(%d) = %v, want %v", c.Commands, got, c.Show)
		}
	}
}
