//go:build darwin && cgo

// The Safari companion links this library directly. No network, browser
// endpoint, subprocess, or command interpreter is involved.
package main

import "C"

import (
	"os"
	"unsafe"

	"singleflight/internal/coordinator"
	"singleflight/internal/local"
	"singleflight/internal/native"
)

// SFRequest returns a C string owned by its caller. Returning nil means the
// coordinator is unavailable. Don't recreate a purged install from the app.
//
//export SFRequest
func SFRequest(data unsafe.Pointer, size C.int) *C.char {
	if data == nil || size <= 0 || size > native.MaxFrame {
		return nil
	}
	d, err := local.Home()
	if err != nil {
		return nil
	}
	if info, err := os.Lstat(d.Path("config.toml")); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	return C.CString(string(native.Reply(coordinator.New(d), C.GoBytes(data, size))))
}

func main() {}
