//go:build !(amd64 || arm64)

package vm

// guard is for compiled code, which there is none of here.
func guard() *uintptr { return new(uintptr) }
