package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// panel is a program that manages the server.
type panel struct {
	t    *testing.T
	conn net.Conn
	in   *bufio.Reader
}

func newPanel(t *testing.T, addr, secret string) *panel {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(2 * time.Minute))
	fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nAuthorization: Bearer %s\r\n\r\n", secret)
	p := &panel{t, conn, bufio.NewReader(conn)}
	if a, err := http.ReadResponse(p.in, nil); err != nil || a.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("got %+v, %v", a, err)
	}
	return p
}

// reads returns the first message with some words in it.
func (p *panel) reads(words string) string {
	p.t.Helper()
	for {
		head := make([]byte, 2)
		if _, err := io.ReadFull(p.in, head); err != nil {
			p.t.Fatalf("%s: %v", words, err)
		}
		size := int(head[1])
		if size == 126 {
			if _, err := io.ReadFull(p.in, head); err != nil {
				p.t.Fatal(err)
			}
			size = int(binary.BigEndian.Uint16(head))
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(p.in, body); err != nil {
			p.t.Fatal(err)
		}
		if strings.Contains(string(body), words) {
			return string(body)
		}
	}
}

func (p *panel) call(method, params string) string {
	p.t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":7,"method":"minecraft:%s","params":%s}`, method, params)
	frame := append(binary.BigEndian.AppendUint16([]byte{0x81, 0x80 | 126}, uint16(len(body))), 0, 0, 0, 0)
	if _, err := p.conn.Write(append(frame, body...)); err != nil {
		p.t.Fatal(err)
	}
	return strings.TrimSuffix(strings.TrimPrefix(p.reads(`"id":7,`), `{"jsonrpc":"2.0","id":7,`), "}")
}

func TestPasswordOfTheKeystoreWithoutPlugins(t *testing.T) {
	s := &site{line: cli.Line{JVM: []string{"-Xmx2G", "-Dmanagement.tls.keystore.password=old", "-Dmanagement.tls.keystore.password=word word"}}}
	t.Setenv("_JAVA_OPTIONS", "")
	if got := s.jvmFlag(keystoreFlag); got != "word word" {
		t.Errorf("the start line says %q", got)
	}
	t.Setenv("_JAVA_OPTIONS", "-Xms1G -Dmanagement.tls.keystore.password=other")
	if got := s.jvmFlag(keystoreFlag); got != "other" {
		t.Errorf("the environment says %q", got)
	}
}

func TestPanelComesBeforeTheServer(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, k *kit) {
		r := k.launch(t, k.folder(t, "management-server-enabled=true\nmanagement-server-tls-enabled=false\nmanagement-server-secret="+strings.Repeat("x", 40)+"\n"))
		_, addr, _ := strings.Cut(r.says("The management server listens on ws://"), "ws://")
		newPanel(t, strings.TrimSpace(addr), strings.Repeat("x", 40)).reads("notification/server/started")
		r.expect(ready, startLimit)
	})
}

// TestPanel manages a server over the protocol of the game while somebody plays.
func TestPanel(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, k *kit) {
		dir := k.folder(t, "management-server-enabled=true\nmanagement-server-tls-enabled=false\n")
		r := k.start(t, dir)
		m := regexp.MustCompile(`The management server listens on ws://(\S+)`).FindStringSubmatch(r.output())
		if m == nil {
			t.Fatal("there is no management server")
		}
		file := func() string {
			data, err := os.ReadFile(filepath.Join(dir, "server.properties"))
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
		secret := regexp.MustCompile(`(?m)^management-server-secret=(\w{40})\r?$`).FindStringSubmatch(file())
		if secret == nil {
			t.Fatal("the secret is not in server.properties")
		}
		p := newPanel(t, m[1], secret[1])
		alice, bob := r.join(client.Options{Name: "Alice"}), r.join(client.Options{Name: "Bob"})
		p.reads("notification/players/joined")
		p.reads("notification/players/joined")
		if got := p.call("server/status", "[]"); !strings.Contains(got, `"name":"Alice"`) || !strings.Contains(got, `"started":true`) || !strings.Contains(got, `"name":"`+k.version+`"`) {
			t.Errorf("got %s", got)
		}
		for _, x := range [][3]string{
			{"serversettings/max_players/set", "[7]", `"result":7`}, {"serversettings/motd/set", `["By the panel"]`, `"result":"By the panel"`},
			{"serversettings/difficulty/set", `["hard"]`, `"result":"hard"`}, {"serversettings/use_allowlist/set", `[true]`, `"result":true`},
			{"serversettings/operator_user_permission_level/set", `[2]`, `"result":2`}, {"serversettings/view_distance/set", `[6]`, `"result":6`},
			{"gamerules/update", `[{"key":"minecraft:keep_inventory","value":true}]`, `"result":{"key":"minecraft:keep_inventory","type":"boolean","value":true}`},
			{"server/system_message", `[{"message":{"literal":"Hello from outside"}}]`, `"result":true`},
			{"server/save", `[false]`, `"result":true`},
		} {
			if got := p.call(x[0], x[1]); got != x[2] {
				t.Errorf("%s: got %s", x[0], got)
			}
		}
		p.reads("notification/server/saved")
		alice.hears("Hello from outside")
		if s := r.status(); s.Players.Max != 7 {
			t.Errorf("the server list says %+v", s.Players)
		}
		if got := file(); !strings.Contains(got, "max-players=7") || !strings.Contains(got, "motd=By the panel") || !strings.Contains(got, "white-list=true") {
			t.Errorf("server.properties is\n%s", got)
		}
		if got := p.call("operators/add", `[[{"player":{"name":"Alice"}}]]`); !strings.Contains(got, `"permissionLevel":2`) {
			t.Errorf("got %s", got)
		}
		r.command("gamerule minecraft:keep_inventory false")
		p.reads(`"value":false`)
		if got := p.call("players/kick", `[[{"player":{"name":"Bob"},"message":{"literal":"Off you go"}}]]`); !strings.Contains(got, `"name":"Bob"`) {
			t.Errorf("got %s", got)
		}
		r.expelled(bob, patience, "Off you go")
		p.reads("notification/players/left")
		if got := p.call("server/stop", "[]"); got != `"result":true` {
			t.Errorf("got %s", got)
		}
		p.reads("notification/server/stopping")
		p.reads("notification/server/saving")
		p.reads("notification/server/saved")
		r.wantEnd(0)
	})
}
