package request

import (
	"maps"
	"regexp"
	"strings"
)

// Item is something a department provides. Keywords are other words for
// it: "toothbrush" for a "Dental kit".
type Item struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Keywords []string `json:"keywords,omitempty"`
}

// Department provides a catalogue of items.
type Department struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Items []Item `json:"items"`
	// Open says the department takes requests now.
	Open bool `json:"open"`
	// CoveredWhenClosed says someone else takes its requests while it is
	// closed (a front desk, say), so they can still be sent.
	CoveredWhenClosed bool `json:"coveredWhenClosed,omitempty"`
}

func (d Department) canSendNow() bool { return d.Open || d.CoveredWhenClosed }

// Line is an item and how many of it.
type Line struct {
	Item     Item `json:"item"`
	Quantity int  `json:"quantity"`
}

// Order is what goes to one department.
type Order struct {
	Department Department `json:"department"`
	Lines      []Line     `json:"lines"`
}

// Plan is what to do with a spoken request: Ready, NotOffered or
// DepartmentClosed.
type Plan interface{ plan() }

// Ready is one order per department, in the order the departments were
// given, ready to confirm and send.
type Ready struct{ Orders []Order }

// NotOffered means nothing in any catalogue matches Words.
type NotOffered struct{ Words string }

// DepartmentClosed means the item's department is closed and nobody
// covers it.
type DepartmentClosed struct{ Department string }

func (Ready) plan()            {}
func (NotOffered) plan()       {}
func (DepartmentClosed) plan() {}

// Covered names the departments that are closed now but whose requests
// someone else takes, so the reply can say who will bring them.
func (r Ready) Covered() []string {
	var names []string
	for _, o := range r.Orders {
		if !o.Department.Open && o.Department.CoveredWhenClosed {
			names = append(names, o.Department.Name)
		}
	}
	return names
}

// ignored are words that never tell items apart: "extra pillow" and
// "pillow" ask for the same thing, "fresh towels" for towels.
var ignored = set("the", "my", "me", "for", "to", "some", "more", "extra",
	"new", "fresh", "clean", "please", "room", "set", "piece")

var (
	notLetters  = regexp.MustCompile(`[^a-z]+`)
	pluralEsEnd = regexp.MustCompile(`(s|x|z|ch|sh)es$`)
)

// exactBonus lifts an exact name or keyword above any partial overlap.
const exactBonus = 10

// Match sends each thing asked for to the department whose catalogue
// lists it. An exact name or keyword beats a partial overlap of words;
// among equal matches the item with the fewest words wins, and then the
// one whose words are exactly what was said ("pillow" over "extra
// pillow"). Things from different departments become one order each, and
// the same item asked twice adds up.
func Match(asks []Ask, departments []Department) Plan {
	lines := map[string][]Line{}
	for _, ask := range asks {
		spoken := stems(ask.Words, true)
		if len(spoken) == 0 {
			return NotOffered{Words: ask.Words}
		}
		type candidate struct {
			department Department
			item       Item
			score      int
			size       int
		}
		var top []candidate
		for _, d := range departments {
			for _, item := range d.Items {
				score := scoreOf(spoken, item)
				if score == 0 {
					continue
				}
				c := candidate{d, item, score, len(stems(item.Name, true))}
				switch {
				case len(top) == 0 || score > top[0].score:
					top = []candidate{c}
				case score == top[0].score:
					top = append(top, c)
				}
			}
		}
		if len(top) == 0 {
			return NotOffered{Words: ask.Words}
		}
		tightest := top[0].size
		for _, c := range top {
			tightest = min(tightest, c.size)
		}
		said := stems(ask.Words, false)
		var pick *candidate
		for i, c := range top {
			if c.size != tightest {
				continue
			}
			if pick == nil {
				pick = &top[i]
			}
			if maps.Equal(stems(c.item.Name, false), said) {
				pick = &top[i]
				break
			}
		}
		if !pick.department.canSendNow() {
			return DepartmentClosed{Department: pick.department.Name}
		}
		added := false
		for i, l := range lines[pick.department.ID] {
			if l.Item.ID == pick.item.ID {
				lines[pick.department.ID][i].Quantity += ask.Quantity
				added = true
			}
		}
		if !added {
			lines[pick.department.ID] = append(lines[pick.department.ID], Line{Item: pick.item, Quantity: ask.Quantity})
		}
	}
	var orders []Order
	for _, d := range departments {
		if l, ok := lines[d.ID]; ok {
			orders = append(orders, Order{Department: d, Lines: l})
		}
	}
	return Ready{Orders: orders}
}

func scoreOf(spoken map[string]bool, item Item) int {
	best := 0
	for _, phrase := range append([]string{item.Name}, item.Keywords...) {
		words := stems(phrase, true)
		if len(words) == 0 {
			continue
		}
		overlap := 0
		for w := range words {
			if spoken[w] {
				overlap++
			}
		}
		if overlap == 0 {
			continue
		}
		score := overlap
		if len(words) == len(spoken) && overlap == len(words) {
			score += exactBonus
		}
		best = max(best, score)
	}
	return best
}

// stems are the singular forms of a text's words. Without dropIgnored
// every word counts, so "Pillow" and "Extra pillow" stay different when
// breaking a tie.
func stems(text string, dropIgnored bool) map[string]bool {
	out := map[string]bool{}
	for _, word := range notLetters.Split(strings.ToLower(text), -1) {
		if len(word) > 1 && !(dropIgnored && ignored[word]) {
			out[singular(word)] = true
		}
	}
	return out
}

func singular(word string) string {
	switch {
	case len(word) > 4 && strings.HasSuffix(word, "ies"):
		return word[:len(word)-3] + "y"
	case len(word) > 3 && pluralEsEnd.MatchString(word):
		return word[:len(word)-2]
	case len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss"):
		return word[:len(word)-1]
	}
	return word
}
