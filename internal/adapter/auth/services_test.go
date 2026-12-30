package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestServices(t *testing.T) {
	down := false
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case down:
			w.WriteHeader(http.StatusBadGateway)
		case r.URL.Path == "/minecraft/client", r.URL.Path == "/own.json":
			fmt.Fprint(w, `{"environment":"prod","discovery":{"authentication":{"endpoints":{"getPublicKeys":{"uri":"https://a/keys"}}},
				"session":{"endpoints":{"verify":{"uri":"https://a/joined"},"join":{"uri":"https://a/join"}}},
				"profiles":{"endpoints":{"getManyByName":{"uri":"https://a/names"},"getTexture":{"validUris":["x"]}}}}}`)
		case r.URL.Path == "/empty":
			fmt.Fprint(w, `{}`)
		case r.URL.Path == "/home":
			w.Header().Set(apiLocation, "/api/yggdrasil/")
		case r.URL.Path == "/moved":
			http.Redirect(w, r, "/api/yggdrasil", http.StatusFound)
		case r.URL.Path != "/api/yggdrasil":
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s.Close()
	named := Services{Joined: "https://a/joined", Keys: "https://a/keys", Name: mojang.Name, Names: "https://a/names"}
	root := s.URL + "/api/yggdrasil"
	agent := Services{Joined: root + "/sessionserver/session/minecraft/hasJoined", Names: root + "/api/profiles/minecraft"}
	for _, c := range []struct {
		name   string
		from   Elsewhere
		want   Services
		checks bool
	}{
		{"Mojang", Elsewhere{}, mojang, true},
		{"three hosts", Elsewhere{Session: "https://s/", Services: "https://v", Profiles: "p.example"}, Services{Joined: "https://s/session/minecraft/hasJoined",
			Keys: "https://v/publickeys", Name: "https://v/minecraft/profile/lookup/name/", Names: "https://p.example/profiles/minecraft"}, true},
		{"only sessions", Elsewhere{Session: "https://s"}, Services{Joined: "https://s/session/minecraft/hasJoined", Keys: mojang.Keys, Name: mojang.Name}, false},
		{"discovery", Elsewhere{Discovery: s.URL}, named, true},
		{"discovery with a path", Elsewhere{Discovery: s.URL + "/own.json"}, named, true},
		{"agent", Elsewhere{Agent: root}, agent, false},
		{"agent with a home page", Elsewhere{Agent: s.URL + "/home"}, agent, false},
		{"agent with a new address", Elsewhere{Agent: s.URL + "/moved"}, agent, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Directory{Client: s.Client(), Elsewhere: c.from}
			down = c.from.Agent != "" || c.from.Discovery != ""
			if down {
				if _, err := d.Services(t.Context()); err == nil {
					t.Error("no error although nobody answers")
				}
			}
			down = false
			for range 2 {
				if got, err := d.Services(t.Context()); got != c.want || err != nil {
					t.Errorf("got %+v, %v\nwant %+v", got, err, c.want)
				}
				down = true // from here on nobody has to be asked
			}
			down = false
			if c.from.Checks() != c.checks {
				t.Errorf("keys that fit: %v", !c.checks)
			}
		})
	}
	for _, e := range []Elsewhere{{Discovery: s.URL + "/empty"}, {Discovery: s.URL + "/nothing"}, {Agent: s.URL + "/nothing"}, {Discovery: "a b"}} {
		m := Mojang{Client: s.Client(), Directory: &Directory{Client: s.Client(), Elsewhere: e}}
		if _, err := m.Verify(t.Context(), "Steve", "x", netip.Addr{}); err == nil {
			t.Errorf("%+v: somebody comes in", e)
		}
	}
}
