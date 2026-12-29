package network

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// TestRealPack plays with the packets and registries of an extracted version.
func TestRealPack(t *testing.T) {
	const version = "26.4.1"
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	data, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, version+".gvp"), Bundle: filepath.Join(dir, version+".gvpd")})
	if err != nil {
		t.Fatal(err)
	}
	packets := func(state, direction, name string) (int32, bool) {
		id := slices.Index(data.Packets[state+"."+direction], name)
		return int32(id), id >= 0
	}
	id := func(direction, name string) int32 {
		t.Helper()
		id, ok := packets("play", direction, name)
		if !ok {
			t.Fatalf("no packet %s", name)
		}
		return id
	}
	real, err := codec.New(codec.Config{Table: codec.NewTable(), Data: data, Packets: data.Packets})
	if err != nil {
		t.Fatal(err)
	}
	server, err := login.New(login.Options{
		Data: data, Packets: packets, Auth: verifier{}, Threshold: threshold, Brand: "gopher",
		Value: func(name, entry key.Key) any {
			r := data.Reg[name]
			return wire.NewReader(r.Wire[r.ByKey[entry]]).NBT()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	framer, err := frame.NewFramer(1, fastest, threshold, buf.Get)
	if err != nil {
		t.Fatal(err)
	}
	shared := func(m out.Message) *buf.Frame {
		t.Helper()
		packet, err := real.Append(nil, m)
		if err != nil {
			t.Fatal(err)
		}
		f, err := framer.Shared(0, packet)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	n, d := newNetwork(t, Options{Login: server, Codec: real, Workers: 1}), newDoor()
	n.beatInterval = time.Second
	start(t, n, d)
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	c.protocol, c.packets = data.Version.Protocol, packets
	if err := c.join("Steve", false); err != nil {
		t.Fatal(err)
	}
	player := receive(t, d.joined, "join")

	chat := shared(&out.PlayerChat{Content: "hi", Name: text.Plain("Steve")})
	for index := range int32(2) {
		player.link.QueueChat(chat, nil)
		n.flushNow([]port.Link{player.link})
		if got := c.want(t, id("clientbound", "player_chat")).VarInt(); got != index {
			t.Errorf("chat index %d, want %d", got, index)
		}
	}
	beat := c.want(t, id("clientbound", "keep_alive")).I64()
	c.send(id("serverbound", "keep_alive"), func(w *wire.Writer) { w.I64(beat) })
	if m := receive(t, player.messages, "answer"); m != (in.KeepAlive{ID: beat}) {
		t.Errorf("got %+v", m)
	}

	player.link.Queue(shared(&out.Reconfigure{}))
	n.flushNow([]port.Link{player.link})
	c.want(t, id("clientbound", "start_configuration"))
	c.add(id("serverbound", "configuration_acknowledged"), nil)
	if err := c.configure(); err != nil {
		t.Fatal(err)
	}
	receive(t, d.joined, "second join").link.Close(text.Plain("Bye"))
	if got := c.want(t, id("clientbound", "disconnect")).NBT(); got != "Bye" {
		t.Errorf("disconnected with %v", got)
	}
	c.wantEnd(t)
}
