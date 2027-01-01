package hearken

import (
	"slices"
	"strings"
)

// ModeChoice is what to do with a spoken mode name when General and several
// spaces may each have a mode called that: ModeChosen, ModesChosen,
// ModeQuestion, ModeAlreadySet or ModeNotFound.
type ModeChoice interface{ modeChoice() }

// ModeChosen is the one mode to switch.
type ModeChosen struct {
	Mode Mode
	// NamePlace is set when another place has a mode with this name, so
	// the reply can say which one was switched and a wrong one can be put
	// right.
	NamePlace bool
}

// ModesChosen is every mode to switch, for "Home mode everywhere".
type ModesChosen struct{ Modes []Mode }

// ModeQuestion means it is still open which mode was meant: ask, reading
// the options in this order (General first, then the spaces by name).
type ModeQuestion struct{ Options []Mode }

// ModeAlreadySet means every matching mode is already on (or off) as
// asked, so nothing needs switching.
type ModeAlreadySet struct {
	Mode Mode
	On   bool
}

// ModeNotFound means no mode in that place has the name.
type ModeNotFound struct{}

func (ModeChosen) modeChoice()     {}
func (ModesChosen) modeChoice()    {}
func (ModeQuestion) modeChoice()   {}
func (ModeAlreadySet) modeChoice() {}
func (ModeNotFound) modeChoice()   {}

// ChooseMode decides which mode a spoken name means, without asking
// whenever it can: first the place said with the name ("kitchen Home
// mode", "Home mode in the kitchen"), then on or off (turning off only
// means the modes that are on, turning on skips the ones already on), then
// the mode picked last time for this name (remembered, a mode ID; see
// Picks). Only what is still open becomes a question.
func ChooseMode(target string, place ModePlace, action Action, modes []Mode, remembered string) ModeChoice {
	if place.Kind == AnyPlace && !namedExactly(target, modes) {
		if choice := leadingPlace(target, modes, action, remembered); !isNotFound(choice) {
			return choice
		}
	}
	matched := modesMatching(target, place.Within(modes))
	if len(matched) == 0 {
		return ModeNotFound{}
	}
	repeated := len(modesMatching(target, modes)) > 1
	if action == Status && len(matched) > 1 {
		return ModeQuestion{Options: inReadingOrder(matched)}
	}
	if place.Kind == EveryPlace {
		pending := notYet(matched, action)
		if len(pending) == 0 {
			return ModeAlreadySet{Mode: matched[0], On: action == TurnOn}
		}
		return ModesChosen{Modes: pending}
	}
	if len(matched) == 1 {
		return ModeChosen{Mode: matched[0], NamePlace: repeated}
	}
	pending := notYet(matched, action)
	switch len(pending) {
	case 0:
		return ModeAlreadySet{Mode: matched[0], On: action == TurnOn}
	case 1:
		return ModeChosen{Mode: pending[0], NamePlace: true}
	}
	for _, m := range pending {
		if m.ID == remembered {
			return ModeChosen{Mode: m, NamePlace: true}
		}
	}
	return ModeQuestion{Options: inReadingOrder(pending)}
}

// leadingPlace reads "kitchen Home" or "general Home": when no mode has the
// whole name, the first words may name the place.
func leadingPlace(target string, modes []Mode, action Action, remembered string) ModeChoice {
	words := strings.Split(Normalize(target), " ")
	for split := 1; split < len(words); split++ {
		place := PlaceNamed(strings.Join(words[:split], " "))
		if place.Kind == EveryPlace || len(place.Within(modes)) == 0 {
			continue
		}
		choice := ChooseMode(strings.Join(words[split:], " "), place, action, modes, remembered)
		if !isNotFound(choice) {
			return choice
		}
	}
	return ModeNotFound{}
}

func isNotFound(choice ModeChoice) bool {
	_, notFound := choice.(ModeNotFound)
	return notFound
}

func namedExactly(target string, modes []Mode) bool {
	wanted := Normalize(target)
	for _, m := range modes {
		if Normalize(m.Name) == wanted || (m.VoiceName != "" && Normalize(m.VoiceName) == wanted) {
			return true
		}
	}
	return false
}

func modesMatching(target string, modes []Mode) []Mode {
	switch t := Match(target, Home{Modes: modes}, true).(type) {
	case ModeTarget:
		return []Mode{t.Mode}
	case Ambiguous:
		var matched []Mode
		for _, option := range t.Options {
			if m, ok := option.(ModeTarget); ok {
				matched = append(matched, m.Mode)
			}
		}
		return matched
	default:
		return nil
	}
}

func notYet(modes []Mode, action Action) []Mode {
	var pending []Mode
	for _, m := range modes {
		if m.Active != (action == TurnOn) {
			pending = append(pending, m)
		}
	}
	return pending
}

// inReadingOrder puts General first, then the spaces by name, as a
// question reads them out.
func inReadingOrder(modes []Mode) []Mode {
	ordered := slices.Clone(modes)
	slices.SortStableFunc(ordered, func(a, b Mode) int {
		switch {
		case a.general() && b.general():
			return 0
		case a.general():
			return -1
		case b.general():
			return 1
		}
		return strings.Compare(strings.ToLower(a.SpaceName), strings.ToLower(b.SpaceName))
	})
	return ordered
}
