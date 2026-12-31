package hearken

import (
	"strings"
	"testing"
)

type phrasingSpec struct {
	Wake        string              `json:"wake"`
	Targets     []string            `json:"targets"`
	Determiners []string            `json:"determiners"`
	Templates   map[Action][]string `json:"templates"`
	Everything  []struct {
		Say    string `json:"say"`
		Action Action `json:"action"`
	} `json:"everything"`
	Adjust      []string `json:"adjust"`
	NotCommands []string `json:"not_commands"`
}

func readPhrasings(t *testing.T) (phrasingSpec, *Parser) {
	t.Helper()
	var spec phrasingSpec
	readSpec(t, "phrasings.json", &spec)
	parser, err := NewParser(spec.Wake)
	if err != nil {
		t.Fatal(err)
	}
	return spec, parser
}

func TestPhrasingsSpec(t *testing.T) {
	spec, parser := readPhrasings(t)
	seen := map[string]bool{}
	for _, action := range []Action{TurnOn, TurnOff, Status} {
		templates := spec.Templates[action]
		if len(templates) == 0 {
			t.Fatalf("no %q templates", action)
		}
		for i, template := range templates {
			for j, target := range spec.Targets {
				determiner := spec.Determiners[(i+j)%len(spec.Determiners)]
				said := strings.ReplaceAll(template, "{t}", determiner+target)
				if seen[said] {
					t.Errorf("%q is listed twice", said)
				}
				seen[said] = true
				got, ok := parser.Parse(said)
				want := Command{Action: action, Kind: DeviceOrSpace, Target: target}
				if !ok || got != want {
					t.Errorf("%q: got %+v (%v), want %+v", said, got, ok, want)
				}
			}
		}
	}
	if len(seen) < 1000 {
		t.Errorf("%d phrasings, want over a thousand", len(seen))
	}
}

func TestEverythingPhrasings(t *testing.T) {
	spec, parser := readPhrasings(t)
	for _, c := range spec.Everything {
		got, ok := parser.Parse(c.Say)
		if !ok || got.Kind != Everything || got.Action != c.Action {
			t.Errorf("%q: got %+v (%v), want everything %s", c.Say, got, ok, c.Action)
		}
	}
}

func TestAdjustmentsAreRecognised(t *testing.T) {
	spec, parser := readPhrasings(t)
	for _, said := range spec.Adjust {
		if !parser.AsksToAdjust(said) {
			t.Errorf("%q: not recognised as asking to adjust", said)
		}
	}
	for _, said := range []string{"turn on the lamp", "is the fan on", "turn off everything"} {
		if parser.AsksToAdjust(said) {
			t.Errorf("%q: a plain switch is not an adjustment", said)
		}
	}
}

func TestSentencesThatAreNotCommands(t *testing.T) {
	spec, parser := readPhrasings(t)
	for _, said := range spec.NotCommands {
		if got, ok := parser.Parse(said); ok {
			t.Errorf("%q: got %+v, want no command", said, got)
		}
	}
}
