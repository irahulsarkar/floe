package floe

import (
	"strconv"
	"strings"
	"testing"

	"floe/internal/protocol"
	"floe/ui"
)

func TestViewRendersThenPatches(t *testing.T) {
	a := New(Options{Name: "t"})
	count := 0
	a.Mount(MainWindow, func() *ui.Node {
		return ui.Column(ui.Text(strconv.Itoa(count)), ui.Button("Add", func() { count++ }).WithKey("add"))
	})
	send, next := drive(t, a)
	send(protocol.Header{Type: protocol.Event, Name: "ui.ready"}, `"main"`)
	if h, body := next(); h.Name != "ui.render" || !strings.Contains(body, `"schemaVersion":"1.0"`) {
		t.Fatalf("got %+v %s", h, body)
	}
	send(protocol.Header{Type: protocol.Event, Name: "ui.event"}, `{"window":"main","key":"add","event":"click"}`)
	h, body := next()
	if h.Name != "ui.patch" || !strings.Contains(body, `"op":"setProps"`) || !strings.Contains(body, `"value":"1"`) || strings.Contains(body, "Add") {
		t.Fatalf("got %+v %s", h, body)
	}
}
