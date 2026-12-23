// Package native implements the shared browser protocol and Chromium framing.
// Nothing here knows how to launch a process or interpret a command line.
package native

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"singleflight/internal/coordinator"
)

const MaxFrame = 16 << 10

type message struct {
	Op     string          `json:"op"`
	App    coordinator.App `json:"app,omitempty"`
	Owner  string          `json:"owner,omitempty"`
	Key    string          `json:"key,omitempty"`
	From   string          `json:"from,omitempty"`
	Ticket string          `json:"ticket,omitempty"`
	Idea   string          `json:"idea,omitempty"`
}

func handle(s coordinator.Store, b []byte) (coordinator.View, error) {
	var m message
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	invalid := errors.New("invalid request")
	if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF {
		return coordinator.View{}, invalid
	}
	ok := coordinator.View{State: "ok"}
	switch m.Op {
	case "acquire", "renew":
		if !m.App.Browser() || m.Idea != "" {
			return coordinator.View{}, invalid
		}
		return s.Acquire(coordinator.Request{App: m.App, Owner: m.Owner, Key: m.Key, From: m.From, Ticket: m.Ticket, Renew: m.Op == "renew"})
	case "leave":
		if m != (message{Op: "leave", Owner: m.Owner, Key: m.Key}) {
			return coordinator.View{}, invalid
		}
		return ok, s.Leave(m.Owner, m.Key)
	case "park":
		if m != (message{Op: "park", Idea: m.Idea}) {
			return coordinator.View{}, invalid
		}
		_, err := s.Ideas("park", m.Idea)
		return ok, err
	case "status":
		if m != (message{Op: "status"}) {
			return coordinator.View{}, invalid
		}
		return s.Status()
	}
	return coordinator.View{}, invalid
}

// Reply accepts one bounded JSON object from a trusted transport. Never
// report inputs, local paths, or underlying OS errors back to a browser.
func Reply(s coordinator.Store, raw []byte) []byte {
	if len(raw) > 0 && len(raw) <= MaxFrame {
		if result, err := handle(s, raw); err == nil {
			if response, err := json.Marshal(result); err == nil && len(response) <= 1<<20 {
				return response
			}
		}
	}
	return []byte(`{"state":"unavailable"}`)
}

// Serve processes exactly one frame per sendNativeMessage.
func Serve(s coordinator.Store, origin string, in io.Reader, out io.Writer) error {
	if origin != Origin {
		return errors.New("unrecognized extension origin")
	}
	var size uint32
	if err := binary.Read(in, binary.NativeEndian, &size); err != nil {
		return err
	}
	if size == 0 || size > MaxFrame {
		return errors.New("invalid frame length")
	}
	raw := make([]byte, size)
	if _, err := io.ReadFull(in, raw); err != nil {
		return err
	}
	response := Reply(s, raw)
	if err := binary.Write(out, binary.NativeEndian, uint32(len(response))); err != nil {
		return err
	}
	_, err := out.Write(response)
	return err
}
