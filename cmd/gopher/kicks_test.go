package main

import (
	"regexp"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// losesSomebody is about a player whom the server throws out by itself, for a packet that makes no sense.
func (x *eavesdropper) losesSomebody() {
	x.Helper()
	carl := x.join(client.Options{Name: "Carl"})
	carl.must("arrive", carl.Ready(soon(x.T)))
	carl.must("ask for what is not there", carl.Raw("client_command", func(w *wire.Writer) { w.VarInt(99) }))
	x.expect(regexp.MustCompile("Heard PlayerKickEvent cause=UNKNOWN .*player=Carl"), patience)
	x.expect(regexp.MustCompile("Heard PlayerQuitEvent .*player=Carl reason=ERRONEOUS_STATE"), patience)
}
