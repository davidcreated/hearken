package hearken

import (
	"regexp"
	"strconv"
	"strings"
)

// ModeAnswer is the reply to "Home mode: General, Kitchen or Bedroom?":
// ModeAnswerPicked, ModeAnswerCancelled or ModeAnswerUnclear.
type ModeAnswer interface{ modeAnswer() }

// ModeAnswerPicked is the modes the answer chose, one or all of them.
type ModeAnswerPicked struct{ Modes []Mode }

// ModeAnswerCancelled means the person said "never mind".
type ModeAnswerCancelled struct{}

// ModeAnswerUnclear means the answer matched none of the options.
type ModeAnswerUnclear struct{}

func (ModeAnswerPicked) modeAnswer()    {}
func (ModeAnswerCancelled) modeAnswer() {}
func (ModeAnswerUnclear) modeAnswer()   {}

var cancelAnswer = regexp.MustCompile(`^(no|nope|none|nothing|cancel|stop|never ?mind|forget it|neither)\b`)

var ordinals = map[string]int{
	"first": 0, "1st": 0, "second": 1, "2nd": 1, "third": 2, "3rd": 2,
	"fourth": 3, "4th": 3, "fifth": 4, "5th": 4, "sixth": 5, "6th": 5,
}

var answerFiller = map[string]bool{
	"the": true, "number": true, "option": true, "mode": true, "please": true,
}

// ParseModeAnswer reads the answer to a ModeQuestion, given its options in
// the order they were read out. It accepts a place ("kitchen", "the general
// one"), a position ("the second one", "three", "last"), "all of them", or
// "never mind". A space whose name has a number ("Room 2") wins over the
// position that number would mean.
func ParseModeAnswer(answer string, options []Mode) ModeAnswer {
	said := Normalize(answer)
	if cancelAnswer.MatchString(said) {
		return ModeAnswerCancelled{}
	}
	place := PlaceNamed(said)
	if place.Kind != SpacePlace {
		if inPlace := place.Within(options); len(inPlace) > 0 {
			return ModeAnswerPicked{Modes: inPlace}
		}
		return ModeAnswerUnclear{}
	}
	var named []Mode
	for _, m := range options {
		if !m.general() && Normalize(m.SpaceName) == place.Name {
			named = append(named, m)
		}
	}
	if len(named) == 1 {
		return ModeAnswerPicked{Modes: named}
	}
	if i, ok := position(said, len(options)); ok {
		return ModeAnswerPicked{Modes: []Mode{options[i]}}
	}
	if partly := place.Within(options); len(partly) == 1 {
		return ModeAnswerPicked{Modes: partly}
	}
	return ModeAnswerUnclear{}
}

func position(said string, count int) (int, bool) {
	var words []string
	for _, word := range strings.Split(said, " ") {
		if !answerFiller[word] {
			words = append(words, word)
		}
	}
	if len(words) == 2 && words[1] == "1" && words[0] != "1" {
		words = words[:1]
	}
	if len(words) != 1 {
		return 0, false
	}
	index := -1
	if words[0] == "last" {
		index = count - 1
	} else if i, ok := ordinals[words[0]]; ok {
		index = i
	} else if n, err := strconv.Atoi(words[0]); err == nil {
		index = n - 1
	}
	return index, index >= 0 && index < count
}
