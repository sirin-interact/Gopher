package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/tools/bots/capture"
)

// Compare only the scripted packets. Independent connections may see
// different amounts of unrelated world traffic before the same marker.
func (e *insider) markers(t *trace, prefix string) (string, string) {
	e.Helper()
	// trace.record owns an immutable copy. Release the lock before doing I/O.
	var bodies [][]byte
	var seen []byte
	t.mu.Lock()
	for _, p := range t.packets {
		if p.name != "system_chat" {
			continue
		}
		if _, rest, ok := bytes.Cut(p.body, []byte(prefix)); ok && len(rest) > 0 {
			seen = append(seen, rest[0])
			bodies = append(bodies, p.body)
		}
	}
	t.mu.Unlock()
	return string(seen), replayMarkers(e.T, e.kit.data.Version.Protocol, bodies)
}

// Record just the synthetic PLAY markers, never the login or unrelated
// traffic. Replay at the framing boundary with a fragmented reader.
func replayMarkers(t *testing.T, protocol int32, bodies [][]byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "markers.capture")
	w, err := capture.Create(path, protocol)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range bodies {
		w.Record("play", true, p)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	version, packets, err := capture.Read(path)
	if err != nil || version != protocol || len(packets) != len(bodies) {
		t.Fatalf("incomplete marker capture: %v", err)
	}
	encoder, err := frame.NewEncoder(1)
	if err != nil {
		t.Fatal(err)
	}
	var stream []byte
	for i, p := range packets {
		if p.State != "play" || !p.Clientbound || !bytes.Equal(bodies[i], p.Data) {
			t.Fatalf("marker %d changed in capture", i)
		}
		stream, err = encoder.Append(stream, p.Data, 256)
		if err != nil {
			t.Fatal(err)
		}
	}
	reader := frame.NewReader(iotest.OneByteReader(bytes.NewReader(stream)), frame.MaxPacket)
	reader.SetCompression(256)
	h := sha256.New()
	for i, want := range bodies {
		got, err := reader.Next()
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("marker %d changed on replay: %v", i, err)
		}
		fmt.Fprintf(h, "%d:", len(got))
		h.Write(got)
	}
	if _, err := reader.Next(); err != io.EOF {
		t.Fatalf("expected end of replay, got %v", err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestMarkerReplay(t *testing.T) {
	a := bytes.Repeat([]byte{42}, 512)
	b := []byte{1, 2}
	if replayMarkers(t, 1, [][]byte{a, a, b}) == replayMarkers(t, 1, [][]byte{a, b, a}) {
		t.Fatal("order lost")
	}
}

// Only Alice has the handler. A is observed twice, C is cancelled and
// D is emitted twice. The final Z travels down both paths.
func TestPacketCallbacks(t *testing.T) {
	e := snooping(t, newest(), "", "")
	e.begin()
	e.command("snoop audit Alice")
	e.says("Packet check ready")
	const prefix = "packet-check-"
	const input = "AACDZ"
	for _, step := range input {
		e.command("say " + prefix + string(step))
	}
	for _, c := range []*trace{e.toAlice, e.toBob} {
		e.gets(c, "system_chat", prefix+"Z")
	}
	e.stop()
	var calls []byte
	for _, m := range regexp.MustCompile(`Packet check saw (.)`).FindAllStringSubmatch(e.output(), -1) {
		calls = append(calls, m[1][0])
	}
	alice, a := e.markers(e.toAlice, prefix)
	bob, b := e.markers(e.toBob, prefix)
	if string(calls) != input || alice != "AADDZ" || bob != input {
		t.Errorf("callbacks %q, Alice %q, Bob %q; want %q, AADDZ, %q", calls, alice, bob, input, input)
	}
	t.Logf("packetcheck callbacks=%s Alice=%s Bob=%s", calls, a, b)
}

// Send real compressed chat packets through a byte-level plugin. In addition
// to cancellation and duplication, mutate in place, through a slice and an
// NIO view. H is retained across another packet before being emitted at Z.
func TestPacketFrameTickets(t *testing.T) {
	k := *endToEnd(t, newest())
	k.args = hostOptions
	dir := k.pluginFolder(t, "difficulty=peaceful\n", testPlugin(t, "tickets"))
	e := &insider{running: k.start(t, dir)}
	e.begin()
	e.command("tickets Alice")
	e.says("Frame check ready")
	const prefix = "frame-check-"
	const input = "AAMSNDCHBZ"
	tail := strings.Repeat("반복", 64)
	for _, step := range input {
		e.command("say " + prefix + string(step) + tail)
	}
	for _, client := range []*trace{e.toAlice, e.toBob} {
		e.gets(client, "system_chat", prefix+"Z"+tail)
	}
	e.stop()
	alice, _ := e.markers(e.toAlice, prefix)
	bob, _ := e.markers(e.toBob, prefix)
	if alice != "AAXYWDDBHZ" || bob != input {
		t.Fatalf("compressed markers: Alice %q, Bob %q", alice, bob)
	}
	e.checkPacketPaths("Tickets")
}

func (e *insider) checkPacketPaths(plugin string) {
	e.Helper()
	text := regexp.MustCompile(`Packet bypass in \d+, out \d+, unopened \d+, frames \d+, unchanged \d+`).FindString(e.output())
	var in, out, unopened, frames, unchanged uint64
	if _, err := fmt.Sscanf(text, "Packet bypass in %d, out %d, unopened %d, frames %d, unchanged %d", &in, &out, &unopened, &frames, &unchanged); err != nil {
		e.Fatalf("missing packet counters for %s: %v", plugin, err)
	}
	e.Logf("%s: %s", plugin, text)
	if plugin == "Tickets" && (frames < 10 || unchanged < 5) {
		e.Errorf("expected compressed offers and unchanged echoes, got %s", text)
	}
	if plugin == "ProtocolLib" && (out == 0 || unopened == 0) {
		e.Errorf("expected unobserved PLAY frames to bypass the host, got %s", text)
	}
}

// A positive control for this unmodified, compressible world. The exact
// counts depend on timing. A cancelled chunk can have no echo, and a
// handler can emit the same chunk more than once.
func (e *insider) checkChunkReuse() {
	e.Helper()
	text := regexp.MustCompile(`Chunk grants \d+, echoes \d+, echo bytes \d+`).FindString(e.output())
	var grants, echoes, payload uint64
	if _, err := fmt.Sscanf(text, "Chunk grants %d, echoes %d, echo bytes %d", &grants, &echoes, &payload); err != nil {
		e.Fatal("missing chunk counters")
	}
	e.Logf("packetcheck grants=%d echoes=%d echoBytes=%d", grants, echoes, payload)
	if grants == 0 || echoes == 0 || payload != 8*echoes {
		e.Errorf("expected a live chunk to be reused with an eight-byte ticket, got %s", text)
	}
}
