//go:build !(windows || linux || darwin)

package crypt

import "testing"

// fenced has no fences here.
func fenced(_ testing.TB, pages int) []byte { return make([]byte, pages*(4<<10)) }
