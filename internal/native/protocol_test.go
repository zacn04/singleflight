package native

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singleflight/internal/coordinator"
	"singleflight/internal/local"
)

func frame(raw string) *bytes.Buffer {
	var b bytes.Buffer
	binary.Write(&b, binary.NativeEndian, uint32(len(raw)))
	b.WriteString(raw)
	return &b
}

func response(t *testing.T, s coordinator.Store, raw string) coordinator.View {
	t.Helper()
	var out bytes.Buffer
	input := frame(raw)
	input.Write(frame(`{"op":"park","idea":"smuggled"}`).Bytes())
	if err := Serve(s, Origin, input, &out); err != nil {
		t.Fatal(err)
	}
	var n uint32
	if err := binary.Read(&out, binary.NativeEndian, &n); err != nil {
		t.Fatal(err)
	}
	if out.Len() != int(n) || input.Len() == 0 {
		t.Fatal("frame boundary ignored")
	}
	if strings.Contains(out.String(), "SECRET") || strings.Contains(out.String(), string(s.Dir)) {
		t.Fatal("echoed private input")
	}
	var v coordinator.View
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRejectMalformedUnauthorizedOrUnsafeRequests(t *testing.T) {
	s := coordinator.New(local.Dir(filepath.Join(t.TempDir(), "state")))
	for _, origin := range []string{"", "https://chatgpt.com/", Origin + "evil", strings.TrimSuffix(Origin, "/")} {
		if Serve(s, origin, frame(`{"op":"park","idea":"SECRET"}`), io.Discard) == nil {
			t.Fatal("accepted wrong origin")
		}
	}
	for _, in := range []io.Reader{bytes.NewReader(nil), frame(""), frame(strings.Repeat("x", MaxFrame+1)), io.LimitReader(frame("abc"), 5)} {
		if Serve(s, Origin, in, io.Discard) == nil {
			t.Fatal("accepted bad frame")
		}
	}
	for _, payload := range []string{
		"not json", `null`, `{"op":"run","command":"SECRET"}`, `{"op":"disable"}`,
		`{"op":"release","id":"SECRET"}`, `{"op":"acquire","app":"codex","pid":1}`,
		`{"op":"acquire","app":"claude_code"}`, `{"op":"acquire","app":"chatgpt","key":"SECRET"}`,
		`{"op":"park","idea":"SECRET","url":"SECRET"}`, `{"op":"park","idea":"SECRET"}{}`,
		`{"op":"status","prompt":"SECRET"}`, `{"op":"leave","owner":"SECRET"}`,
		`{"op":"acquire","app":"mac_opencode","pid":42,"key":"456789abcd0123456789abcd01234567"}`,
		`{"op":"create","app":"mac_chatgpt"}`, `{"op":"activity-on"}`, `{"op":"activity-clear"}`,
	} {
		if v := response(t, s, payload); v.State != "unavailable" {
			t.Fatal("accepted", payload)
		}
	}
	if _, err := os.Stat(string(s.Dir)); !os.IsNotExist(err) {
		t.Fatal("rejected messages wrote local files")
	}
}

func TestIdeaIsLiteralAndOneMessageOnly(t *testing.T) {
	s := coordinator.New(local.Dir(filepath.Join(t.TempDir(), "state")))
	if v := response(t, s, `{"op":"park","idea":"$(echo SECRET) ∫"}`); v.State != "ok" {
		t.Fatal(v)
	}
	ideas, err := s.Ideas("list", "")
	if err != nil || len(ideas) != 1 || ideas[0].Text != "$(echo SECRET) ∫" {
		t.Fatal(ideas, err)
	}
}
