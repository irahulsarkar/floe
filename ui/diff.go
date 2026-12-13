package ui

import (
	"maps"
	"slices"
)

// Patch operations.
const (
	OpSetProps = "setProps" // Key, Props: the node's whole new property set
	OpInsert   = "insert"   // Key is the parent; Index, Node
	OpRemove   = "remove"   // Key
	OpMove     = "move"     // Key; Index within the same parent
	OpReplace  = "replace"  // Key, Node
)

// Patch is one change to a rendered tree. Patches apply in order.
type Patch struct {
	Op    string         `json:"op"`
	Key   string         `json:"key"`
	Index int            `json:"index"`
	Props map[string]any `json:"props,omitempty"`
	Node  *Node          `json:"node,omitempty"`
}

// Diff returns what turns the prepared tree old into the prepared tree next.
func Diff(old, next *Node) []Patch {
	var out []Patch
	diff(old, next, &out)
	return out
}

func diff(old, next *Node, out *[]Patch) {
	// Which events a control reports is fixed when it is made.
	if old.Key != next.Key || old.Type != next.Type || !slices.Equal(old.Events, next.Events) {
		*out = append(*out, Patch{Op: OpReplace, Key: old.Key, Node: next})
		return
	}
	if !maps.Equal(old.Props, next.Props) {
		*out = append(*out, Patch{Op: OpSetProps, Key: next.Key, Props: next.Props})
	}

	// Children are matched by key among siblings.
	wanted := map[string]bool{}
	for _, c := range next.Children {
		wanted[c.Key] = true
	}
	var current []*Node // the old children as the renderer has them at each step
	for _, c := range old.Children {
		if wanted[c.Key] {
			current = append(current, c)
		} else {
			*out = append(*out, Patch{Op: OpRemove, Key: c.Key})
		}
	}
	for i, c := range next.Children {
		at := slices.IndexFunc(current, func(o *Node) bool { return o.Key == c.Key })
		if at < 0 {
			*out = append(*out, Patch{Op: OpInsert, Key: next.Key, Index: i, Node: c})
			current = slices.Insert(current, i, c)
			continue
		}
		if at != i {
			*out = append(*out, Patch{Op: OpMove, Key: c.Key, Index: i})
			moved := current[at]
			current = slices.Insert(slices.Delete(current, at, at+1), i, moved)
		}
		diff(current[i], c, out)
	}
}
