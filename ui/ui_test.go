package ui

import (
	"encoding/json"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

// apply is what a renderer does with patches.
func apply(t *testing.T, root *Node, patches []Patch) *Node {
	t.Helper()
	var parentOf func(n *Node, key string) (*Node, int)
	parentOf = func(n *Node, key string) (*Node, int) {
		for i, c := range n.Children {
			if c.Key == key {
				return n, i
			}
			if p, j := parentOf(c, key); p != nil {
				return p, j
			}
		}
		return nil, 0
	}
	for _, p := range patches {
		switch p.Op {
		case OpSetProps:
			Find(root, p.Key).Props = maps.Clone(p.Props)
		case OpInsert:
			n := Find(root, p.Key)
			n.Children = slices.Insert(n.Children, p.Index, clone(p.Node))
		case OpRemove:
			n, i := parentOf(root, p.Key)
			n.Children = slices.Delete(n.Children, i, i+1)
		case OpMove:
			n, i := parentOf(root, p.Key)
			c := n.Children[i]
			n.Children = slices.Insert(slices.Delete(n.Children, i, i+1), p.Index, c)
		case OpReplace:
			if root.Key == p.Key {
				root = clone(p.Node)
				continue
			}
			n, i := parentOf(root, p.Key)
			n.Children[i] = clone(p.Node)
		default:
			t.Fatalf("unknown op %q", p.Op)
		}
	}
	return root
}

func clone(n *Node) *Node {
	raw, _ := json.Marshal(n)
	var out Node
	_ = json.Unmarshal(raw, &out)
	return &out
}

func random(r *rand.Rand) *Node {
	var children []*Node
	for _, i := range r.Perm(8)[:r.IntN(8)] {
		key := "k" + strconv.Itoa(i)
		var c *Node
		switch r.IntN(3) {
		case 0:
			c = Text(strconv.Itoa(r.IntN(3)))
		case 1:
			c = Button("b", func() {})
		default:
			c = Column(Text(strconv.Itoa(r.IntN(3))))
		}
		if r.IntN(4) > 0 {
			c.WithKey(key)
		}
		children = append(children, c)
	}
	return Column(children...)
}

func TestPatchesReproduceTheNewTree(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 3000 {
		old, next := random(r), random(r)
		if err := Prepare(old); err != nil {
			t.Fatal(err)
		}
		if err := Prepare(next); err != nil {
			t.Fatal(err)
		}
		got, _ := json.Marshal(apply(t, clone(old), Diff(old, next)))
		want, _ := json.Marshal(next)
		if string(got) != string(want) {
			t.Fatalf("case %d\n got %s\nwant %s", i, got, want)
		}
	}
}

func TestOneChangedPropertyIsOnePatch(t *testing.T) {
	view := func(n string) *Node {
		root := Column(Text(n), Button("Add", func() {}))
		if err := Prepare(root); err != nil {
			t.Fatal(err)
		}
		return root
	}
	p := Diff(view("1"), view("2"))
	if len(p) != 1 || p[0].Op != OpSetProps || p[0].Props["value"] != "2" {
		t.Fatalf("got %+v", p)
	}
}

func TestInvalidTrees(t *testing.T) {
	deep := Text("x")
	for range MaxDepth {
		deep = Column(deep)
	}
	for name, root := range map[string]*Node{
		"nil":            nil,
		"duplicate keys": Column(Text("a").WithKey("x"), Text("b").WithKey("x")),
		"unknown type":   {Type: "marquee"},
		"leaf children":  {Type: TypeText, Children: []*Node{Text("a")}},
		"too deep":       deep,
	} {
		if Prepare(root) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
