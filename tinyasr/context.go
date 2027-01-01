package tinyasr

import "strings"

// Context is the words to bias recognition towards. TinyASR weighs its
// three context fields differently (title 2.0, caption 1.3, description
// 1.0), keeps the 32 rarest words across them and drops words its
// vocabulary already knows well, so everything can be passed and the
// names commands target go in the field it trusts most.
type Context struct {
	// Names of devices, spaces and their nicknames; a brand or product
	// name can go first, in its own casing, since a CamelCase word in the
	// title is kept even when the model knows it as one piece.
	Names []string
	// Modes and the names they answer to.
	Modes []string
	// Phrases such as shortcuts.
	Phrases []string
}

// Title is the highest-priority field: the names.
func (c Context) Title() string { return joined(c.Names) }

// Caption is the middle field: the modes.
func (c Context) Caption() string { return joined(c.Modes) }

// Description is the lowest-priority field: the phrases.
func (c Context) Description() string { return joined(c.Phrases) }

func joined(words []string) string {
	seen := map[string]bool{}
	var out []string
	for _, w := range words {
		w = strings.TrimSpace(w)
		if w != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return strings.Join(out, ", ")
}
