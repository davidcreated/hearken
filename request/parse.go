// Package request reads spoken requests for things, such as "I need two
// towels" or "can I get an extra pillow and some water", and matches them
// to the departments that provide them.
package request

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Ask is one thing asked for: "two towels" is 2 of "towels".
type Ask struct {
	Quantity int    `json:"quantity"`
	Words    string `json:"words"`
}

var openers = []string{
	"i need", "i want", "i d like", "i would like", "we need", "we want",
	"we d like", "we would like", "can i get", "can i have", "could i get",
	"could i have", "can we get", "can we have", "could we get",
	"could we have", "may i have", "may i get", "may we have",
	"can you bring me", "can you send me", "can you get me",
	"can you bring up", "can you send up", "can you send",
	"could you bring me", "could you send me", "could you get me",
	"could you bring up", "could you send up", "could you send",
	"could someone bring me", "could someone bring up",
	"could someone bring", "could someone send up", "can someone bring me",
	"can someone bring up", "can someone bring", "can someone send up",
	"could somebody bring", "could somebody send up",
	"is it possible to get", "is it possible to have",
	"would it be possible to get", "would it be possible to have",
	"any chance i could get", "any chance i could have", "i d love",
	"i would love", "we d love", "we could use", "i could use",
	"please bring me", "please send me", "please send up", "please bring",
	"bring me", "bring up", "send me", "send up", "get me", "grab me",
	"do you have any", "do you have", "i m going to need", "i ll need",
	"i ll have", "i ll take", "let me get", "let me have", "can i request",
	"i d like to request", "i want to request", "i d like to order",
	"i want to order", "can i order", "i m looking for", "we re looking for",
	"i m out of", "i am out of", "we re out of", "we are out of",
	"i ran out of", "we ran out of", "i m running low on",
	"we re running low on", "i forgot my", "we forgot our", "i forgot",
	"need",
}

var (
	lead      = regexp.MustCompile(`^(?:please )?(` + strings.Join(longestFirst(openers), "|") + `) (.+)$`)
	wake      = regexp.MustCompile(`^(?:(?:hey|hi|ok) )?(?:(?:ohm ?|home |on )?(?:flex|flicks|flecks) )?`)
	courtesy  = regexp.MustCompile(`\b(?:please|right now|now|right away|thanks|thank you|to my room|to the room|to our room|for my room|for the room|in my room|to room \d+|for room \d+|as soon as possible|asap|when you can|if possible|for me|for us)\b`)
	separator = regexp.MustCompile(` *(?:,| and | plus | also | as well as | along with ) *`)
	notLetter = regexp.MustCompile(`[^a-z0-9 ]`)
	spaces    = regexp.MustCompile(` +`)
)

var quantities = map[string]int{
	"a": 1, "an": 1, "one": 1, "another": 1, "some": 1, "two": 2,
	"couple": 2, "three": 3, "few": 3, "four": 4, "five": 5, "six": 6,
	"seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

var fillers = set("of", "more", "extra", "additional", "fresh")

// notItems are never the thing asked for: "one moment please", "I want
// it", "another day please".
var notItems = set("it", "that", "this", "them", "those", "one", "moment",
	"minute", "minutes", "second", "seconds", "sec", "day", "days", "night",
	"time", "hour", "hours", "help", "all", "everything", "nothing", "else",
	"yes", "no", "ok", "okay", "thanks", "sure", "hello", "hi", "sorry",
	"again")

// notFirstWords start replies and commands, never a bare request.
var notFirstWords = set("just", "repeat", "cancel", "stop", "help", "thanks",
	"thank", "yes", "no", "ok", "okay", "sorry", "again", "that", "turn",
	"switch", "sure", "hello", "hi", "good")

var verbs = set("is", "are", "was", "were", "am", "be", "been", "do", "does",
	"did", "have", "has")

var bareStarts = set("more", "extra", "another")

// bareWordLimit is the most words a request without "I need" or "can I
// get" may name: "two more towels" is a request, a long sentence isn't.
const bareWordLimit = 4

// Parse reads the things asked for in what was said, in order. It reports
// false when what was said isn't a request for something, so a device
// command or a question can be tried instead.
//
// A sentence with no opener such as "I need" or "can I get" counts only
// when it starts like a request ("two more towels", "extra pillows") or
// is a short "... please" that doesn't start like a reply or a command.
func Parse(heard string) ([]Ask, bool) {
	text := notLetter.ReplaceAllString(strings.ToLower(heard), " ")
	text = strings.TrimSpace(spaces.ReplaceAllString(text, " "))
	text = wake.ReplaceAllString(text, "")

	var request string
	if m := lead.FindStringSubmatch(text); m != nil {
		request = m[2]
		if strings.HasPrefix(request, "to ") {
			return nil, false
		}
	} else {
		if !isBareRequest(text) {
			return nil, false
		}
		request = text
	}
	rest := strings.TrimSpace(spaces.ReplaceAllString(courtesy.ReplaceAllString(request, " "), " "))
	var asks []Ask
	for _, part := range separator.Split(rest, -1) {
		if ask, ok := readAsk(strings.TrimSpace(part)); ok {
			asks = append(asks, ask)
		}
	}
	return asks, len(asks) > 0
}

func isBareRequest(text string) bool {
	words := strings.Fields(courtesy.ReplaceAllString(text, " "))
	if len(words) == 0 || slices.ContainsFunc(words, func(w string) bool { return verbs[w] }) {
		return false
	}
	items := words
	for len(items) > 0 && (isQuantity(items[0]) || fillers[items[0]] || bareStarts[items[0]]) {
		items = items[1:]
	}
	if len(items) > bareWordLimit {
		return false
	}
	first := words[0]
	if _, err := strconv.Atoi(first); err == nil {
		return true
	}
	if _, ok := quantities[first]; ok || bareStarts[first] {
		return true
	}
	return strings.HasSuffix(text, " please") && !notFirstWords[first]
}

func readAsk(part string) (Ask, bool) {
	words := strings.Fields(part)
	quantity := 1
	if len(words) > 1 && words[0] == "a" && (words[1] == "couple" || words[1] == "few") {
		words = words[1:]
	}
	if len(words) > 0 {
		if n, ok := quantityOf(words[0]); ok {
			quantity = n
			words = words[1:]
		} else if len(words) > 1 {
			if n, ok := quantityOf(words[len(words)-1]); ok {
				quantity = n
				words = words[:len(words)-1]
			}
		}
	}
	for len(words) > 0 && fillers[words[0]] {
		words = words[1:]
	}
	if len(words) == 0 || quantity < 1 || !slices.ContainsFunc(words, func(w string) bool { return !notItems[w] }) {
		return Ask{}, false
	}
	return Ask{Quantity: quantity, Words: strings.Join(words, " ")}, true
}

func quantityOf(word string) (int, bool) {
	if n, err := strconv.Atoi(word); err == nil {
		return n, true
	}
	n, ok := quantities[word]
	return n, ok
}

func isQuantity(word string) bool {
	_, ok := quantityOf(word)
	return ok
}

func longestFirst(phrases []string) []string {
	sorted := slices.Clone(phrases)
	slices.SortStableFunc(sorted, func(a, b string) int { return len(b) - len(a) })
	return sorted
}

func set(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}
