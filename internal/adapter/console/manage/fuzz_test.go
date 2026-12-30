package manage

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// FuzzAnswer sends messages to a server with two lists that are not empty.
func FuzzAnswer(f *testing.F) {
	who := `{"id":"01000000-0000-0000-0000-000000000001","name":"Alice"}`
	for method, params := range map[string]string{
		"allowlist": "", "allowlist/add": `[[{"name":"bob"}]]`, "allowlist/set": `{"players":[` + who + `]}`, "operators/set": `[[{"player":` + who + `,"permissionLevel":2,"bypassesPlayerLimit":true}]]`,
		"bans/add":    `[[{"player":{"name":"Alice"},"reason":"no","expires":"2099-01-02T03:04:05Z"}]]`,
		"ip_bans/add": `[[{"ip":"10.0.0.9","source":"me"},{"player":` + who + `}]]`, "ip_bans/remove": `[["::ffff:10.0.0.9"]]`, "server/save": "[true]",
		"server/system_message": `[{"message":{"translatable":"a","translatableParams":["b"]},"overlay":true,"receivingPlayers":[` + who + `]}]`, "players/kick": `[[{"player":` + who + `,"message":{"literal":"c"}}]]`,
		"serversettings/max_players/set": "[7]", "serversettings/difficulty/set": `["hard"]`, "serversettings/player_idle_timeout/set": "[61]", "gamerules/update": `[{"key":"random_tick_speed","value":"5"}]`,
	} {
		if params != "" {
			params = `,"params":` + params
		}
		f.Add([]byte(`{"jsonrpc":"2.0","id":1,"method":"minecraft:` + method + `"` + params + `}`))
	}
	f.Add([]byte(`[{"id":"a","method":"rpc.discover"},{"method":"minecraft:players"},3]`))
	f.Fuzz(func(t *testing.T, message []byte) {
		s := &Server{Secret: secret, Version: Version{"26.4.1", 779}, Warnf: t.Logf, Backend: &town{rules: []Rule{{Name: "minecraft:random_tick_speed", Max: 100}}}}
		for range 2 {
			if got := s.answer(t.Context(), message); got != nil && !json.Valid(got) {
				t.Errorf("answered %q", got)
			}
		}
		for _, name := range []string{"allowlist", "operators", "bans", "ip_bans", "gamerules", "server/status"} {
			if got := s.answer(t.Context(), []byte(`{"id":1,"method":"minecraft:`+name+`"}`)); !bytes.Contains(got, []byte(`"result"`)) {
				t.Errorf("%s: %s", name, got)
			}
		}
	})
}

// pipe has what a client sends, and drops the answers.
type pipe struct{ io.Reader }

func (pipe) Write(b []byte) (int, error)      { return len(b), nil }
func (pipe) Close() error                     { return nil }
func (pipe) LocalAddr() net.Addr              { return nil }
func (pipe) RemoteAddr() net.Addr             { return nil }
func (pipe) SetDeadline(time.Time) error      { return nil }
func (pipe) SetReadDeadline(time.Time) error  { return nil }
func (pipe) SetWriteDeadline(time.Time) error { return nil }

func FuzzFrames(f *testing.F) {
	frame := func(head byte, body string) []byte {
		b := []byte{head, 0x80 | size16}
		b = append(binary.BigEndian.AppendUint16(b, uint16(len(body))), 0, 0, 0, 0)
		return append(b, body...)
	}
	f.Add(frame(0x81, "hello"))
	f.Add(append(append(frame(0x01, "he"), 0x89, 0x80, 1, 2, 3, 4), frame(0x80, "llo")...))
	f.Add([]byte{0x88, 0x82, 0, 0, 0, 0, 3, 232})
	f.Add(append([]byte{0x81, 0x80 | size64, 0, 0, 0, 0, 0, 0, 0, 2, 1, 1, 1, 1}, "ab"...))
	f.Fuzz(func(t *testing.T, input []byte) {
		from := pipe{bytes.NewReader(input)}
		s := &socket{conn: from, in: bufio.NewReader(from)}
		for {
			message, err := s.next()
			if err != nil {
				s.end(err)
				return
			}
			if len(message) > len(input) || strings.ToValidUTF8(string(message), "") != string(message) {
				t.Errorf("message %q", message)
			}
		}
	})
}
