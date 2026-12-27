package proc

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestPrefer(t *testing.T) {
	self := windows.CurrentProcess()
	before, err := windows.GetPriorityClass(self)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.SetPriorityClass(self, before)
	for _, c := range []struct{ was, want uint32 }{
		{windows.NORMAL_PRIORITY_CLASS, windows.ABOVE_NORMAL_PRIORITY_CLASS},
		{windows.BELOW_NORMAL_PRIORITY_CLASS, windows.BELOW_NORMAL_PRIORITY_CLASS},
	} {
		if err := windows.SetPriorityClass(self, c.was); err != nil {
			t.Fatal(err)
		}
		if err := Prefer(); err != nil {
			t.Fatal(err)
		}
		if got, err := windows.GetPriorityClass(self); got != c.want || err != nil {
			t.Errorf("class %#x became %#x, %v", c.was, got, err)
		}
	}
}
