package hearken

import (
	"regexp"
	"strings"
)

// Action is what a command asks for.
type Action string

const (
	TurnOn  Action = "on"
	TurnOff Action = "off"
	Status  Action = "status"
)

// Kind says what the spoken target names.
type Kind string

const (
	// DeviceOrSpace is a device or a room, decided when the name is matched.
	DeviceOrSpace Kind = "device_or_space"
	// ModeKind is a scene such as "Home" or "Movie night".
	ModeKind Kind = "mode"
	// Everything is every device in the home.
	Everything Kind = "everything"
)

// Command is what was asked for, before the spoken name is matched to
// anything: "turn off the living room heater" is TurnOff with the target
// "living room heater".
type Command struct {
	Action Action `json:"action"`
	Kind   Kind   `json:"kind"`
	Target string `json:"target"`
	// Place is where a mode was asked for ("set the kitchen to Away mode",
	// "Home mode everywhere"), so only those modes are considered. The zero
	// value means anywhere.
	Place ModePlace `json:"place,omitzero"`
}

// Parser reads spoken commands. The zero value has no wake phrase; use
// NewParser to strip one. A Parser is safe to share between goroutines.
type Parser struct {
	wake *regexp.Regexp
}

// NewParser returns a parser that ignores a wake phrase at the start of what
// was said. wake is a regular expression matched against normalised text
// (see Normalize), so it can also cover the ways a recogniser mishears the
// phrase, for example `^hey (home )?(flex|flicks) `. Empty means none.
func NewParser(wake string) (*Parser, error) {
	if wake == "" {
		return &Parser{}, nil
	}
	compiled, err := regexp.Compile(wake)
	if err != nil {
		return nil, err
	}
	return &Parser{wake: compiled}, nil
}

var (
	leadingPolite   = regexp.MustCompile(`^(please |can you |could you )+`)
	trailingPlease  = regexp.MustCompile(` please$`)
	openingWrappers = regexp.MustCompile(`^(?:hey|please|can you|could you|would you|will you|can u|kindly|just|go ahead and|i want you to|i need you to|i d like you to|let s|lets) `)
	closingWrappers = regexp.MustCompile(` (?:please|for me|for us|now|right now|thanks|thank you)$`)
	activateMode    = regexp.MustCompile(`^(?:activate|start|enable|run) (.+?) mode$`)
	deactivateMode  = regexp.MustCompile(`^(?:deactivate|disable|stop|end|cancel) (.+?) mode$`)
	statusForms     = []*regexp.Regexp{
		regexp.MustCompile(`^(?:is|are) (.+?) (?:still )?(?:switched |turned )?(?:on|off|running|working)$`),
		regexp.MustCompile(`^did (?:i|we|you|someone|somebody) leave (.+) (?:on|running)$`),
		regexp.MustCompile(`^(?:check|tell me) (?:if|whether) (.+) (?:is|are) (?:on|off)$`),
	}
	powerForms = []struct {
		form   *regexp.Regexp
		action Action
	}{
		{regexp.MustCompile(`^(?:turn|switch|power|flip|flick|put|leave|keep) (.+) on$`), TurnOn},
		{regexp.MustCompile(`^(?:power|start|fire) (.+) up$`), TurnOn},
		{regexp.MustCompile(`^(?:turn|switch|power|flip|flick|shut|cut|leave|keep) (.+) off$`), TurnOff},
		{regexp.MustCompile(`^(?:power|shut) (.+) down$`), TurnOff},
		{regexp.MustCompile(`^(?:turn on|switch on|power on|power up|flip on|flick on|put on|start up|fire up|boot up|start|activate|enable) (.+)$`), TurnOn},
		{regexp.MustCompile(`^(?:turn off|switch off|power off|power down|shut off|shut down|flip off|flick off|cut off|kill|stop|deactivate|disable) (.+)$`), TurnOff},
	}
	wantedForm     = regexp.MustCompile(`^(?:i want|i d like|i would like|i need|we want|we d like|we need) (.+) (on|off)$`)
	bareForm       = regexp.MustCompile(`^(.+) (on|off)$`)
	modeEverywhere = regexp.MustCompile(`^(.*\bmode)( on| off)? (everywhere|in all (?:the )?(?:spaces|rooms)|in every (?:space|room))( on| off)?$`)
	modeInPlace    = regexp.MustCompile(`^(.*\bmode)( on| off)? (?:in|for|at|inside) (?:the )?(.+?)( on| off)?$`)
	modeInSpace    = regexp.MustCompile(`^(?:set|put|switch|change|turn) (?:the )?(.+?) (?:to|in|into|on) (?:the )?(.+?) mode$`)
	adjustForm     = regexp.MustCompile(`^(?:dim|brighten|darken|increase|decrease|raise|lower|adjust|bump|crank|turn up|turn down|turn (?:.+) (?:up|down)|set (?:.+) to|change (?:.+) to|turn (?:.+) (?:red|blue|green|yellow|white|purple|pink|orange|warm|cool)|make (?:it|the|my) ?(?:.*) (?:warmer|cooler|colder|hotter|brighter|darker|dimmer|louder|quieter))\b`)
	owners         = regexp.MustCompile(`\b(?:my|our|the) `)
	targetFiller   = regexp.MustCompile(`^(?:all |every )?(?:the |my |our )?(?:devices |things |lights )?(?:in |at )?(?:the |my |our )?`)
	everythingIn   = regexp.MustCompile(`^everything (?:in |at )?(?:the )?`)
)

var everythingNames = map[string]bool{
	"everything": true, "all": true, "all devices": true,
	"all the devices": true, "everything in the house": true,
	"every device": true,
}

// notTargets are words that follow a verb but never name a device: "turn
// it off", "switch that on", "start over".
var notTargets = map[string]bool{
	"it": true, "that": true, "this": true, "them": true, "me": true,
	"us": true, "you": true, "time": true, "again": true, "over": true,
	"now": true, "here": true, "there": true, "up": true, "out": true,
}

// notBareTargets start phrases that end in "on" or "off" without being
// commands: "hold on", "log off", "game on".
var notBareTargets = map[string]bool{
	"hold": true, "come": true, "carry": true, "hang": true, "game": true,
	"right": true, "log": true, "back": true, "sign": true, "go": true,
	"move": true, "turn": true, "switch": true, "put": true, "well": true,
	"and": true, "so": true, "later": true,
}

// bareWordLimit is the longest name a command without a verb may have:
// "the kitchen lights off" is a command, a long sentence ending in "on"
// usually isn't.
const bareWordLimit = 4

// Parse reads one spoken command. It reports false when what was said is
// not a command it understands.
func (p *Parser) Parse(spoken string) (Command, bool) {
	if command, ok := p.parseModeInSpace(spoken); ok {
		return command, true
	}
	rest, place, placed := p.placeAfterMode(spoken)
	command, ok := p.parse(rest)
	if !ok || !placed || command.Kind != ModeKind {
		return command, ok
	}
	command.Place = place
	return command, true
}

func (p *Parser) parse(spoken string) (Command, bool) {
	text := Normalize(withoutWrappers(p.plainWords(spoken)))

	if m := activateMode.FindStringSubmatch(text); m != nil {
		return Command{Action: TurnOn, Kind: ModeKind, Target: m[1]}, true
	}
	if m := deactivateMode.FindStringSubmatch(text); m != nil {
		return Command{Action: TurnOff, Kind: ModeKind, Target: m[1]}, true
	}
	for _, form := range statusForms {
		if m := form.FindStringSubmatch(text); m != nil {
			return command(Status, m[1])
		}
	}
	for _, f := range powerForms {
		if m := f.form.FindStringSubmatch(text); m != nil {
			return command(f.action, m[1])
		}
	}
	if m := wantedForm.FindStringSubmatch(text); m != nil {
		return command(power(m[2]), m[1])
	}
	if m := bareForm.FindStringSubmatch(text); m != nil && isBareTarget(m[1]) {
		return command(power(m[2]), m[1])
	}
	return Command{}, false
}

// AsksToAdjust reports whether what was said asks to dim, brighten, warm or
// set a level ("dim the lights", "set the AC to 22", "make it warmer").
// Devices that can only be switched can then get their own answer instead
// of "I didn't understand".
func (p *Parser) AsksToAdjust(spoken string) bool {
	return adjustForm.MatchString(withoutWrappers(p.plainWords(spoken)))
}

// SpokenText is what was said in the form shortcuts compare: normalised,
// without the wake phrase or "please".
func (p *Parser) SpokenText(spoken string) string {
	return stripPolite(p.stripWake(Normalize(spoken)))
}

// parseModeInSpace reads "set Space A to Home mode" before number words are
// turned into digits, since that reads "to" as 2 and joins it to the room's
// number.
func (p *Parser) parseModeInSpace(spoken string) (Command, bool) {
	m := modeInSpace.FindStringSubmatch(p.plainWords(spoken))
	if m == nil {
		return Command{}, false
	}
	space, mode := Normalize(m[1]), Normalize(m[2])
	if space == "" || mode == "" {
		return Command{}, false
	}
	return Command{Action: TurnOn, Kind: ModeKind, Target: mode, Place: PlaceNamed(m[1])}, true
}

// placeAfterMode takes the place off "turn on Home mode in the kitchen",
// "Home mode for General" or "Home mode everywhere" before the rest is
// read, and before number words become digits, which would read "for" as 4.
func (p *Parser) placeAfterMode(spoken string) (string, ModePlace, bool) {
	words := p.plainWords(spoken)
	if m := modeEverywhere.FindStringSubmatch(words); m != nil {
		return m[1] + m[2] + m[4], ModePlace{Kind: EveryPlace}, true
	}
	if m := modeInPlace.FindStringSubmatch(words); m != nil {
		return m[1] + m[2] + m[4], PlaceNamed(m[3]), true
	}
	return spoken, ModePlace{}, false
}

func (p *Parser) stripWake(text string) string {
	if p.wake == nil {
		return text
	}
	if loc := p.wake.FindStringIndex(text); loc != nil && loc[0] == 0 {
		return text[loc[1]:]
	}
	return text
}

// plainWords is what was said in lower case without punctuation, the wake
// phrase or "please", before number words become digits: that would read
// "for me" as "4 me".
func (p *Parser) plainWords(spoken string) string {
	words := strings.ToLower(spoken)
	words = notWordOrSpace.ReplaceAllString(words, " ")
	words = strings.TrimSpace(runsOfSpace.ReplaceAllString(words, " "))
	return stripPolite(p.stripWake(words))
}

// withoutWrappers removes the courtesy around a command, as often as it
// is repeated: "could you please turn on the fan for me now".
func withoutWrappers(text string) string {
	for {
		next := openingWrappers.ReplaceAllString(text, "")
		next = closingWrappers.ReplaceAllString(next, "")
		if next == text {
			return text
		}
		text = next
	}
}

func stripPolite(text string) string {
	text = leadingPolite.ReplaceAllString(text, "")
	return trailingPlease.ReplaceAllString(text, "")
}

func isBareTarget(words string) bool {
	parts := strings.Split(words, " ")
	return len(parts) <= bareWordLimit && !notBareTargets[parts[0]]
}

func power(word string) Action {
	if word == "on" {
		return TurnOn
	}
	return TurnOff
}

func command(action Action, target string) (Command, bool) {
	trimmed := strings.TrimSpace(target)
	if notTargets[trimmed] {
		return Command{}, false
	}
	withoutOwners := owners.ReplaceAllString(trimmed, "")
	if everythingNames[trimmed] || everythingNames[withoutOwners] {
		return Command{Action: action, Kind: Everything, Target: trimmed}, true
	}
	name := targetFiller.ReplaceAllString(target, "")
	name = strings.TrimSpace(everythingIn.ReplaceAllString(name, ""))
	kind := DeviceOrSpace
	if strings.HasSuffix(name, " mode") {
		kind = ModeKind
		name = strings.TrimSpace(strings.TrimSuffix(name, " mode"))
	}
	if name == "" {
		return Command{}, false
	}
	return Command{Action: action, Kind: kind, Target: name}, true
}
