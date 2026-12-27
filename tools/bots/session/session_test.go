package session

import (
	"net/netip"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
)

func TestJoin(t *testing.T) {
	s, err := Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	account := s.Account("Steve")
	server := auth.NewMojang()
	server.Client = s.Client()
	if err := account.Join(t.Context(), "abc"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, serverID string
		ok             bool
	}{
		{"Steve", "other", false}, {"Steve", "abc", true}, {"Steve", "abc", false},
	} {
		p, err := server.Verify(t.Context(), c.name, c.serverID, netip.Addr{})
		if (err == nil) != c.ok {
			t.Errorf("%s on %s: %v", c.name, c.serverID, err)
		}
		if c.ok && (p.ID != account.ID || p.Name != c.name || len(p.Properties) != 1 || p.Properties[0].Signature == "") {
			t.Errorf("got the profile %+v", p)
		}
	}
	if err := s.announce(t.Context(), "stolen", "", "abc"); err == nil {
		t.Error("an unknown token was accepted")
	}
}
