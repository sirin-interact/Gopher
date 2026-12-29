package network

import "github.com/sirin-interact/gopher/internal/adapter/protocol/login"

const statusIntent = 1

// gate delivers nothing beyond the handshake until admit has let a login pass.
type gate struct {
	socket
	tunnel Tunnel // nil for most
	admit  func() error
	known  func()

	open  bool
	sized bool
	shift uint
	left  int  // bytes of the handshake that are still to come
	last  byte // the handshake ends with what the client wants
}

func (g *gate) Cover() login.Cover {
	if g.tunnel == nil {
		return nil
	}
	return g.tunnel
}

// Known lets the login keep its place while others wait for one.
func (g *gate) Known() { g.known() }

func (g *gate) Read(p []byte) (int, error) {
	if g.open || len(p) == 0 {
		return g.socket.Read(p)
	}
	if g.sized && g.left == 0 {
		g.open = true
		if g.last != statusIntent {
			if err := g.admit(); err != nil {
				return 0, err
			}
		}
		return g.socket.Read(p)
	}
	most := 1
	if g.sized {
		most = g.left
	}
	n, err := g.socket.Read(p[:min(len(p), most)])
	if n > 0 {
		g.follow(p[:n])
	}
	return n, err
}

func (g *gate) follow(b []byte) {
	g.last = b[len(b)-1]
	if g.sized {
		g.left -= len(b)
		return
	}
	g.left |= int(g.last&0x7F) << g.shift
	g.shift += 7
	g.sized = g.last < 0x80 || g.shift == 21
}
