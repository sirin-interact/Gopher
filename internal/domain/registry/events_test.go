package registry

import (
	"strings"
	"testing"
)

func TestEvents(t *testing.T) {
	d := &Data{
		Version:      Version{Name: "26.4.1"},
		LevelEvents:  map[string]LevelEvent{"LAVA_FIZZ": {1501}},
		EntityEvents: map[string]EntityEvent{"DEATH": {3}},
	}
	if e, err := d.LevelEvent("LAVA_FIZZ"); err != nil || e.Number != 1501 {
		t.Errorf("%v, %v", e, err)
	}
	if e, err := d.EntityEvent("DEATH"); err != nil || e.Number != 3 {
		t.Errorf("%v, %v", e, err)
	}
	for _, c := range []struct {
		want string
		find func() error
	}{
		{"version 26.4.1 has no level event DEATH", func() error { _, err := d.LevelEvent("DEATH"); return err }},
		{"version 26.4.1 has no entity event LAVA_FIZZ", func() error { _, err := d.EntityEvent("LAVA_FIZZ"); return err }},
	} {
		if err := c.find(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("got %v, want %q", err, c.want)
		}
	}
}
