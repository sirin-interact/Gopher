package loot

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
)

// form is how a document has to be written. Files may mix everything, because datapacks are made for several versions at once.
type form uint8

const (
	anyForm form = iota
	oldForm      // up to 26.2: fields such as conditions are lists, which may hold lists, and only a reference has a name
	newForm      // since 26.3: one condition, but names everywhere, and tags in the place of lists
)

// Conditions that a version up to 26.2 has under another name than later ones, or that one of them does not have.
var (
	oldConditions = []string{"minecraft:value_check", "minecraft:block_state_property", "minecraft:reference"}
	newConditions = []string{"minecraft:int_value_check", "minecraft:float_value_check", "minecraft:match_block"}
)

// field returns a field that has another name since 26.3.
func (p *parser) field(n datafile.Node, now, before string) datafile.Node {
	switch {
	case p.form == newForm:
		return n.Field(now)
	case p.form == oldForm:
		return n.Field(before)
	case p.modern:
		return n.Field(now, before)
	}
	return n.Field(before, now)
}

// kind returns the type of a condition or a function.
func (p *parser) kind(n datafile.Node, before string) string {
	if p.form == oldForm {
		return n.Field(before).Name()
	}
	return n.Field(before, "type").Name() // the old name still works in commands of 26.3
}

// only returns the condition under which a part of a table or a function counts.
func (p *parser) only(n datafile.Node) datafile.Node {
	return p.oldList(p.field(n, "condition", "conditions"))
}

// oldList returns what up to 26.2 has to be a list.
func (p *parser) oldList(n datafile.Node) datafile.Node {
	if p.form == oldForm && n.Present() && !n.IsList() {
		n.Failf("want a list")
	}
	return n
}

func isTag(n datafile.Node) bool { return n.IsText() && strings.HasPrefix(n.Text(), "#") }

// several returns the parts of a list, one part alone, or the names in a tag of a folder.
func (p *parser) several(n datafile.Node, folder string) []datafile.Node {
	if p.modern && isTag(n) {
		names := p.tagged(n, folder, n.Key()[1:])
		list := make([]datafile.Node, len(names))
		for i, name := range names {
			list[i] = n.Instead(name)
		}
		return list
	}
	list := n.List()
	for _, x := range list {
		switch {
		case isTag(x):
			x.Failf("a tag has to be alone")
		case p.form == oldForm && x.IsText(), p.form == newForm && x.IsList():
			x.Failf("want an object")
		}
	}
	return list
}

// foreign reports whether a condition has a name that the version does not know.
func (p *parser) foreign(kind string) bool {
	return p.form == oldForm && slices.Contains(newConditions, kind) || p.form == newForm && slices.Contains(oldConditions, kind)
}
