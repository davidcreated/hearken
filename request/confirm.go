package request

import "strings"

// Confirm is the answer to "shall I send it?".
type Confirm string

const (
	Yes     Confirm = "yes"
	No      Confirm = "no"
	Unclear Confirm = "unclear"
)

var (
	yesWords = set("yes", "yeah", "yep", "yup", "sure", "ok", "okay", "send", "confirm", "please", "go")
	noWords  = set("no", "nope", "cancel", "stop", "don", "dont", "never")
)

// ParseConfirm reads a yes or a no. "No" wins over "yes", so "no, don't
// send it" never sends.
func ParseConfirm(heard string) Confirm {
	words := notLetters.Split(strings.ToLower(heard), -1)
	for _, w := range words {
		if noWords[w] {
			return No
		}
	}
	for _, w := range words {
		if yesWords[w] {
			return Yes
		}
	}
	return Unclear
}
