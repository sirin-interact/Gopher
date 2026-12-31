package entity

import "testing"

func TestSwitch(t *testing.T) {
	e := &Entity{Meta: make([]any, 2)}
	if e.Switch(1, false); e.Meta[1] != nil || e.MetaDirt != 0 {
		t.Errorf("a switch that was never on is told: %v, %b", e.Meta, e.MetaDirt)
	}
	for _, on := range []bool{true, false} {
		e.MetaDirt = 0
		if e.Switch(1, on); e.Meta[1] != on || e.MetaDirt != 1<<1 {
			t.Errorf("switched to %t: %v, %b", on, e.Meta, e.MetaDirt)
		}
	}
	e.MetaDirt = 0
	if e.Switch(1, false); e.MetaDirt != 0 {
		t.Error("the same is told again")
	}
	e.Switch(NoSlot, true)
}
