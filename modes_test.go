package hearken

import (
	"reflect"
	"testing"
)

type modeSpec struct {
	Modes  []Mode `json:"modes"`
	Places []struct {
		Say    string    `json:"say"`
		Expect ModePlace `json:"expect"`
	} `json:"places"`
	Choices []struct {
		Say        string    `json:"say"`
		Place      ModePlace `json:"place"`
		Action     Action    `json:"action"`
		Modes      []string  `json:"modes"`
		Active     []string  `json:"active"`
		Remembered string    `json:"remembered"`
		Expect     struct {
			Chosen     string   `json:"chosen"`
			NamePlace  bool     `json:"namePlace"`
			ChosenAll  []string `json:"chosenAll"`
			Question   []string `json:"question"`
			AlreadySet bool     `json:"alreadySet"`
			On         bool     `json:"on"`
			NotFound   bool     `json:"notFound"`
		} `json:"expect"`
	} `json:"choices"`
	Answers struct {
		Options []string `json:"options"`
		Cases   []struct {
			Say    string `json:"say"`
			Expect struct {
				Picked    []string `json:"picked"`
				Cancelled bool     `json:"cancelled"`
				Unclear   bool     `json:"unclear"`
			} `json:"expect"`
		} `json:"cases"`
	} `json:"answers"`
}

func (s modeSpec) pick(t *testing.T, ids []string, active []string) []Mode {
	t.Helper()
	on := map[string]bool{}
	for _, id := range active {
		on[id] = true
	}
	var modes []Mode
	for _, id := range ids {
		found := false
		for _, m := range s.Modes {
			if m.ID == id {
				m.Active = on[id]
				modes = append(modes, m)
				found = true
			}
		}
		if !found {
			t.Fatalf("no mode %q in the spec", id)
		}
	}
	return modes
}

func modeIDs(modes []Mode) []string {
	ids := []string{}
	for _, m := range modes {
		ids = append(ids, m.ID)
	}
	return ids
}

func TestPlacesSpec(t *testing.T) {
	var spec modeSpec
	readSpec(t, "modes.json", &spec)
	for _, c := range spec.Places {
		if got := PlaceNamed(c.Say); got != c.Expect {
			t.Errorf("PlaceNamed(%q) = %+v, want %+v", c.Say, got, c.Expect)
		}
	}
}

func TestModeChoicesSpec(t *testing.T) {
	var spec modeSpec
	readSpec(t, "modes.json", &spec)
	for _, c := range spec.Choices {
		ids := c.Modes
		if ids == nil {
			ids = []string{"kitchen", "general", "lounge", "bedroom"}
		}
		action := c.Action
		if action == "" {
			action = TurnOn
		}
		var got, want any = ChooseMode(c.Say, c.Place, action, spec.pick(t, ids, c.Active), c.Remembered), nil
		switch e := c.Expect; {
		case e.Chosen != "":
			want = [2]any{e.Chosen, e.NamePlace}
			if chosen, ok := got.(ModeChosen); ok {
				got = [2]any{chosen.Mode.ID, chosen.NamePlace}
			}
		case e.ChosenAll != nil:
			want = e.ChosenAll
			if chosen, ok := got.(ModesChosen); ok {
				got = modeIDs(chosen.Modes)
			}
		case e.Question != nil:
			want = e.Question
			if question, ok := got.(ModeQuestion); ok {
				got = modeIDs(question.Options)
			}
		case e.AlreadySet:
			want = [2]any{"already", e.On}
			if set, ok := got.(ModeAlreadySet); ok {
				got = [2]any{"already", set.On}
			}
		case e.NotFound:
			want = ModeNotFound{}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q in %+v, %s, active %v: got %+v, want %+v", c.Say, c.Place, action, c.Active, got, want)
		}
	}
}

func TestModeAnswersSpec(t *testing.T) {
	var spec modeSpec
	readSpec(t, "modes.json", &spec)
	options := spec.pick(t, spec.Answers.Options, nil)
	for _, c := range spec.Answers.Cases {
		got := ParseModeAnswer(c.Say, options)
		var ok bool
		switch e := c.Expect; {
		case e.Picked != nil:
			picked, isPicked := got.(ModeAnswerPicked)
			ok = isPicked && reflect.DeepEqual(modeIDs(picked.Modes), e.Picked)
		case e.Cancelled:
			_, ok = got.(ModeAnswerCancelled)
		case e.Unclear:
			_, ok = got.(ModeAnswerUnclear)
		}
		if !ok {
			t.Errorf("%q: got %+v, want %+v", c.Say, got, c.Expect)
		}
	}
}

func TestPicksRememberTheNewestAndKeepALimit(t *testing.T) {
	var picks Picks
	picks = picks.Remember("Home", "kitchen")
	picks = picks.Remember("away", "general")
	picks = picks.Remember("home", "lounge")
	if id, ok := picks.Lookup("HOME"); !ok || id != "lounge" {
		t.Fatalf("Lookup(home) = %q, %v; want the newest pick", id, ok)
	}
	if len(picks) != 2 || picks[0].Name != "home" {
		t.Fatalf("got %+v, want home first and no duplicate", picks)
	}
	for i := 0; i < MaxPicks+5; i++ {
		picks = picks.Remember(string(rune('a'+i%26))+string(rune('a'+i/26)), "m")
	}
	if len(picks) != MaxPicks {
		t.Fatalf("kept %d picks, want %d", len(picks), MaxPicks)
	}
	if _, ok := picks.Lookup("away"); ok {
		t.Fatal("the oldest pick should have been dropped")
	}
}
