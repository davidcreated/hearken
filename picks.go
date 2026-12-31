package hearken

// MaxPicks is how many spoken names Picks remembers.
const MaxPicks = 30

// Pick is the mode last chosen for a spoken name.
type Pick struct {
	Name   string `json:"name"`
	ModeID string `json:"modeId"`
}

// Picks remembers which mode was picked for each spoken name ("home" meant
// the Kitchen's Home last time), newest first, so ChooseMode can go
// straight there next time. Storing it is up to the caller; it marshals to
// JSON. Keep it per user.
type Picks []Pick

// Lookup returns the mode ID last picked for what was said.
func (p Picks) Lookup(spoken string) (string, bool) {
	name := Normalize(spoken)
	for _, pick := range p {
		if pick.Name == name {
			return pick.ModeID, true
		}
	}
	return "", false
}

// Remember returns the picks with this one first, replacing any earlier
// pick for the same name and dropping the oldest past MaxPicks.
func (p Picks) Remember(spoken, modeID string) Picks {
	name := Normalize(spoken)
	next := Picks{{Name: name, ModeID: modeID}}
	for _, pick := range p {
		if len(next) == MaxPicks {
			break
		}
		if pick.Name != name {
			next = append(next, pick)
		}
	}
	return next
}
