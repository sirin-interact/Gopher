//go:build !linux && !windows

package console

import "testing"

const canHaveNoSize = false

func start(t *testing.T, _ string, _ int) *session {
	t.Skip("no terminal for tests on this system")
	return nil
}
