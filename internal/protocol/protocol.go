// Package protocol is the wire format between a floe backend and its native UI. See docs/protocol.md.
//
// A frame is: header length (uint32, little endian), body length (uint32, little endian), header (JSON), body (raw bytes).
package protocol

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

// Version changes only when the two sides can no longer understand each other.
const Version = 1

const (
	// MaxHeader bounds the JSON header of a frame.
	MaxHeader = 1 << 20
	// MaxBody bounds the body of a frame: uploads and downloads travel whole.
	MaxBody = 256 << 20
)

// Frame types.
const (
	// UI to backend.
	Call     = "call"
	HTTP     = "http"
	Cancel   = "cancel"
	Shutdown = "shutdown"
	Reply    = "reply"     // answers a host request
	HostFail = "hosterror" // answers a host request that failed
	// Event goes both ways.
	// Backend to UI.
	Ready    = "ready"
	Fatal    = "fatal"
	Result   = "result"
	Error    = "error"
	Response = "response"
	Event    = "event"
	Host     = "host" // asks the UI to do something: a window or dialog operation
)

// Header describes a frame. Only the fields its type uses are set.
type Header struct {
	Type    string              `json:"t"`
	ID      uint64              `json:"id,omitempty"`
	Method  string              `json:"method,omitempty"`
	Path    string              `json:"path,omitempty"`
	Status  int                 `json:"status,omitempty"`
	Headers map[string][]string `json:"headers,omitempty"`
	Name    string              `json:"name,omitempty"`
	Code    string              `json:"code,omitempty"`
	Message string              `json:"message,omitempty"`
	// ready only
	Protocol int    `json:"protocol,omitempty"`
	Version  string `json:"version,omitempty"`
}

// Read returns the next frame. io.EOF means the other side closed cleanly between frames.
func Read(r io.Reader) (Header, []byte, error) {
	var h Header
	var sizes [8]byte
	if _, err := io.ReadFull(r, sizes[:]); err != nil {
		return h, nil, err
	}
	hn := binary.LittleEndian.Uint32(sizes[0:4])
	bn := binary.LittleEndian.Uint32(sizes[4:8])
	if hn == 0 || hn > MaxHeader || bn > MaxBody {
		return h, nil, fmt.Errorf("floe: frame out of bounds (header %d, body %d)", hn, bn)
	}
	buf := make([]byte, int(hn)+int(bn))
	if _, err := io.ReadFull(r, buf); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return h, nil, err
	}
	if err := json.Unmarshal(buf[:hn], &h); err != nil {
		return h, nil, fmt.Errorf("floe: bad frame header: %w", err)
	}
	return h, buf[hn:], nil
}

// Writer writes frames from many goroutines without interleaving them.
type Writer struct {
	mu sync.Mutex
	w  io.Writer
}

// NewWriter returns a Writer on w.
func NewWriter(w io.Writer) *Writer { return &Writer{w: w} }

// Write sends one frame.
func (w *Writer) Write(h Header, body []byte) error {
	head, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if len(head) > MaxHeader || len(body) > MaxBody {
		return fmt.Errorf("floe: frame too large (header %d, body %d)", len(head), len(body))
	}
	prefix := make([]byte, 8, 8+len(head))
	binary.LittleEndian.PutUint32(prefix[0:4], uint32(len(head)))
	binary.LittleEndian.PutUint32(prefix[4:8], uint32(len(body)))
	prefix = append(prefix, head...)
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err := w.w.Write(prefix); err != nil {
		return err
	}
	if len(body) > 0 {
		_, err = w.w.Write(body)
	}
	return err
}
