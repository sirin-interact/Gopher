package codec

import (
	_ "embed"
	"strconv"
	"strings"
)

// layouts lists the fingerprints of the layouts that the table was written for, each with the first protocol that has it,
// in the order of the network ids of 26.4.1.
//
//go:embed layouts.txt
var layouts string

// Layouts maps "kind/name", for example "component/damage", to the fingerprint that the version pack of a protocol must have.
func Layouts(protocol int32) map[string]string {
	type entry struct {
		since int
		hash  string
	}
	newest := map[string]entry{}
	for line := range strings.Lines(layouts) {
		f := strings.Fields(line)
		name := f[0] + "/" + f[1]
		since, _ := strconv.Atoi(f[2])
		if since <= int(protocol) && since >= newest[name].since {
			newest[name] = entry{since, f[3]}
		}
	}
	m := make(map[string]string, len(newest))
	for name, e := range newest {
		m[name] = e.hash
	}
	return m
}
