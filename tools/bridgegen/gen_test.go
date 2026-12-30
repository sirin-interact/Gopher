package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedFilesAreCurrent(t *testing.T) {
	root := filepath.Join("..", "..")
	idl, err := os.ReadFile(filepath.Join(root, idlPath))
	if err != nil {
		t.Fatal(err)
	}
	files, err := render(idl)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is out of date, run go generate ./... (%v)", name, err)
		}
	}
	found, err := filepath.Glob(filepath.Join(root, javaPath, "*"))
	if err != nil || len(found) != len(files)-3 {
		t.Errorf("%d files in %s, %d are generated (%v)", len(found), javaPath, len(files)-3, err)
	}
}

func TestSchemaErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"", "expected"},
		{"schema x;", "number"},
		{"schema 1; $", "unexpected character"},
		{"schema 1; thing 1;", `unexpected "thing"`},
		{"schema 1;\nstruct A { x i32 }", `line 2: expected ";"`},
		{"schema 1; struct A { x B; }", "undefined type B"},
		{"schema 1; struct A { x list<A>; }", "contains itself"},
		{"schema 1; struct A { x opt<opt<i32>>; }", "cannot contain"},
		{"schema 1; struct A { x opt<list<i32>>; }", "cannot contain"},
		{"schema 1; op 1 a.b(x list<list<i32>>) sync T0;", "cannot contain"},
		{"schema 1; struct A { }", "struct A is empty"},
		{"schema 1; struct A { x i32; x i32; }", "duplicate field x"},
		{"schema 1; struct A { x i32; } enum A : u8 { b }", "duplicate type"},
		{"schema 1; enum A : i32 { b }", "based on u8"},
		{"schema 1; call 1 a(); note 1 b();", "duplicate method 1"},
		{"schema 1; op 1 a.b() sync T0; op 2 a.b() sync T0;", "duplicate method a.b"},
		{"schema 1; op 1 a.b() async T0;", "unknown thread class"},
		{"schema 1; op 1 a.b() sync T9;", "unknown tier"},
		{"schema 1; op 1 a.b() -> i32 sync oneway T0;", "one-way"},
		{"schema 1; op 1 a.b() sync pure T0;", "as it is"},
		{"schema 1; op 1 a.b() -> i32 sync pure loads T0;", "as it is"},
		{"schema 1; op 70000 a.b() sync T0;", "out of range"},
		{"schema 1; event 2048 A main E0 { }", "out of range"},
		{"schema 1; event 1 A main E7 { }", "unknown tier"},
		{"schema 1; event 1 A main E0 { mut a i32;", `found ""`},
	} {
		if _, err := parse(c.src); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, expected %q", c.src, err, c.want)
		}
	}
	many := "schema 1; event 1 A main E0 { "
	for i := range 32 {
		many += "mut a" + strings.Repeat("a", i) + " i32; "
	}
	if _, err := parse(many + "}"); err == nil || !strings.Contains(err.Error(), "at most 31") {
		t.Error(err)
	}
}

func TestHashIgnoresLayoutOnly(t *testing.T) {
	hash := func(src string) uint64 {
		s, err := parse(src)
		if err != nil {
			t.Fatal(err)
		}
		return s.hash
	}
	a := hash("schema 1; struct A { x i32; }")
	if a != hash("schema 1; // comment\nstruct A {\n\tx i32;\n}\n") {
		t.Error("comments and spaces change the hash")
	}
	if a == hash("schema 1; struct A { x u32; }") {
		t.Error("a type does not change the hash")
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"id": "ID", "newXp": "NewXP", "setPdc": "SetPDC", "breakNaturally": "BreakNaturally", "w": "W", "uuid": "UUID"} {
		if got := exported(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	if goParam("type") != "type_" || goParam("map") != "map_" || goEventField("kind") != "Kind_" || javaName("double") != "double_" {
		t.Error("reserved names must be changed")
	}
}
