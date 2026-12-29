package container

import (
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const fullSignal = 15 // of a comparator

// readOne moves a saved item into the only slot of v. Left in saved, it would return after somebody took it.
func readOne(v *inventory.Inventory, saved *nbt.Compound, name string) {
	list := &nbt.List{}
	if s, _ := saved.Compound(name); s.Has("id") {
		list.Append(s.Clone().Put("Slot", int8(0)))
	}
	saved.Delete(name)
	v.Read(list)
}

func writeOne(v *inventory.Inventory, into *nbt.Compound, name string) {
	if list := v.Write(); list.Len() > 0 {
		s := list.Items[0].(*nbt.Compound).Clone()
		s.Delete("Slot")
		into.Put(name, s)
	}
}
