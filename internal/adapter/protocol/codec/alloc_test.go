package codec

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

var hotMessages = []out.Message{
	&out.EntityMove{ID: 300, DX: 100, DY: -20, DZ: 7, Rot: geom.Rot{Yaw: 33}, HasPos: true, HasRot: true, OnGround: true},
	&out.EntityMove{ID: 300, DX: 100, HasPos: true},
	&out.EntityMove{ID: 300, Rot: geom.Rot{Yaw: 33}, HasRot: true},
	&out.EntityHead{ID: 300, Yaw: 45},
	&out.EntitySync{ID: 300, Pos: far, HeadYaw: 45},
	&out.BlockChange{Pos: near, State: 5474},
	&out.SectionChange{X: 1, Y: 2, Z: 3, Cells: []out.Cell{{Index: 5, State: 1}, {Index: 9, State: 5474}}},
	&out.EntityVelocity{ID: 300, Vel: geom.Vec3{X: 0.1, Y: -0.25, Z: 1.5}},
	&out.KeepAlive{ID: 1},
	&out.EntityData{ID: 300, Type: 103, Fields: []out.Field{{Index: 0, Value: int8(2)}, {Index: 1, Value: int32(300)}, {Index: 2, Value: plainText("x")}}},
	&out.Bundle{Items: []out.Message{&out.HeldSlot{Slot: 1}, &out.EntityHead{ID: 300}}},
}

func TestMessagesDoNotAllocate(t *testing.T) {
	f, err := frame.NewFramer(1, 1, 256, func(int) *buf.Frame { return nil })
	if err != nil {
		t.Fatal(err)
	}
	packet, framed := make([]byte, 0, 1024), make([]byte, 0, 1024)
	for _, r := range releases {
		messages := slices.Clone(hotMessages)
		for _, v := range outVectors {
			if _, rare := v.message.(*out.Tags); r == latest && !rare {
				messages = append(messages, v.message)
			}
		}
		for _, v := range olderOut {
			if r.protocol >= v.first && r.protocol <= v.last {
				messages = append(messages, v.message)
			}
		}
		c := smallOf(t, r)
		for _, m := range messages {
			expectNoAllocs(t, fmt.Sprintf("%s: %T", r.name, m), func() {
				packet, _ = c.Append(packet[:0], m)
				framed, _ = f.Append(0, framed[:0], packet)
			})
			if len(framed) < 2 {
				t.Errorf("%s: %T was not encoded", r.name, m)
			}
		}
	}
}

func BenchmarkAppend(b *testing.B) {
	packet := make([]byte, 0, 256)
	for _, r := range []release{releases[0], latest} {
		c := smallOf(b, r)
		for name, m := range map[string]out.Message{
			"move": hotMessages[0], "block": hotMessages[5], "item": &out.CursorItem{Item: blade}, "inventory": &out.Contents{Items: slices.Repeat([]item.Stack{blade}, 46)},
		} {
			b.Run(r.name+" "+name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					packet, _ = c.Append(packet[:0], m)
				}
			})
		}
	}
}

func BenchmarkDecodeMove(b *testing.B) {
	c := small(b)
	packet := unhex(b, "1f 3ff00000000000004000000000000000400800000000000042340000c1f0000002")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.Decode(packet); err != nil {
			b.Fatal(err)
		}
	}
}
