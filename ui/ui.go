// Package ui describes a user interface in Go. The description is a tree of nodes, the UI intermediate representation
// (docs/UI_IR.md), which a native renderer turns into the platform's own controls.
package ui

import (
	"fmt"
	"strconv"
)

// SchemaVersion identifies the shape of the tree, independently of the framework's version.
const SchemaVersion = "1.0"

// Limits a tree must stay within.
const (
	MaxDepth = 32
	MaxNodes = 5000
)

// Component types.
const (
	TypeColumn    = "column"
	TypeRow       = "row"
	TypeText      = "text"
	TypeButton    = "button"
	TypeTextInput = "textInput"
	TypeCheckbox  = "checkbox"
)

// Node is one component. Build nodes with the functions of this package.
type Node struct {
	Type     string         `json:"type"`
	Key      string         `json:"key"`
	Props    map[string]any `json:"props,omitempty"` // strings and booleans only
	Events   []string       `json:"events,omitempty"`
	Children []*Node        `json:"children,omitempty"`

	handlers map[string]func(value any)
}

// WithKey names a node. A key must be unique in its window; give one to every item of a list, so that moving an item
// moves its control. Without a key a node is known by its position.
func (n *Node) WithKey(key string) *Node { n.Key = key; return n }

// Column lays its children out from top to bottom. Nil children are skipped, which makes conditions easy to write.
func Column(children ...*Node) *Node { return &Node{Type: TypeColumn, Children: present(children)} }

// Row lays its children out from left to right.
func Row(children ...*Node) *Node { return &Node{Type: TypeRow, Children: present(children)} }

// Text shows a string.
func Text(value string) *Node { return &Node{Type: TypeText, Props: map[string]any{"value": value}} }

// Button calls click when pressed.
func Button(label string, click func()) *Node {
	n := &Node{Type: TypeButton, Props: map[string]any{"label": label}}
	if click != nil {
		n.on("click", func(any) { click() })
	}
	return n
}

// TextInput is a one-line field. changed is called with the new contents as the user types.
func TextInput(value, placeholder string, changed func(string)) *Node {
	n := &Node{Type: TypeTextInput, Props: map[string]any{"value": value, "placeholder": placeholder}}
	if changed != nil {
		n.on("change", func(v any) {
			if s, ok := v.(string); ok {
				changed(s)
			}
		})
	}
	return n
}

// Checkbox is a labelled box that is on or off.
func Checkbox(label string, checked bool, changed func(bool)) *Node {
	n := &Node{Type: TypeCheckbox, Props: map[string]any{"label": label, "checked": checked}}
	if changed != nil {
		n.on("change", func(v any) {
			if b, ok := v.(bool); ok {
				changed(b)
			}
		})
	}
	return n
}

func (n *Node) on(event string, fn func(any)) {
	n.Events = append(n.Events, event)
	n.handlers = map[string]func(any){event: fn}
}

func present(children []*Node) []*Node {
	out := make([]*Node, 0, len(children))
	for _, c := range children {
		if c != nil {
			out = append(out, c)
		}
	}
	return out
}

// Prepare gives every unnamed node its key and checks the tree. A renderer only ever receives prepared trees.
func Prepare(root *Node) error {
	if root == nil {
		return fmt.Errorf("ui: the view returned no node")
	}
	seen := map[string]bool{}
	var walk func(n *Node, position string, depth int) error
	walk = func(n *Node, position string, depth int) error {
		if depth > MaxDepth {
			return fmt.Errorf("ui: the tree is more than %d deep", MaxDepth)
		}
		if n.Key == "" {
			n.Key = position
		}
		if seen[n.Key] {
			return fmt.Errorf("ui: two nodes have the key %q", n.Key)
		}
		seen[n.Key] = true
		if len(seen) > MaxNodes {
			return fmt.Errorf("ui: more than %d nodes", MaxNodes)
		}
		switch n.Type {
		case TypeColumn, TypeRow:
		case TypeText, TypeButton, TypeTextInput, TypeCheckbox:
			if len(n.Children) > 0 {
				return fmt.Errorf("ui: a %s cannot have children", n.Type)
			}
		default:
			return fmt.Errorf("ui: unknown component %q", n.Type)
		}
		for i, c := range n.Children {
			// The type is part of the position: a text replaced by a button is a new control.
			if err := walk(c, n.Key+"/"+strconv.Itoa(i)+":"+c.Type, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root, "root", 1)
}

// Find returns the node with the key, or nil.
func Find(root *Node, key string) *Node {
	if root == nil || root.Key == key {
		return root
	}
	for _, c := range root.Children {
		if found := Find(c, key); found != nil {
			return found
		}
	}
	return nil
}

// Handle runs the node's handler for an event and reports whether it had one.
func (n *Node) Handle(event string, value any) bool {
	fn := n.handlers[event]
	if fn == nil {
		return false
	}
	fn(value)
	return true
}
