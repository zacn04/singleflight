//go:build darwin && cgo

// This interface is linked into the Mac guard. It is not a native host.
package main

import "C"

import (
	"encoding/json"
	"os"
	"unsafe"

	"singleflight/internal/coordinator"
	"singleflight/internal/local"
)

//export SFRequest
func SFRequest(data unsafe.Pointer, size C.int) *C.char {
	if data == nil || size <= 0 || size > 16384 {
		return nil
	}
	d, err := local.Home()
	if err != nil {
		return nil
	}
	if info, err := os.Lstat(d.Path("config.toml")); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	var m struct {
		Op, Key, Ticket, Idea string
		App                   coordinator.App
	}
	if json.Unmarshal(C.GoBytes(data, size), &m) != nil {
		return nil
	}
	s := coordinator.New(d)
	var v coordinator.View
	switch m.Op {
	case "park":
		_, err = s.Ideas("park", m.Idea)
		v.State = "ok"
	case "status":
		if m.App != "" {
			c, e := coordinator.ReadConfig(d)
			if e != nil || !m.App.Mac() {
				return nil
			}
			if !c.Enabled(m.App) {
				v.State = "disabled"
				break
			}
		}
		v, err = s.Status()
	default:
		v, err = s.Window(m.App, os.Getpid(), m.Key, m.Op, m.Ticket)
	}
	if err != nil {
		return nil
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return C.CString(string(out))
}

func main() {}
