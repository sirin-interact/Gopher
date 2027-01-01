package codec

import (
	"bytes"
	"testing"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// quietly returns a codec of every release that says nothing about values it leaves out.
func quietly(f *testing.F) (codecs [len(releases)]*Codec) {
	for i, r := range releases {
		d, packets := smallDataOf(r)
		c, err := New(Config{Table: NewTable(), Data: d, Packets: packets, Warn: func(error) {}})
		if err != nil {
			f.Fatal(err)
		}
		codecs[i] = c
	}
	return codecs
}

// FuzzComponent sends components as files and commands have them. Whatever is sent can be read, or everybody who sees the item is disconnected.
func FuzzComponent(f *testing.F) {
	codecs := quietly(f)
	for i, r := range releases {
		give := func(name, hex string) {
			id := must(codecs[i].lookup(componentTypes, name))
			if v, err := codecs[i].Component(id, unhex(f, hex)); err == nil {
				if _, ok := nbt.KindOf(v); ok {
					f.Add(uint8(i), uint8(id), nbt.Format(v))
				}
			}
		}
		for _, v := range olderComponents {
			if r.protocol >= v.first && r.protocol <= v.last {
				give(v.name, v.hex)
			}
		}
		if r == latest {
			for _, v := range componentVectors {
				give(v.name, v.hex)
			}
		}
	}
	f.Fuzz(func(t *testing.T, version, component uint8, saved string) {
		c := codecs[int(version)%len(codecs)]
		id := registry.ID(int(component) % len(c.components))
		v, err := nbt.Parse(saved)
		s := c.components[id]
		if err != nil || !utf8.ValidString(saved) || s.Write == nil || s.Read == nil {
			return
		}
		sent, err := encoded(c, func(e *Encoder) { s.Write(e, v) })
		if err != nil {
			return
		}
		d := &Decoder{codec: c}
		d.Reset(sent)
		got := s.Read(d)
		if err := d.Close(); err != nil {
			t.Fatalf("%s %s is sent as %x, which nobody can read: %v", c.data.Reg[componentTypes].Key(id), saved, sent, err)
		}
		again, err := encoded(c, func(e *Encoder) { s.Write(e, got) })
		if err != nil || !bytes.Equal(again, sent) {
			t.Errorf("%s %s is sent as %x, and as %x after it came back, %v", c.data.Reg[componentTypes].Key(id), saved, sent, again, err)
		}
	})
}

// FuzzText sends texts of plugins, commands and files. Clients get only what they can parse.
func FuzzText(f *testing.F) {
	codecs := quietly(f)
	f.Add(uint8(0), `[{text:"a",color:"red",click_event:{action:"open_url",url:"https://example.com"}},{translate:"b",with:["c",1,{text:"d"}],hover_event:{action:"show_text",value:"e"}}]`)
	f.Add(uint8(1), `{score:{name:"@s",objective:"a"},extra:[{keybind:"key.jump"},{selector:"@a",separator:","},{nbt:"a",storage:"b:c"}],shadow_color:5,font:"a:b"}`)
	f.Add(uint8(4), `{text:"a",hover_event:{action:"show_item",id:"minecraft:stone",components:{"minecraft:custom_name":"b"}},extra:[{sprite:"a:b"},{player:{name:"c"}}]}`)
	f.Fuzz(func(t *testing.T, version uint8, source string) {
		c := codecs[int(version)%len(codecs)]
		v, err := nbt.Parse(source)
		if err != nil || !utf8.ValidString(source) {
			return
		}
		sent, err := encoded(c, func(e *Encoder) { e.Component(text.Text{Value: v}) })
		if err != nil {
			t.Fatalf("%s cannot be sent: %v", source, err)
		}
		back, n, err := nbt.DecodeNetwork(sent)
		if err != nil || n != len(sent) {
			t.Fatalf("%s is sent as %x: %v", source, sent, err)
		}
		if _, err := encoded(c, func(e *Encoder) { checkText(e, back) }); err != nil {
			t.Errorf("%s is sent as %s, which is no text: %v", source, nbt.Format(back), err)
		}
		new(command.Lang).Plain(text.Text{Value: v})
	})
}
