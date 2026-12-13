package floe

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"runtime/debug"
	"strconv"

	"floe/internal/protocol"
)

// localHost is what an in-process request says it was sent to.
const localHost = "app.localhost"

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.header }
func (r *recorder) WriteHeader(code int) {
	if r.status == 0 && code >= 200 {
		r.status = code
	}
}
func (r *recorder) Write(p []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	if r.body.Len()+len(p) > protocol.MaxBody {
		return 0, &Error{Code: "too_large", Message: "response too large"}
	}
	return r.body.Write(p)
}

// Flush is accepted and ignored: a response crosses to the UI whole.
func (r *recorder) Flush() {}

func (a *App) answerHTTP(ctx context.Context, w *protocol.Writer, h protocol.Header, body []byte) {
	if a.handler == nil {
		a.fail(w, h.ID, &Error{Code: "not_found", Message: "this application has no HTTP handler"})
		return
	}
	req, err := http.NewRequestWithContext(ctx, h.Method, "http://"+localHost+h.Path, bytes.NewReader(body))
	if err != nil {
		a.fail(w, h.ID, &Error{Code: "bad_request", Message: err.Error()})
		return
	}
	for name, values := range h.Headers {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	// The only caller is this application's own window: handlers that trust the local machine see it as such.
	req.RemoteAddr = "127.0.0.1:0"
	req.RequestURI = req.URL.RequestURI()
	if len(body) == 0 {
		req.Body, req.ContentLength = http.NoBody, 0
	} else {
		req.Body, req.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	}

	rec := &recorder{header: http.Header{}}
	func() {
		defer func() {
			if p := recover(); p != nil {
				a.log.Error("handler panicked", "path", h.Path, "panic", p, "stack", string(debug.Stack()))
				rec = &recorder{header: http.Header{}, status: http.StatusInternalServerError}
			}
		}()
		a.handler.ServeHTTP(rec, req)
	}()
	rec.WriteHeader(http.StatusOK)
	if rec.header.Get("Content-Type") == "" && rec.body.Len() > 0 {
		rec.header.Set("Content-Type", http.DetectContentType(rec.body.Bytes()))
	}
	rec.header.Set("Content-Length", strconv.Itoa(rec.body.Len()))
	if err := w.Write(protocol.Header{Type: protocol.Response, ID: h.ID, Status: rec.status, Headers: rec.header}, rec.body.Bytes()); err != nil {
		a.fail(w, h.ID, err)
	}
}
