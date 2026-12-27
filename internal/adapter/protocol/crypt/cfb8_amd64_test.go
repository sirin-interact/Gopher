package crypt

import "testing"

func forEachPath(t *testing.T, f func(*testing.T)) {
	if accelerated {
		t.Run("assembly", f)
	}
	defer func(v bool) { accelerated = v }(accelerated)
	accelerated = false
	t.Run("generic", f)
}
