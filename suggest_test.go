package draft_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/heedle-ai/draft"
	"github.com/heedle-ai/draft/registry"
	"github.com/heedle-ai/sley"
)

// manyCommands is a registry of the names given, each a command that
// compiles (it runs nothing here).
func manyCommands(names ...string) *registry.Registry {
	reg := registry.New()
	for _, n := range names {
		reg.MustRegister(registry.BuiltinSpec{Name: n, AgentID: "Echo", Backends: []registry.Backend{registry.BackendTemporal},
			ArgSchema: registry.ArgSchema{Variadic: true, VariadicType: registry.StringT}})
	}
	return reg
}

// symbol is a name the parser reads as a command's.
var symbol = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// unknown compiles a call of name against reg and gives the error it is
// refused with.
func unknown(t *testing.T, reg *registry.Registry, name string) *draft.UnknownBuiltinError {
	t.Helper()
	_, err := draft.Compile(context.Background(), reg, draft.Source("("+name+")"))
	var ube *draft.UnknownBuiltinError
	if !errors.As(err, &ube) {
		t.Fatalf("(%s): %v, want an UnknownBuiltinError", name, err)
	}
	return ube
}

// within is how many edits away a suggestion for name may be: two, never
// more than a third of its runes, and one for a name under six.
func within(name string) int {
	return min(draft.SuggestWithin, max(1, len([]rune(name))/3))
}

// TestInv_SuggestionsAreKnownNames: what an unknown command is answered
// with ("did you mean") is always names the registry has and a program
// can call, never the name written, never one a parser word hides; at
// most MaxSuggestions, each within SuggestWithin edits (one, for a name
// under six runes), closest first and equally close ones in byte order,
// with no closer name left out; and the same name with the same registry
// gives the same ones in the same order, whatever order the names were
// registered or listed in. (Roadmap 12.4.)
func TestInv_SuggestionsAreKnownNames(t *testing.T) {
	names := []string{"echo", "ask", "act", "agent", "browse", "container", "image", "source", "assess",
		"trip-planner", "trip-planer", "trip-plan", "tile-hunt", "tile-hunts", "tram-times", "triage", "triage-inbox",
		"if", "x1", "x2", "x3", "x4", "ünïcode", "par", "when", "pipe"} // the last three are reserved: registered, never callable
	reg := manyCommands(names...)
	rng := rand.New(rand.NewSource(12))
	alphabet := []rune("abcdeghiknoprstux-12ü")
	mutate := func(s string) string {
		r := []rune(s)
		for n := rng.Intn(3) + 1; n > 0 && len(r) > 0; n-- {
			i := rng.Intn(len(r))
			switch rng.Intn(4) {
			case 0:
				r = append(r[:i], r[i+1:]...)
			case 1:
				r = append(r[:i], append([]rune{alphabet[rng.Intn(len(alphabet))]}, r[i:]...)...)
			case 2:
				r[i] = alphabet[rng.Intn(len(alphabet))]
			default:
				if i+1 < len(r) {
					r[i], r[i+1] = r[i+1], r[i]
				}
			}
		}
		return string(r)
	}
	tried, suggested := 0, 0
	for i := 0; i < 4000; i++ {
		name := mutate(names[rng.Intn(len(names))])
		if _, known := reg.Lookup(name); known || draft.Reserved(name) || !symbol.MatchString(name) {
			continue
		}
		ube := unknown(t, reg, name)
		got := ube.Suggestions()
		tried++
		if len(got) > draft.MaxSuggestions {
			t.Fatalf("%q: %d suggestions %v, more than %d", name, len(got), got, draft.MaxSuggestions)
		}
		last := -1
		for j, s := range got {
			if _, ok := reg.Lookup(s); !ok || draft.Reserved(s) || s == name || slices.Contains(got[:j], s) {
				t.Fatalf("%q: suggestion %q isn't a known name a program can call, or comes twice (%v)", name, s, got)
			}
			d, ok := sley.Distance(name, s, within(name))
			if !ok {
				t.Fatalf("%q: suggestion %q is %d edits away", name, s, d)
			}
			if d < last || d == last && s < got[j-1] {
				t.Fatalf("%q: suggestions %v aren't closest first, then in byte order", name, got)
			}
			last = d
			// Using it compiles: it is a name that exists.
			if _, err := draft.Compile(context.Background(), reg, draft.Source("("+s+")")); err != nil {
				t.Fatalf("%q: suggestion %q doesn't compile: %v", name, s, err)
			}
		}
		// Nothing closer, or as close and earlier, was left out.
		for _, k := range reg.Names() {
			d, ok := sley.Distance(name, k, within(name))
			if !ok || draft.Reserved(k) || slices.Contains(got, k) {
				continue
			}
			if len(got) < draft.MaxSuggestions || d < last || d == last && k < got[len(got)-1] {
				t.Fatalf("%q: %q (%d edits) was left out of %v", name, k, d, got)
			}
		}
		// The same input, the same answer: again, and with the known
		// names in another order.
		back := slices.Clone(ube.Known)
		slices.Reverse(back)
		rng.Shuffle(len(ube.Known), func(a, b int) { ube.Known[a], ube.Known[b] = ube.Known[b], ube.Known[a] })
		for _, again := range [][]string{unknown(t, reg, name).Suggestions(), ube.Suggestions(), (&draft.UnknownBuiltinError{Name: name, Known: back}).Suggestions()} {
			if !reflect.DeepEqual(got, again) {
				t.Fatalf("%q: suggestions changed: %v, then %v", name, got, again)
			}
		}
		if len(got) > 0 {
			suggested++
		}
	}
	if tried < 2000 || suggested < 500 || suggested == tried {
		t.Fatalf("tried %d names, %d of them with suggestions: the check would be vacuous", tried, suggested)
	}
	// A known name listed twice is suggested once.
	if got := (&draft.UnknownBuiltinError{Name: "ecoh", Known: []string{"echo", "ask", "echo"}}).Suggestions(); !reflect.DeepEqual(got, []string{"echo"}) {
		t.Errorf("listed twice: %v", got)
	}
	// A name in runes, not bytes: one accent away is one edit.
	if got := (&draft.UnknownBuiltinError{Name: "unicode", Known: reg.Names()}).Suggestions(); !reflect.DeepEqual(got, []string{"ünïcode"}) {
		t.Errorf("unicode: %v", got)
	}
	// Equally close names come in byte order, and only the first three.
	if got := unknown(t, reg, "x0").Suggestions(); !reflect.DeepEqual(got, []string{"x1", "x2", "x3"}) {
		t.Errorf("x0: %v", got)
	}
	// Closest first: one edit before two, and two in byte order.
	if got := unknown(t, reg, "trip-planne").Suggestions(); !reflect.DeepEqual(got, []string{"trip-planner", "trip-plan", "trip-planer"}) {
		t.Errorf("trip-planne: %v", got)
	}
	// A reserved name is registered here but can never be called, so it is
	// never suggested ("pip" is one edit from pipe); and a short name two
	// edits from a command isn't it: "get" isn't "act", nor "say" "ask".
	for _, name := range []string{"pa", "whe", "pip", "get", "say", "scan", "q", "zz"} {
		if got := unknown(t, reg, name).Suggestions(); len(got) != 0 {
			t.Errorf("%s: suggested %v", name, got)
		}
	}
	// Six runes or more may be two edits away.
	if got := unknown(t, reg, "contanier").Suggestions(); !reflect.DeepEqual(got, []string{"container"}) {
		t.Errorf("contanier: %v", got)
	}
	if got := unknown(t, reg, "brwsee").Suggestions(); !reflect.DeepEqual(got, []string{"browse"}) {
		t.Errorf("brwsee: %v", got)
	}
}

// TestInv_UnknownNamesSayDidYouMean: an unknown command, block option,
// backend or mode is answered with the closest known ones, in the error
// it always gave: the error's type and the rest of its words stay, and a
// name close to nothing gets exactly the old message. (Roadmap 12.4.)
func TestInv_UnknownNamesSayDidYouMean(t *testing.T) {
	reg := manyCommands("echo", "ask", "act", "trip-planner", "tile-hunt")
	for src, want := range map[string]string{
		// A command: the suggestion, then the known list as before.
		`(pipe (echo "a") ecoh)`: `block 0: stage 1: unknown builtin "ecoh": did you mean echo? (known: act, ask, echo, tile-hunt, trip-planner)`,
		`(trip_planner "x")`:     `block 0: stage 0: unknown builtin "trip_planner": did you mean trip-planner? (known: act, ask, echo, tile-hunt, trip-planner)`,
		`(ak "x")`:               `block 0: stage 0: unknown builtin "ak": did you mean ask? (known: act, ask, echo, tile-hunt, trip-planner)`,
		`(at "x")`:               `block 0: stage 0: unknown builtin "at": did you mean act? (known: act, ask, echo, tile-hunt, trip-planner)`,
		`(asc "x")`:              `block 0: stage 0: unknown builtin "asc": did you mean ask? (known: act, ask, echo, tile-hunt, trip-planner)`,
		`(ast "x")`:              `block 0: stage 0: unknown builtin "ast": did you mean act or ask? (known: act, ask, echo, tile-hunt, trip-planner)`,
		// Close to nothing: byte for byte the message from before 12.4.
		`(pipe (echo "a") shout)`: `block 0: stage 1: unknown builtin "shout" (known: act, ask, echo, tile-hunt, trip-planner)`,
		// A block option, a backend and a mode.
		`(block :bakend temporal (echo "a"))`: `draft.Parse: block 0: 1:8: unknown option :bakend: did you mean :backend? (want :backend or :mode)`,
		`(block :mod static (echo "a"))`:      `draft.Parse: block 0: 1:8: unknown option :mod: did you mean :mode? (want :backend or :mode)`,
		`(block :engine memory (echo "a"))`:   `draft.Parse: block 0: 1:8: unknown option :engine (want :backend or :mode)`,
		`(block :backend tempral (echo "a"))`: `draft.Parse: block 0: 1:17: unknown backend "tempral": did you mean temporal? (want memory, temporal, or sibyl)`,
		`(block :backend k8s (echo "a"))`:     `draft.Parse: block 0: 1:17: unknown backend "k8s" (want memory, temporal, or sibyl)`,
		`(block :mode statik (echo "a"))`:     `draft.Parse: block 0: 1:14: unknown mode "statik": did you mean static? (want static or dynamic)`,
		`(block :mode eager (echo "a"))`:      `draft.Parse: block 0: 1:14: unknown mode "eager" (want static or dynamic)`,
	} {
		_, err := draft.Compile(context.Background(), reg, draft.Source(src))
		if err == nil || err.Error() != want {
			t.Errorf("%s:\n got %v\nwant %s", src, err, want)
		}
		var ube *draft.UnknownBuiltinError
		var pe draft.ParseError
		if strings.Contains(want, "unknown builtin") != errors.As(err, &ube) || strings.HasPrefix(want, "draft.Parse") != errors.As(err, &pe) {
			t.Errorf("%s: the error's type changed: %T", src, err)
		}
	}
	// Three, the most: closest first, then in byte order.
	_, err := draft.Compile(context.Background(), manyCommands("tile-hunt", "tile-hunts", "tile-hint", "tile-hunter", "tiles"), draft.Source(`(tile-hnt "x")`))
	if want := `block 0: stage 0: unknown builtin "tile-hnt": did you mean tile-hint, tile-hunt or tile-hunts? (known: tile-hint, tile-hunt, tile-hunter, tile-hunts, tiles)`; err == nil || err.Error() != want {
		t.Errorf("three:\n got %v\nwant %s", err, want)
	}
	// No commands at all: as before.
	if got := (&draft.UnknownBuiltinError{Name: "echo"}).Error(); got != `unknown builtin "echo" (no builtins registered)` {
		t.Errorf("no builtins: %s", got)
	}
}

func ExampleCompile_didYouMean() {
	_, err := draft.Compile(context.Background(), draft.DefaultRegistry(), draft.Source(`(pipe (echo "a") ecoh)`))
	fmt.Println(err)
	// Output: block 0: stage 1: unknown builtin "ecoh": did you mean echo? (known: echo)
}
