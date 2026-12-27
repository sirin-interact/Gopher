//go:build !amd64

package crypt

import "testing"

func forEachPath(t *testing.T, f func(*testing.T)) { t.Run("generic", f) }
