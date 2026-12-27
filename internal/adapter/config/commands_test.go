package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestAliases(t *testing.T) {
	c, _ := files{"commands.yml": "aliases:\n  icanhasbukkit:\n  - version $1-\n  one: say hi\n  off: []\n  none:\ncommand-block-overrides: []\n"}.load(t)
	want := map[string][]string{"icanhasbukkit": {"version $1-"}, "one": {"say hi"}}
	if !reflect.DeepEqual(c.Aliases, want) {
		t.Errorf("got %v", c.Aliases)
	}
}

func TestPermissions(t *testing.T) {
	c, log := files{"permissions.yml": `
group.builder:
  description: May build
  default: notop
  children:
    world.edit: true
    world.reset: false
    world.save:
      description: Saves
      children: [world.list, world.info]
plain.on: {default: true}
plain.off: {default: "FALSE"}
plain.usual: {}
odd: {default: sometimes}
`}.load(t)
	got, err := c.Permissions()
	if err != nil {
		t.Fatal(err)
	}
	none := map[string]bool{}
	want := []Permission{
		{"group.builder", "May build", NotOperators, map[string]bool{"world.edit": true, "world.reset": false, "world.save": true}},
		{"world.save", "Saves", NotOperators, map[string]bool{"world.list": true, "world.info": true}},
		{"plain.on", "", Everybody, none},
		{"plain.off", "", Nobody, none},
		{"plain.usual", "", Operators, none},
		{"odd", "", Operators, none},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if last := log.warn[len(log.warn)-1]; !strings.Contains(last, `odd: "sometimes"`) {
		t.Errorf("got %q", log.warn)
	}
	if got, err := (func() ([]Permission, error) { c, _ := (files{}).load(t); return c.Permissions() })(); len(got) != 0 || err != nil {
		t.Errorf("without a file: %v, %v", got, err)
	}
}
