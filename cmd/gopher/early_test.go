package main

import "testing"

func TestBootstrappersAreFound(t *testing.T) {
	for descriptor, want := range map[string]bool{
		"name: A\nbootstrapper: a.B\n":                          true,
		"\"bootstrapper\" : a.B":                                true,
		"{\n  \"name\": \"a\",\n  \"bootstrapper\": \"a.B\"\n}": true,
		`{"name":"a","bootstrapper":"a.B"}`:                     true,
		"name: A\ndescription: has no bootstrapper: at all\n":   false,
		"name: A\n#bootstrapper: a.B\n":                         false,
	} {
		if got := bootstrapper.MatchString(descriptor); got != want {
			t.Errorf("%q: %v", descriptor, got)
		}
	}
}
