package work

import (
	"errors"
	"strings"
	"testing"
)

func TestProtected(t *testing.T) {
	broken := errors.New("broken")
	if err := Protected(func() error { return broken }); err != broken {
		t.Errorf("got %v", err)
	}
	if err := Protected(func() error { return nil }); err != nil {
		t.Errorf("got %v", err)
	}
	if err := Protected(func() error { panic("oh no") }); err == nil || !strings.HasPrefix(err.Error(), "panic: oh no\n") || !strings.Contains(err.Error(), "TestProtected") {
		t.Errorf("got %v", err)
	}
}
