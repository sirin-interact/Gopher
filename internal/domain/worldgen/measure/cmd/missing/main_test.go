package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// wrong is an error of a file of another form, one that wraps nothing of ours.
func wrong(name string) error { return fmt.Errorf("%s: unexpected end of JSON input", name) }

// unknownOf is an error of the kind that the readers wrap around what they do not know: the name of the file first, then the words of
// the reader.
func unknownOf(name, kind, what string) error {
	return fmt.Errorf("%s: %w: the %s %q", name, feature.ErrUnsupported, kind, what)
}

// TestReasonsGroup checks that the reasons are counted once per name, that each thing that is not known is a reason of its own, and
// that an error of another form stands apart.
func TestReasonsGroup(t *testing.T) {
	c := newCounts()
	c.try(nil, "minecraft:oak_tree")
	c.try(unknownOf("minecraft:tree_a", "trunk", "upwards_branching_trunk_placer"), "minecraft:tree_a")
	c.try(fmt.Errorf("minecraft:tree_b: %w", unknownOf("minecraft:tree_b", "trunk", "upwards_branching_trunk_placer")), "minecraft:tree_b")
	c.try(unknownOf("minecraft:tree_c", "trunk", "another_trunk_placer"), "minecraft:tree_c")
	c.try(wrong("minecraft:tree_d"), "minecraft:tree_d")

	if c.ok != 1 || c.all != 5 {
		t.Errorf("read 1 of %d, wanted 1 of 5", c.all)
	}
	if got := c.reasons(); len(got) != 2 {
		t.Fatalf("there are %d reasons, wanted 2: %v", len(got), got)
	}
	first := c.reasons()[0]
	if first.count != 2 {
		t.Errorf("the first reason stops %d, wanted 2", first.count)
	}
	if !strings.Contains(first.text, `"upwards_branching_trunk_placer"`) {
		t.Errorf("the first reason is %q, wanted the text of the first error of the trunk", first.text)
	}
	if first.names != [2]string{"minecraft:tree_a", "minecraft:tree_b"} {
		t.Errorf("the first reason names %v, wanted the two of the trunk", first.names)
	}
	if last := c.reasons()[1]; last.count != 1 || !strings.Contains(last.text, "another_trunk_placer") {
		t.Errorf("the second reason is %v, wanted the one of the other trunk", last)
	}
	if len(c.others) != 1 || c.others[0] != "minecraft:tree_d: unexpected end of JSON input" {
		t.Errorf("the errors of another form are %v, wanted the one of minecraft:tree_d whole", c.others)
	}
}
