package config

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestMessages(t *testing.T) {
	for _, c := range []struct {
		markup       markup
		source, want string
		lost         string
	}{
		{miniMessage, "", `""`, ""},
		{miniMessage, "Server is restarting", `"Server is restarting"`, ""},
		{miniMessage, "<red>No", `{text:"No",color:"red"}`, ""},
		{miniMessage, "<lang:multiplayer.disconnect.server_full>", `{translate:"multiplayer.disconnect.server_full"}`, ""},
		{miniMessage, "<red><lang:disconnect.exceeded_packet_rate>", `{translate:"disconnect.exceeded_packet_rate",color:"red"}`, ""},
		{miniMessage, "a <b>b</b> c", `{text:"",extra:[{text:"a "},{text:"b",bold:1b},{text:" c"}]}`, ""},
		{miniMessage, "<#FF8000>x<reset>y<br>z", `{text:"",extra:[{text:"x",color:"#ff8000"},{text:"y\nz"}]}`, ""},
		{miniMessage, "<color:grey><!italic>x", `{text:"x",color:"gray",italic:0b}`, ""},
		{miniMessage, "<red>a<bold>b</red>c", `{text:"",extra:[{text:"a",color:"red"},{text:"b",color:"red",bold:1b},{text:"c"}]}`, ""},
		{miniMessage, `<lang:k:'<red>a:b':"it\"s">`, `{translate:"k",with:[{text:"a:b",color:"red"},{text:"it\"s"}]}`, ""},
		{miniMessage, "<lang_or:k:none>", `{translate:"k",fallback:"none"}`, ""},
		{miniMessage, "<key:key.jump>", `{keybind:"key.jump"}`, ""},
		{miniMessage, `\<red> 1 < 2 \\ <admin> <`, `"<red> 1 < 2 \\ <admin> <"`, ""},
		{miniMessage, "<gradient:red:blue>x</gradient> <hover:show_text:'<red>y'>z", `"x z"`, "<gradient>, <hover>"},
		{ampersand, "&cNo &lway\\n&rask <admin> & co", `{text:"",extra:[{text:"No ",color:"red"},{text:"way\n",color:"red",bold:1b},{text:"ask <admin> & co"}]}`, ""},
		{ampersand, "&x&1&2&3&4&5&6six &#ff0000", `{text:"six &#ff0000",color:"#123456"}`, ""},
		{section, "§lBye§4 now & §z §", `{text:"",extra:[{text:"Bye",bold:1b},{text:" now & §z §",color:"dark_red"}]}`, ""},
	} {
		got, lost := c.markup.parse(c.source)
		if s := nbt.Format(got.Value); s != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.source, s, c.want)
		}
		if s := strings.Join(lost, ", "); s != c.lost {
			t.Errorf("%q: lost %q, want %q", c.source, s, c.lost)
		}
	}
}

func FuzzMessage(f *testing.F) {
	f.Add("<red>a</red><lang:x:'<b>y'><#123456>\\<", uint8(0))
	f.Add("&x&1&2&3&4&5&6§", uint8(2))
	f.Fuzz(func(t *testing.T, source string, m uint8) {
		got, _ := markup(m % 3).parse(source)
		if _, ok := nbt.KindOf(got.Value); !ok {
			t.Fatalf("%q gives %v", source, got.Value)
		}
	})
}
