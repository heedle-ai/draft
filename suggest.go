// Package draft — suggest.go is "did you mean" (roadmap 12.4): a name a
// program uses that isn't known is answered with the closest names that
// are, so a typo is fixed at once rather than looked up in the whole list.
package draft

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/heedle-ai/sley"
)

const (
	// SuggestWithin is how far, in edits (sley.Distance: an insertion, a
	// deletion, a substitution or a swap of two neighbours), a known name
	// may be from the one written to be suggested for it. A short name
	// gets less: see suggestWithin.
	SuggestWithin = 2
	// MaxSuggestions bounds how many names one error suggests.
	MaxSuggestions = 3
)

// suggestWithin is how many edits away a suggestion for name may be:
// SuggestWithin, but never more than a third of name's runes, and one for
// a name under six. Two edits to a three-letter name is most of it: "get"
// isn't "act".
func suggestWithin(name string) int {
	return min(SuggestWithin, max(1, utf8.RuneCountInString(name)/3))
}

// closest returns the names in known nearest to name: those within
// suggestWithin(name) edits of it, at most MaxSuggestions, closest first,
// equally close ones in byte order. Every name it returns is one of
// known, each once, and the order known comes in doesn't matter: the same
// name and the same known names always give the same answer.
func closest(name string, known []string) []string {
	type near struct {
		name string
		d    int
	}
	var found []near
	seen := map[string]bool{}
	within := suggestWithin(name)
	for _, k := range known {
		if seen[k] {
			continue
		}
		seen[k] = true
		if d, ok := sley.Distance(name, k, within); ok {
			found = append(found, near{k, d})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].d != found[j].d {
			return found[i].d < found[j].d
		}
		return found[i].name < found[j].name
	})
	if len(found) > MaxSuggestions {
		found = found[:MaxSuggestions]
	}
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.name
	}
	return out
}

// didYouMean is the question an error asks for names: "did you mean a?",
// "did you mean a or b?", "did you mean a, b or c?", each name with
// prefix (":" for an option); "" for no names.
func didYouMean(prefix string, names []string) string {
	if len(names) == 0 {
		return ""
	}
	with := make([]string, len(names))
	for i, n := range names {
		with[i] = prefix + n
	}
	if len(with) == 1 {
		return "did you mean " + with[0] + "?"
	}
	return "did you mean " + strings.Join(with[:len(with)-1], ", ") + " or " + with[len(with)-1] + "?"
}

// callable are the names of known a program can call: every one but the
// reserved ones, which the parser reads as something else (Reserved).
func callable(known []string) []string {
	out := make([]string, 0, len(known))
	for _, k := range known {
		if !Reserved(k) {
			out = append(out, k)
		}
	}
	return out
}

// meant is what an error adds after a name that isn't one of known: ":
// did you mean …?" with the closest of them, or "" when none is close.
func meant(prefix, name string, known ...string) string {
	if q := didYouMean(prefix, closest(name, known)); q != "" {
		return ": " + q
	}
	return ""
}
