package hearken

import (
	"regexp"
	"strings"
)

// PlaceKind says where a mode was asked for.
type PlaceKind string

const (
	// AnyPlace means no place was said. It is the zero value.
	AnyPlace PlaceKind = ""
	// GeneralPlace is the home's own modes, the ones in no space.
	GeneralPlace PlaceKind = "general"
	// EveryPlace is every space that has the mode, and General.
	EveryPlace PlaceKind = "every"
	// SpacePlace is one named space.
	SpacePlace PlaceKind = "space"
)

// ModePlace is where a mode was asked for: "set the kitchen to Away mode",
// "Home mode in the kitchen", "Home mode for General", "Home mode
// everywhere". The zero value means anywhere.
type ModePlace struct {
	Kind PlaceKind `json:"kind,omitempty"`
	// Name is the space's name, normalised, when Kind is SpacePlace.
	Name string `json:"name,omitempty"`
}

var (
	leadingThe     = regexp.MustCompile(`^the `)
	trailingModes  = regexp.MustCompile(` modes?$`)
	trailingOne    = regexp.MustCompile(` 1$`)
	trailingRoom   = regexp.MustCompile(` (room|space)$`)
	everywhereName = regexp.MustCompile(`^(everywhere|all|both|all of them|every ?(space|room|place)s?|all (the )?(spaces|rooms|places))$`)
)

// PlaceNamed reads a place as said after "in" or "for", or as the answer to
// "which one?": "general", "everywhere", "all of them" or a space's name.
// "The kitchen one" and "kitchen room" both name the kitchen.
func PlaceNamed(words string) ModePlace {
	name := Normalize(words)
	name = leadingThe.ReplaceAllString(name, "")
	name = trailingModes.ReplaceAllString(name, "")
	bare := trailingOne.ReplaceAllString(name, "")
	switch {
	case bare == "general":
		return ModePlace{Kind: GeneralPlace}
	case everywhereName.MatchString(bare):
		return ModePlace{Kind: EveryPlace}
	}
	return ModePlace{Kind: SpacePlace, Name: trailingRoom.ReplaceAllString(name, "")}
}

// Within returns the modes in this place. For a space that is the space
// with exactly that name, else the ones whose name contains it or is
// contained in it.
func (p ModePlace) Within(modes []Mode) []Mode {
	switch p.Kind {
	case GeneralPlace:
		var general []Mode
		for _, m := range modes {
			if m.general() {
				general = append(general, m)
			}
		}
		return general
	case SpacePlace:
		var exact, partial []Mode
		for _, m := range modes {
			if m.general() {
				continue
			}
			space := Normalize(m.SpaceName)
			if space == p.Name {
				exact = append(exact, m)
			}
			if strings.Contains(space, p.Name) || strings.Contains(p.Name, space) {
				partial = append(partial, m)
			}
		}
		if len(exact) > 0 {
			return exact
		}
		return partial
	default:
		return modes
	}
}

func (m Mode) general() bool { return m.SpaceID == "" && m.SpaceName == "" }
