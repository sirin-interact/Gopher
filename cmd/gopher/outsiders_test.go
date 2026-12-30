package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// outsiders are plugins that open ports of their own, talk to other services or decide who may come in. try uses what a plugin is there for.
var outsiders = []struct {
	jar, name string
	since     string // the first version of the game that the plugin supports
	needs     []string
	files     map[string]string // in the folder of plugins, PORT stands for a free one
	known     []string          // errors that the plugin reports on every server like this one
	try       func(*outsider)
}{
	{"simple-voice-chat", "voicechat", "", nil, map[string]string{"voicechat/voicechat-server.properties": "port=PORT\nbind_address=127.0.0.1\n"},
		nil, tryVoice},
	{"skinsrestorer", "SkinsRestorer", "", nil, map[string]string{"SkinsRestorer/config.yml": "advanced:\n  noConnections: true\n", // or a join waits for Mojang
		"SkinsRestorer/skins/red.customskin": `{"skinName":"red","value":"` + redSkin + `","signature":"c2lnbmVk","dataVersion":1}`}, nil, trySkins},
	{"geyser", "Geyser-Spigot", "", nil, map[string]string{"Geyser-Spigot/config.yml": "bedrock:\n  address: 127.0.0.1\n  port: PORT\n  transport: both\n" +
		"  webrtc-port: PORT\n  signaling:\n    stun-discovery: false\nadvanced:\n  metrics:\n    enabled: false\n"},
		[]string{"net.minecraft.server.MinecraftServer"}, tryBedrock}, // it looks for a shorter way to the server
	{"discordsrv", "DiscordSRV", "", nil, nil, []string{"No bot token has been set in the config"}, tryDiscord},
	{"authmereloaded", "AuthMe", "", nil, nil, nil, tryAccounts},
	{"libertybans", "LibertyBans", "", nil, nil, nil, tryBans},
	{"azuvotifier", "Votifier", "", []string{"witness"}, map[string]string{"Votifier/config.yml": "host: 127.0.0.1\nport: PORT\ndebug: true\ntokens:\n  default: " + secret + "\n"},
		[]string{"SLF4J: "}, tryVotes},
	{"carbon", "CarbonChat", "", []string{"luckperms"}, map[string]string{"CarbonChat/config.conf": "config-version=1\nupdate-checker=false\n",
		"CarbonChat/channels/global.conf": channelOf("global", "<display_name>: <message>"),
		"CarbonChat/channels/staff.conf":  channelOf("staff", "[staff] <display_name>: <message>")}, nil, tryChannels},
	{"bluemap", "BlueMap", "26.1.2", nil, mapSettings(), nil, tryMap},
	{"imageframe", "ImageFrame", "", nil, map[string]string{"ImageFrame/config.yml": "UploadService:\n  Enabled: false\n  WebServer:\n    Host: 127.0.0.1\n    Port: PORT\n" +
		"Updater: false\n"}, nil, tryPictures},
}

const redSkin = "eyJ0ZXh0dXJlcyI6eyJTS0lOIjp7InVybCI6Imh0dHA6Ly90ZXh0dXJlcy5taW5lY3JhZnQubmV0L3RleHR1cmUvMCJ9fX0="

func channelOf(name, format string) string {
	return fmt.Sprintf("key=\"carbon:%s\"\nformat { basic { default_format=\"%s\" } }\nshould-register-commands=true\nradius=-1\n", name, format)
}

// outsider is a server with such a plugin. The players come when try wants them.
type outsider struct {
	insider
	ports []int
	dir   string
}

// TestOutsiders needs GOPHER_OUTSIDERS, a folder with the plugins above and those they need. They get libraries of their own from the network.
func TestOutsiders(t *testing.T) {
	jars := os.Getenv("GOPHER_OUTSIDERS")
	if jars == "" || hostProgram() == "" {
		t.Skip("GOPHER_OUTSIDERS is not set, or the plugin host is not built")
	}
	versions := provision.Versions()
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			for _, p := range outsiders {
				if slices.Index(versions, p.since) > slices.Index(versions, version) {
					continue
				}
				t.Run(p.name, func(t *testing.T) {
					k := *endToEnd(t, version)
					k.args = hostOptions
					var files []string
					for _, name := range append(slices.Clone(p.needs), p.jar) {
						jar := filepath.Join(jars, name+".jar")
						if _, err := os.Stat(jar); err != nil {
							jar = filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", name+".jar")
						}
						files = append(files, jar)
					}
					e := &outsider{dir: k.pluginFolder(t, "", files...)}
					if version == versions[0] && !leaveNames(t, e.dir, version) && slices.Contains(spigotNamed, p.name) {
						t.Skip("GOPHER_PAPER is not set, so nobody knows the names of Spigot")
					}
					e.prepare(t, p.files)
					e.running = k.start(t, e.dir)
					p.try(e)
					e.command("stop")
					e.wantEnd(exitOK)
					e.quiet(p.known)
				})
			}
		})
	}
}

func (e *outsider) prepare(t *testing.T, files map[string]string) {
	t.Helper()
	write := func(name, text string) {
		path := filepath.Join(e.dir, "plugins", filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	write("bStats/config.yml", "enabled: false\n")
	for name, text := range files {
		for strings.Contains(text, "PORT") {
			free, err := net.ListenPacket("udp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			port := free.LocalAddr().(*net.UDPAddr).Port
			free.Close()
			e.ports, text = append(e.ports, port), strings.Replace(text, "PORT", strconv.Itoa(port), 1)
		}
		write(name, text)
	}
}

func (e *outsider) quiet(complaints []string) {
	e.Helper()
	known := false
	for line := range strings.Lines(e.output()) {
		if strings.HasPrefix(line, "[") && !strings.Contains(line, " ERROR]: \tat ") {
			known = slices.ContainsFunc(complaints, func(c string) bool { return strings.Contains(line, c) })
		}
		bad := strings.HasPrefix(line, "\tat ") || strings.Contains(line, " ERROR]: ") || strings.Contains(line, "[missing]") || strings.Contains(line, "plugin call failed")
		if bad && !known {
			e.Errorf("the server said %s", line)
		}
	}
}

// payload returns what a client got last on a channel of plugins.
func (t *trace) payload(channel string) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range slices.Backward(t.packets) {
		if p.name != "custom_payload" {
			continue
		}
		r := wire.NewReader(p.body)
		r.VarInt()
		if r.String(wire.MaxString) == channel {
			return bytes.Clone(r.Rest())
		}
	}
	return nil
}

func (e *outsider) udp(port int) net.Conn {
	e.Helper()
	conn, err := net.Dial("udp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		e.Fatal(err)
	}
	e.Cleanup(func() { conn.Close() })
	return conn
}

// ask repeats a question over UDP until somebody answers.
func (e *outsider) ask(conn net.Conn, question []byte) []byte {
	e.Helper()
	answer := make([]byte, 4096)
	var n int
	var err error
	for end := time.Now().Add(patience); time.Now().Before(end); {
		if _, err = conn.Write(question); err == nil {
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
			if n, err = conn.Read(answer); err == nil {
				return answer[:n]
			}
		}
	}
	e.Fatalf("no answer from %s: %v", conn.RemoteAddr(), err)
	return nil
}

// tryVoice logs in as the modification of a client does: a secret comes over the game, and opens the other connection.
func tryVoice(e *outsider) {
	e.hasSaid("Voice chat server started at 127.0.0.1:" + strconv.Itoa(e.ports[0]))
	e.begin()
	version, _ := strconv.Atoi(regexp.MustCompile(`Compatibility version (\d+)`).FindStringSubmatch(e.output())[1])
	e.bob.must("register", e.bob.Payload("minecraft:register", []byte("voicechat:secret\x00voicechat:states")))
	e.bob.must("ask", e.bob.Payload("voicechat:request_secret", binary.BigEndian.AppendUint32(nil, uint32(version))))
	e.gets(e.toBob, "custom_payload", "voicechat:secret")
	const key = 16
	hello := e.toBob.payload("voicechat:secret")
	if len(hello) < 2*key+4 || int(binary.BigEndian.Uint32(hello[key:])) != e.ports[0] {
		e.Fatalf("the secret is %x", hello)
	}
	secret, id := hello[:key], hello[key+4:2*key+4]
	block, err := aes.NewCipher(secret)
	e.bob.must("use the secret", err)
	box, err := cipher.NewGCM(block)
	e.bob.must("use the secret", err)
	nonce := make([]byte, box.NonceSize())
	_, _ = rand.Read(nonce)
	const magic, authenticate, accepted = 0xFF, 5, 6
	sealed := box.Seal(nonce, nonce, slices.Concat([]byte{authenticate}, id, secret), nil)
	w := wire.Writer{}
	w.U8(magic)
	w.Raw(id)
	w.Bytes(sealed)
	r := wire.NewReader(e.ask(e.udp(e.ports[0]), w.B))
	if r.U8() != magic {
		e.Fatal("the answer is not one of the voice chat")
	}
	answer := r.Take(int(r.VarInt()))
	plain, err := box.Open(nil, answer[:len(nonce)], answer[len(nonce):], nil)
	if err != nil || plain[0] != accepted {
		e.Errorf("the voice chat answers %x, %v", plain, err)
	}
	// Whoever is told that he cannot take part gets a text that his client translates.
	e.alice.must("ask", e.alice.Payload("voicechat:request_secret", binary.BigEndian.AppendUint32(nil, uint32(version)-1)))
	e.alice.hears("message.voicechat.incompatible_version")
}

func trySkins(e *outsider) {
	e.begin()
	e.toAlice.forget()
	e.toBob.forget()
	at := e.bob.Position()
	e.command("skin set red Bob")
	e.gets(e.toAlice, "player_info_update", redSkin)
	e.gets(e.toAlice, "add_entity")
	e.alice.seesPlayer(at)
	e.gets(e.toBob, "player_info_update", redSkin)
	e.gets(e.toBob, "respawn")
	e.bob.must("arrive", e.bob.Ready(soon(e.T)))
	e.bob.walk(at.X+3, at.Z)
	e.alice.seesPlayer(e.bob.Position())
	e.toAlice.forget()
	e.bob.Close()
	e.says("Bob left the game")
	e.bob, e.toBob = e.enter("Bob")
	e.gets(e.toAlice, "player_info_update", redSkin)
}

// tryBedrock asks for the line of the server list that clients of the other edition show.
func tryBedrock(e *outsider) {
	e.hasSaid("[Geyser-Spigot] Done (")
	e.begin()
	const ping, pong = 1, 0x1C
	magic := []byte{0x00, 0xFF, 0xFF, 0x00, 0xFE, 0xFE, 0xFE, 0xFE, 0xFD, 0xFD, 0xFD, 0xFD, 0x12, 0x34, 0x56, 0x78}
	question := slices.Concat([]byte{ping}, make([]byte, 8), magic, []byte("somebody"))
	answer := e.ask(e.udp(e.ports[0]), question)
	if answer[0] != pong || !bytes.Contains(answer, []byte("MCPE;")) {
		e.Errorf("the other edition gets %q", answer)
	}
	e.command("geyser version")
	e.says("Geyser version")
}

func tryDiscord(e *outsider) {
	e.hasSaid("No bot token has been set in the config; a bot token is required to connect to Discord.")
	e.begin()
	e.alice.runs("discord")
	e.alice.hears("Please enter a valid token")
}

// fillIn answers a dialog as somebody who types into all its fields, one after the other, and then takes the first button.
func fillIn(after time.Duration, what ...string) func(client.Dialog) *client.Answer {
	return func(d client.Dialog) *client.Answer {
		a := &client.Answer{After: after, Fields: map[string]any{}}
		for i, field := range d.Inputs {
			a.Fields[field.Key] = what[min(i, len(what)-1)]
		}
		return a
	}
}

func tryAccounts(e *outsider) {
	join := func(name string, answer func(client.Dialog) *client.Answer) (bot, *trace) {
		e.Helper()
		t := &trace{names: e.kit.data.Packets["play.clientbound"]}
		return e.join(client.Options{Name: name, Lenient: true, Dialog: answer, Record: t.record}), t
	}
	refused := func(name, why string, answer func(client.Dialog) *client.Answer) {
		e.Helper()
		b, err := e.dial(client.Options{Name: name, Lenient: true, Dialog: answer})
		if err == nil { // the plugin may think about it for a moment
			e.expelled(bot{b, e.T, e.kit}, why)
			return
		}
		var kicked *client.Kicked
		if !errors.As(err, &kicked) || !strings.Contains(kicked.Reason, why) {
			e.Errorf("%s was sent away with %v", name, err)
		}
	}
	later := func(d client.Dialog) *client.Answer {
		if d.Buttons == nil || d.Inputs == nil {
			return nil
		}
		return &client.Answer{Button: 1} // which cancels
	}
	// The plugin learns of a new account in the background. On a busy machine it may look for it too early, and then one has to log in.
	registered := func(b bot, password string) {
		e.Helper()
		b.hears("Successfully registered")
		m, err := b.Hear(soon(e.T), func(m client.Message) bool {
			return strings.Contains(m.Text, "Successful login") || strings.Contains(m.Text, "This user isn't registered")
		})
		b.must("hear that the login worked", err)
		if !strings.Contains(m.Text, "Successful login") {
			b.runs("login " + password)
			b.hears("Successful login")
		}
	}
	e.command("difficulty peaceful")
	e.alice, e.toAlice = join("Alice", fillIn(17*time.Second, "apple42")) // longer than a server waits before it asks who is still there
	registered(e.alice, "apple42")
	e.bob, e.toBob = join("Bob", later)
	e.bob.hears("/register")
	at := e.bob.Position()
	short, cancel := context.WithTimeout(e.Context(), 3*time.Second) // whoever does not log in has to leave after a while
	_ = e.bob.WalkTo(short, at.X+2, at.Z)
	cancel()
	if d := distance(e.bob.Position(), at); d > 1 {
		e.Errorf("Bob walks %.2f blocks before he has logged in", d)
	}
	e.bob.must("chat", e.bob.Chat("let me in"))
	e.bob.runs("minecraft:me waves")
	e.bob.runs("register banana42 banana42")
	registered(e.bob, "banana42")
	e.bob.must("chat", e.bob.Chat("here I am"))
	e.alice.hears("here I am")
	e.bob.runs("minecraft:me bows")
	e.gets(e.toAlice, "player_chat", "bows")
	if e.toAlice.has("player_chat", "let me in") || e.toAlice.has("system_chat", "let me in") || e.toAlice.has("player_chat", "waves") || e.toAlice.has("system_chat", "waves") {
		e.Error("Bob could chat or use commands before he had logged in")
	}
	e.bob.walk(at.X+2, at.Z)
	at = e.bob.Position()
	e.bob.Close()
	e.says("Bob left the game")

	time.Sleep(time.Second) // the plugin takes a moment to notice that
	refused("Bob", "Wrong password", fillIn(0, "cherry42"))
	refused("Bob", "canceled the login", later)
	e.bob, e.toBob = join("Bob", fillIn(0, "banana42"))
	e.bob.hears("Successful login")
	if d := distance(e.bob.Position(), at); d > 1 {
		e.Errorf("Bob comes back %.2f blocks away", d)
	}
	e.bob.walk(at.X+2, at.Z)
}

func (e *outsider) expelled(b bot, why string) {
	e.Helper()
	select {
	case <-b.Done():
	case <-time.After(patience):
		e.Fatalf("%s is still there", b.Name())
	}
	var kicked *client.Kicked
	if err := b.Err(); !errors.As(err, &kicked) || !strings.Contains(kicked.Reason, why) {
		e.Errorf("%s lost the connection with %v", b.Name(), err)
	}
}

func tryBans(e *outsider) {
	if strings.Contains(e.output(), "Failed to download dependency") {
		e.Skip("the place that has the rest of the plugin does not give it away at the moment")
	}
	e.begin()
	e.alice.runs("ban Bob stealing_diamonds")
	e.expelled(e.bob, "stealing_diamonds")
	if _, err := e.dial(client.Options{Name: "Bob"}); err == nil || !strings.Contains(err.Error(), "stealing_diamonds") {
		e.Errorf("Bob is not kept out: %v", err)
	}
	e.alice.runs("unban Bob")
	e.alice.hears("Unbanned Bob")
	e.bob, e.toBob = e.enter("Bob")
	e.alice.runs("mute Bob shouting")
	e.bob.hears("shouting")
	e.toAlice.forget()
	e.bob.must("chat", e.bob.Chat("I am quiet"))
	e.bob.hears("shouting")
	e.alice.runs("unmute Bob")
	e.alice.hears("Unmuted Bob")
	e.bob.must("chat", e.bob.Chat("I am back"))
	e.alice.hears("I am back")
	if e.toAlice.has("player_chat", "I am quiet") || e.toAlice.has("system_chat", "I am quiet") {
		e.Error("Alice hears Bob although he is muted")
	}
}

// tryVotes votes like a list of servers on the web, with the second version of the protocol.
func tryVotes(e *outsider) {
	e.command("witness watch Votifier com.vexsoftware.votifier.model.VotifierEvent")
	e.says("Saw the end of watch")
	var conn net.Conn
	for end := time.Now().Add(patience); conn == nil; time.Sleep(20 * time.Millisecond) { // it opens its port in the background
		var err error
		if conn, err = net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", e.ports[0])); err != nil && time.Now().After(end) {
			e.Fatal(err)
		}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(patience))
	in := bufio.NewReader(conn)
	greeting, err := in.ReadString('\n')
	challenge, ok := strings.CutPrefix(strings.TrimSpace(greeting), "VOTIFIER 2 ")
	if err != nil || !ok {
		e.Fatalf("Votifier greets with %q, %v", greeting, err)
	}
	vote, _ := json.Marshal(map[string]any{"username": "Alice", "serviceName": "a list", "address": "127.0.0.1", "timestamp": time.Now().UnixMilli(), "challenge": challenge})
	sum := hmac.New(sha256.New, []byte(secret))
	sum.Write(vote)
	message, _ := json.Marshal(map[string]string{"payload": string(vote), "signature": base64.StdEncoding.EncodeToString(sum.Sum(nil))})
	const magic = 0x733A
	packet := binary.BigEndian.AppendUint16(nil, magic)
	packet = binary.BigEndian.AppendUint16(packet, uint16(len(message)))
	if _, err := conn.Write(append(packet, message...)); err != nil {
		e.Fatal(err)
	}
	if answer, err := in.ReadString('}'); err != nil || !strings.Contains(answer, `"ok"`) {
		e.Errorf("Votifier answers %q, %v", answer, err)
	}
	e.says("Saw the event VotifierEvent")
}

func tryChannels(e *outsider) {
	for _, permission := range []string{"channel.global", "channel.global.see", "channel.global.speak", "whisper", "whisper.send", "whisper.receive", "whisper.reply"} {
		e.command("lp group default permission set carbon." + permission + " true")
		// LuckPerms has no texts for a moment while it loads its translations again after the start.
		e.expect(regexp.MustCompile(`Set carbon\.`+regexp.QuoteMeta(permission)+` to true for default|luckperms\.command\.generic\.permission\.set`), patience)
	}
	e.begin()
	e.alice.must("chat", e.alice.Chat("in style"))
	e.bob.hears("Alice: in style")
	e.alice.runs("whisper Bob a secret")
	e.bob.hears("a secret")
	e.bob.runs("reply me too")
	e.alice.hears("me too")
	e.alice.runs("channel staff")
	e.alice.hears("You are now messaging staff")
	e.toBob.forget()
	e.alice.must("chat", e.alice.Chat("only for us"))
	e.alice.hears("[staff] Alice: only for us")
	if e.toBob.has("player_chat", "only for us") || e.toBob.has("system_chat", "only for us") {
		e.Error("Bob reads the channel of others")
	}
}

const mapTile = "bluemap/web/maps/world/tiles/1/x0/z0.png" // seen from above, with a pixel for each block

// mapSettings lets the plugin have the client of the game, but only where somebody has agreed to its terms and has it already.
func mapSettings() map[string]string {
	if os.Getenv("GOPHER_CLIENTS") == "" {
		return nil
	}
	return map[string]string{
		"BlueMap/core.conf":          "accept-download: true\ndata: \"bluemap\"\nrender-thread-count: 1\nscan-for-mod-resources: false\nmetrics: false\nupdate-cooldown: 1\n",
		"BlueMap/webserver.conf":     "enabled: false\nwebroot: \"bluemap/web\"\nip: \"127.0.0.1\"\nport: 0\n",
		"BlueMap/storages/file.conf": "storage-type: file\nroot: \"bluemap/web/maps\"\ncompression: none\n",
	}
}

// tryMap looks at the map before and after somebody has built something.
func tryMap(e *outsider) {
	if mapSettings() == nil {
		e.says("You must accept the required file download in order for BlueMap to work!")
		e.begin()
		e.command("bluemap")
		e.says("BlueMap")
		return
	}
	e.begin()
	golden := func(want bool) {
		e.Helper()
		for end := time.Now().Add(startLimit); ; time.Sleep(200 * time.Millisecond) {
			file, err := os.ReadFile(filepath.Join(e.dir, filepath.FromSlash(mapTile)))
			if err == nil {
				if picture, err := png.Decode(bytes.NewReader(file)); err == nil {
					if r, g, b, a := picture.At(8, 8).RGBA(); a != 0 && (r > 0xC000 && g > 0x9000 && b < 0x8000) == want {
						return
					}
				}
			}
			if time.Now().After(end) {
				e.Fatalf("the map does not show gold %v (%v)", want, err)
			}
		}
	}
	e.command("tp Alice 8 -60 8")
	golden(false)
	e.command("fill 0 -60 0 15 -60 15 gold_block")
	e.command("save-all")
	golden(true)
}

// tryPictures puts a picture from a web server on this machine on two maps, one of them in a frame.
func tryPictures(e *outsider) {
	drawing := image.NewRGBA(image.Rect(0, 0, 256, 128))
	for y := range 128 {
		for x := range 256 {
			drawing.Set(x, y, color.RGBA{R: uint8(255 * (1 - x/128)), B: uint8(255 * (x / 128)), A: 255})
		}
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_ = png.Encode(w, drawing)
	}))
	defer web.Close()
	e.begin()
	e.settle("op Alice", "gamemode creative Alice")
	e.alice.runs("imageframe create pair " + web.URL + "/pair.png 2 1")
	e.alice.until("two maps", func() bool { return e.alice.carries("minecraft:filled_map") == 2 })
	half := func(b bot, id int32) uint8 {
		m := b.seesMap(id, "its half of the picture", func(m client.Map) bool { return m.At(1, 1) != 0 && m.At(1, 1) == m.At(126, 126) })
		return m.At(1, 1)
	}
	shows := func(b bot) {
		if red, blue := half(b, 0), half(b, 1); red == blue {
			e.Errorf("both halves of the picture have the colour %d", red)
		}
	}
	shows(e.alice)
	e.command(`minecraft:summon item_frame 1 -59 4 {Facing:3b,Fixed:1b,Item:{id:"minecraft:filled_map",count:1,components:{"minecraft:map_id":1}}}`)
	half(e.bob, 1)
	e.stop()
	e.running = e.kit.start(e.T, e.dir)
	e.alice, e.toAlice = e.enter("Alice")
	shows(e.alice)
}
