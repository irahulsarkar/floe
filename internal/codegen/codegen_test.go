package codegen

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

type Base struct {
	ID int64 `json:"id"`
}

type Node struct {
	Base
	Title    string    `json:"title"`
	Children []*Node   `json:"children"`
	Made     time.Time `json:"made_at"`
	Secret   string    `json:"-"`
	private  int
}

type Tree struct{}

func (*Tree) Load(name string, params map[string]int) (*Node, error) { return nil, nil }
func (*Tree) Save(n Node)                                            {}

func TestGenerate(t *testing.T) {
	typ := reflect.TypeFor[*Tree]()
	load, _ := typ.MethodByName("Load")
	save, _ := typ.MethodByName("Save")
	got := Generate("My.App", []Method{
		{Service: "Tree", Decl: save, In: []reflect.Type{reflect.TypeFor[Node]()}},
		{Service: "Tree", Decl: load, In: []reflect.Type{reflect.TypeFor[string](), reflect.TypeFor[map[string]int]()}, Out: reflect.TypeFor[*Node]()},
	})
	for _, want := range []string{
		"namespace My.App;",
		"public TreeService Tree { get; }",
		// real parameter names, read from the source; a C# keyword is escaped
		"public Task<Node?> LoadAsync(string name, Dictionary<string, long>? @params, CancellationToken cancellationToken = default)",
		`_backend.InvokeAsync<Node?>("Tree.Load", new object?[] { name, @params }, cancellationToken);`,
		"public Task SaveAsync(Node n, CancellationToken cancellationToken = default)",
		`[JsonPropertyName("id")]`,
		"public long Id { get; init; }",
		"public List<Node?>? Children { get; init; }",
		`[JsonPropertyName("made_at")]`,
		"public DateTimeOffset MadeAt { get; init; }",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Secret", "Private", "public sealed record Base"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("should not contain %q", unwanted)
		}
	}
}
