package codec

import (
	_ "embed"
	"strings"
)

// layouts lists the fingerprints of the layouts that the 26.4.1 table was written for, in the order of the network ids.
//
//go:embed layouts.txt
var layouts string

// Layouts maps "kind/name", for example "component/damage", to the fingerprint the version pack must have.
func Layouts() map[string]string {
	m := map[string]string{}
	for line := range strings.Lines(layouts) {
		f := strings.Fields(line)
		m[f[0]+"/"+f[1]] = f[2]
	}
	return m
}
