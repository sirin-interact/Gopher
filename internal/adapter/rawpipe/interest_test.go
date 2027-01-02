package rawpipe

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

func filterBody(in, out []byte, epoch, pipeline uint64) []byte {
	b := make([]byte, 16+ring.PacketIDs/4)
	binary.LittleEndian.PutUint64(b, epoch)
	binary.LittleEndian.PutUint64(b[8:], pipeline)
	for direction, ids := range [][]byte{in, out} {
		for _, id := range ids {
			b[16+direction*(ring.PacketIDs/8)+int(id)/8] |= 1 << (id % 8)
		}
	}
	return b
}

func selectiveDesk(t testing.TB) (*packetDesk, []byte) {
	d := newPacketDesk(t, ring.AnswerFrames|ring.AnswerChunks)
	mem := make([]byte, ring.Size)
	r, err := ring.Format(mem, 1, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	h := d.hub
	h.AttachPackets(r, h.send.Load().lanes...)
	h.frames.TrackPackets(h.PacketIndex())
	h.ConfigurePlay([]string{"zero", "one", "two", "three", "interact", "attack", "container_click", "container_close",
		"container_button_click", "rename_item", "container_slot_state_changed", "configuration_acknowledged", "set_creative_mode_slot"},
		[]string{"bundle_delimiter", "one", "two", "three", "level_chunk_with_light", "start_configuration"})
	d.reply(ring.PacketInterest, filterBody([]byte{2}, []byte{2}, 0, 0))
	return d, mem
}

func (d *packetDesk) framed(packet ...byte) []byte {
	d.t.Helper()
	b, err := d.hub.frames.Append(nil, packet, d.threshold)
	if err != nil {
		d.t.Fatal(err)
	}
	return b
}

func (d *packetDesk) queue(frames ...[]byte) {
	d.t.Helper()
	b := bytes.Join(frames, nil)
	if err := d.Queue(b); err != nil {
		d.t.Fatal(err)
	}
	clear(b)
}

func TestSparseDirect(t *testing.T) {
	d, _ := selectiveDesk(t)
	raw := bytes.Repeat([]byte{1, 2, 3}, 5000)
	a, b := d.framed(1), d.framed(raw...)
	if d.hub.index.Lookup(b, d.threshold) != 1 {
		t.Fatal("unindexed packet")
	}
	d.queue(a, b, a)
	d.output(wholeFrames, bytes.Join([][]byte{a, b, a}, nil))
	// Even an index miss still skips the host after local decoding.
	d.hub.index.Disable()
	d.queue(b)
	d.output(wholeFrames, b)
	if err := d.arrive([]byte{1}, true); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.in.b, a) {
		t.Fatal("wrong direct input")
	}
	// A cached chunk has no plain body to consult.
	raw[0] = 4
	chunk := chunkFrame(t, d.hub, raw, 256)
	if err := d.QueueChunk(chunk, nil); err != nil {
		t.Fatal(err)
	}
	d.output(wholeFrames, chunk.B)
	if chunk.Refs.Load() != 1 {
		t.Fatal("held an unobserved chunk")
	}
	d.empty()
}

func TestDirectPrefixSurvivesMalformedFrame(t *testing.T) {
	d, _ := selectiveDesk(t)
	a := d.framed(1, 3, 5)
	for _, bad := range [][]byte{{0}, {0x80}, {2, 1}, {1, 0}, {3, 0x80, 2, 42}} {
		if err := d.Queue(bytes.Join([][]byte{a, bad}, nil)); err == nil {
			t.Fatalf("accepted %x", bad)
		}
		d.output(wholeFrames, a)
		d.empty()
	}
}

func TestDirectDoesNotPassOutputOrInjections(t *testing.T) {
	d, _ := selectiveDesk(t)
	a, c := d.framed(1), d.framed(3)
	d.queue(a, d.framed(2, 7), c, a)
	d.output(wholeFrames, a)
	// The first listener could ask for the packets behind its own.
	for _, want := range [][]byte{{2, 7}, {3}, {1}} {
		if len(d.out.queue) != 0 || !bytes.Equal(d.next(ring.PacketOut), want) {
			t.Fatal("overtook first handler")
		}
	}
	first := d.next(ring.PacketMark)
	d.queue(c)
	if !bytes.Equal(d.next(ring.PacketOut), []byte{3}) {
		t.Fatal("overtook a waiting handler")
	}
	d.reply(ring.PacketInject, []byte("plugin"))
	d.reply(ring.PacketOut, []byte("changed"))
	d.reply(ring.PacketMark, first)
	d.output(plainPacket, []byte("plugin"))
	d.output(plainPacket, []byte("changed"))
	// The others were cancelled, so a mark is the only reply.
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	d.queue(a)
	d.output(wholeFrames, a)
	d.empty()
}

func TestDirectWaitsForTheOtherDirection(t *testing.T) {
	d, _ := selectiveDesk(t)
	a := d.framed(1)
	if err := d.arrive([]byte{2, 7}, true); err != nil {
		t.Fatal(err)
	}
	d.queue(a)
	d.next(ring.PacketIn)
	m := d.next(ring.PacketMark)
	d.reply(ring.PacketInject, []byte("answer"))
	d.reply(ring.PacketMark, m)
	d.output(plainPacket, []byte("answer"))
	d.output(wholeFrames, a)
	d.empty()
}

func TestDirectWaitsForAnExternalTask(t *testing.T) {
	d, mem := selectiveDesk(t)
	a, b := d.framed(1), d.framed(3)
	// The task may add a handler, so what follows has to pass the host.
	binary.LittleEndian.PutUint32(mem[ring.OffThreads+ring.ThreadTasks:], 1)
	d.queue(a)
	if !bytes.Equal(d.next(ring.PacketOut), []byte{1}) {
		t.Fatal("overtook a task")
	}
	binary.LittleEndian.PutUint32(mem[ring.OffThreads+ring.ThreadTasks:], 0)
	d.queue(a)
	d.next(ring.PacketOut)
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	// The task has finished writing a reply. Its final fragment still
	// belongs to the host until Receive actually consumes the injection.
	up := ring.OffControls + (2*ring.PacketChannel+1)*ring.ControlStride
	binary.LittleEndian.PutUint64(mem[up+ring.CtlTail:], 48)
	d.queue(b)
	if len(d.out.queue) != 0 {
		t.Fatal("bypassed outstanding injection")
	}
	d.reply(ring.PacketInject, []byte("Y"))
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	d.output(plainPacket, []byte("Y"))
	d.output(wholeFrames, b)
	binary.LittleEndian.PutUint64(mem[up+ring.CtlHead:], 48)
	d.queue(a)
	d.output(wholeFrames, a)
	d.empty()
}

func TestInputPassesOnlyAnIdleHost(t *testing.T) {
	d, _ := selectiveDesk(t)
	arrive := func(packet []byte) {
		if err := d.arrive(packet, true); err != nil {
			t.Fatal(err)
		}
	}
	a := bytes.Repeat([]byte{1}, markEvery+1)
	d.queue(d.framed(2))
	arrive(a)
	arrive([]byte{3})
	if len(d.in.b) != 0 || !bytes.Equal(d.next(ring.PacketOut), []byte{2}) {
		t.Fatal("input overtook handler")
	}
	d.reply(ring.PacketIn, []byte{2, 7})
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	d.reply(ring.PacketIn, d.next(ring.PacketIn))
	m := d.next(ring.PacketMark)
	d.reply(ring.PacketIn, d.next(ring.PacketIn))
	d.reply(ring.PacketMark, m)
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	arrive([]byte{1})
	want := appendInput(d.framed(2, 7), a, 256)
	want = append(append(want, d.framed(3)...), d.framed(1)...)
	if !bytes.Equal(d.in.b, want) {
		t.Fatal("input framing or order")
	}
	arrive([]byte{2})
	arrive([]byte{3})
	if !bytes.Equal(d.next(ring.PacketIn), []byte{2}) {
		t.Fatal("input skipped its handler")
	}
	m = d.next(ring.PacketMark)
	if !bytes.Equal(d.next(ring.PacketIn), []byte{3}) {
		t.Fatal("input overtook a handler that could ask for it")
	}
	d.reply(ring.PacketMark, m)
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	if !bytes.Equal(d.in.b, want) {
		t.Fatal("input framing or order")
	}
	d.empty()
}

func TestSparseBoundsAndInvalidation(t *testing.T) {
	d, mem := selectiveDesk(t)
	slot := ring.OffPipelines + int(d.id%ring.PlayerSlots)*8
	binary.LittleEndian.PutUint64(mem[slot:], 1)
	n := d.framed(1)
	d.queue(n)
	d.reply(ring.PacketInterest, filterBody(nil, nil, 0, 0))
	d.queue(n)
	binary.LittleEndian.PutUint64(mem[ring.OffPacketEpoch:], 1)
	d.reply(ring.PacketInterest, filterBody(nil, nil, 0, 1))
	d.queue(n)
	d.reply(ring.PacketInterest, filterBody(nil, nil, 1, 1))
	for range 3 {
		if !bytes.Equal(d.next(ring.PacketOut), []byte{1}) {
			t.Fatal("used a stale subscription")
		}
	}
	if err := d.hub.Receive(ring.PacketInterest, d.id, make([]byte, 79)); err == nil {
		t.Fatal("short interest accepted")
	}
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	d.queue(n)
	d.output(wholeFrames, n)
	for id := byte(4); id < 14; id++ {
		if d.bypassIn([]byte{id}) {
			t.Fatalf("bypassed required or unknown packet %d", id)
		}
	}
	if d.bypassIn([]byte{128}) || d.bypassIn(nil) || d.bypassIn([]byte{129, 0}) || d.bypassOut(-1) || d.bypassOut(6) {
		t.Fatal("bypassed invalid packet")
	}
	d.empty()
}

func TestSubscribeMidBundleAndLeavePlay(t *testing.T) {
	d, _ := selectiveDesk(t)
	d.interest = nil
	delimiter, a, leave := d.framed(0), d.framed(1), d.framed(5)
	d.queue(delimiter)
	d.reply(ring.PacketInterest, filterBody(nil, nil, 0, 0))
	d.next(ring.PacketOut)
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	d.queue(a, delimiter)
	for _, id := range []byte{1, 0} {
		if !bytes.Equal(d.next(ring.PacketOut), []byte{id}) {
			t.Fatal("split bundle")
		}
	}
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	d.queue(a, leave, a)
	d.output(wholeFrames, a)
	for _, id := range []byte{5, 1} {
		if !bytes.Equal(d.next(ring.PacketOut), []byte{id}) {
			t.Fatal("skipped configuration")
		}
	}
	d.reply(ring.PacketInterest, filterBody(nil, nil, 0, 0))
	if d.interest != nil {
		t.Fatal("reactivated interest during reconfiguration")
	}
	d.empty()
}

func TestDuplicateOrReorderedMarksCannotReleaseLaterFrames(t *testing.T) {
	d, _ := selectiveDesk(t)
	d.serial = ^uint32(0) - 1
	d.shownOut = d.serial
	a := d.framed(1)
	for range 2 {
		if err := d.arrive([]byte{2}, true); err != nil {
			t.Fatal(err)
		}
		d.queue(a)
	}
	d.next(ring.PacketIn)
	first := d.next(ring.PacketMark)
	d.next(ring.PacketIn)
	second := d.next(ring.PacketMark)
	reject := func(m []byte) {
		if d.hub.Receive(ring.PacketMark, d.id, m) == nil || len(d.out.queue) != 0 {
			t.Fatal("accepted an out-of-order mark")
		}
	}
	reject(second)
	d.reply(ring.PacketMark, first)
	d.output(wholeFrames, a)
	reject(first)
	d.reply(ring.PacketMark, second)
	d.output(wholeFrames, a)
	d.empty()
}

func TestDirectBacklogLimit(t *testing.T) {
	d, mem := selectiveDesk(t)
	up := ring.OffControls + (2*ring.PacketChannel+1)*ring.ControlStride
	binary.LittleEndian.PutUint64(mem[up+ring.CtlTail:], 48)
	d.held = maxQueued - packetCost
	d.queue(d.framed(1))
	if d.out.err() != errSlow || d.held != maxQueued-packetCost {
		t.Fatal("accepted an overflowing bypass queue")
	}
	d.held = 0
	d.reply(ring.PacketMark, d.next(ring.PacketMark))
	d.empty()
}

func TestDirectAfterTicketAndDetach(t *testing.T) {
	d, _ := selectiveDesk(t)
	a := d.framed(bytes.Repeat([]byte{2}, 400)...)
	b := d.framed(3)
	d.queue(a)
	d.next(ring.PacketFrame)
	m := d.next(ring.PacketMark)
	d.reply(ring.PacketEcho, binary.LittleEndian.AppendUint64(nil, 1<<63|uint64(d.id)<<31|1))
	d.reply(ring.PacketMark, m)
	d.output(wholeFrames, a)
	d.queue(b)
	d.output(wholeFrames, b)
	if err := d.arrive([]byte{2}, true); err != nil {
		t.Fatal(err)
	}
	d.queue(b)
	d.next(ring.PacketIn)
	d.next(ring.PacketMark)
	d.hub.Detach()
	d.output(wholeFrames, b)
	d.empty()
}
