package codegen

import (
	"reflect"
	"strings"
	"testing"
)

type Task struct {
	Title string `json:"title"`
}

type taskSvc struct{}

func (*taskSvc) All() []Task { return nil }

func TestRecordDoesNotHideDotNetTask(t *testing.T) {
	m, _ := reflect.TypeFor[*taskSvc]().MethodByName("All")
	out := Generate("App", []Method{{Service: "taskSvc", Decl: m, Out: reflect.TypeFor[[]Task]()}})
	if strings.Contains(out, "record Task\n") || !strings.Contains(out, "record TaskRecord\n") || !strings.Contains(out, "Task<List<TaskRecord>?> AllAsync") {
		t.Fatalf("got\n%s", out)
	}
}
