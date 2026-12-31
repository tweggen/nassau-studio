package binding

import (
	"slices"

	"go.nassau-records.de/bahamas/internal/adapter"
	"go.nassau-records.de/bahamas/internal/syntax"
)

// Step says who has answered for a capability or a group. A text of an adapter can ask for others, and
// each of them is a step of its own.
type Step struct {
	About   string           // the capability or the group
	Row     string           // of the binding; empty if there is none and the default applies
	Adapter *adapter.Adapter // nil if the row says unavailable
	Alias   string           // the name that the binding has for the adapter
	Params  []UsedParam      // those that the text uses
	Drops   []string         // the given arguments that the tool cannot take, sorted
}

// UsedParam is a parameter that a text of an adapter uses, and where its value comes from.
type UsedParam struct {
	Name string
	From ParamSource
}

// ParamSource says where the value of a parameter comes from.
type ParamSource int

// Where the value of a parameter can come from.
const (
	FromDefault  ParamSource = iota // of the adapter
	FromBinding                     // from its file
	FromOverride                    // from what Load got besides the file
)

// Steps says how the binding answers for a placeholder. It asks for the answer in the same way as the
// compiler and writes down what happens, so it cannot say anything else. There are no steps if the binding
// has nothing to do with the placeholder, or nobody speaks for the group.
func (b *Binding) Steps(ph *syntax.Placeholder) []Step {
	var steps []Step
	r := resolver{b, nil, &steps}
	// The compiler has asked before, so an error can only mean that something is unavailable.
	switch ph.Kind {
	case syntax.Call:
		_, _ = r.Call(ph.Target, ph.Args)
	case syntax.GroupName:
		_, _, _ = r.Name(ph.Target)
	case syntax.Note:
		_, _, _ = r.Note(ph.Target, ph.Key)
	}
	return steps
}

func (r resolver) step(about, row string, a *bound) {
	if r.steps == nil {
		return
	}
	s := Step{About: about, Row: row}
	if a != nil {
		s.Adapter, s.Alias = a.Adapter, a.alias
		if a.noRow {
			s.Row = ""
		}
	}
	*r.steps = append(*r.steps, s)
}

// last is the step that has just begun. Before a text of an adapter asks for others, its own step is
// complete.
func (r resolver) last() *Step { return &(*r.steps)[len(*r.steps)-1] }

func (r resolver) params(a *bound, text adapter.Text) {
	if r.steps == nil {
		return
	}
	s := r.last()
	for _, part := range text {
		if ph := part.Placeholder; ph != nil && ph.Kind == syntax.Param {
			if p := (UsedParam{ph.Target, a.from[ph.Target]}); !slices.Contains(s.Params, p) {
				s.Params = append(s.Params, p)
			}
		}
	}
}

func (r resolver) drops(c adapter.Capability, args map[string]string) {
	if r.steps == nil {
		return
	}
	for _, name := range slices.Sorted(slices.Values(c.Drops)) {
		if _, ok := args[name]; ok {
			r.last().Drops = append(r.last().Drops, name)
		}
	}
}
