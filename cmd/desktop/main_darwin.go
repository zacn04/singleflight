//go:build darwin && cgo

// The desktop window uses this in-process bridge. No network or IPC listener.
package main

import "C"

import (
	"encoding/json"

	"singleflight/internal/coordinator"
	"singleflight/internal/desktop"
	"singleflight/internal/local"
)

// SFDesktop returns a C string owned by the caller. Use a length for the value
// so a pasted NUL cannot truncate an idea before validation.
//
//export SFDesktop
func SFDesktop(op, data *C.char, size C.int) *C.char {
	if op == nil || data == nil || size < 0 || size > 8192 {
		return nil
	}
	d, err := local.Home()
	if err != nil {
		return nil
	}
	view := desktop.Request(coordinator.New(d), C.GoString(op), C.GoStringN(data, size))
	out, err := json.Marshal(view)
	if err != nil {
		return nil
	}
	return C.CString(string(out))
}

// Browser registration is available only to the local window, never to
// native messages. The window supplies a browser selector and no paths.
//
//export SFBrowser
func SFBrowser(selector *C.char) *C.char {
	d, err := local.Home()
	if err != nil || selector == nil {
		return nil
	}
	result, err := json.Marshal(desktop.ConnectBrowser(d, C.GoString(selector)))
	if err != nil {
		return nil
	}
	return C.CString(string(result))
}

func main() {}
