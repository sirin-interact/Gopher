package mem

import (
	"runtime"
	"slices"
	"testing"
)

func TestNativeKeepsTheChoiceOfTheOperator(t *testing.T) {
	given := []string{"A=1", "MALLOC_ARENA_MAX=8"}
	if env, _ := Native(given); !slices.Equal(env, given) {
		t.Errorf("%q", env)
	}
	env, flags := Native([]string{"A=1"})
	if runtime.GOOS != "linux" && (len(env) != 1 || flags != nil) {
		t.Errorf("%q %q", env, flags)
	}
	if env[0] != "A=1" {
		t.Errorf("%q", env)
	}
}
