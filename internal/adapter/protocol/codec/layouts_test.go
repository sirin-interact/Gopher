package codec

import (
	"maps"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestEveryLayoutHasACodec(t *testing.T) {
	const nothing = "385cfdbc00ec3203"
	table, list := V779(), Layouts()
	kinds := map[string]int{}
	for name, hash := range list {
		kind, name, _ := strings.Cut(name, "/")
		kinds[kind]++
		if len(hash) != 16 {
			t.Errorf("%s/%s has the fingerprint %q", kind, name, hash)
		}
		switch _, serializer := table.metadata[name]; {
		case kind == "component" && table.components[key.MC(name)].Read == nil,
			kind == "particle" && (hash != nothing) != (table.particles[key.MC(name)].Read != nil),
			kind == "serializer" && !serializer:
			t.Errorf("no codec for %s %s", kind, name)
		}
	}
	if want := (map[string]int{"packet": 264, "component": 123, "particle": 128, "serializer": 44}); !maps.Equal(kinds, want) {
		t.Errorf("%v", kinds)
	}
	for k := range table.particles {
		if _, ok := list["particle/"+strings.TrimPrefix(string(k), "minecraft:")]; !ok {
			t.Errorf("%s is not a particle", k)
		}
	}
	for _, entry := range table.out {
		for _, p := range entry.packets {
			if _, ok := list["packet/play/clientbound/"+p]; !ok {
				t.Errorf("%s is not a packet", p)
			}
		}
	}
}
