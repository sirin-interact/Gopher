package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/session"
)

// TestHerald lets players sign what they say and a plugin deal with it. The bots check every signature and its place in the chain
// like a real client, and end when something is wrong.
func TestHerald(t *testing.T) { eachVersion(t, testHerald) }

func testHerald(t *testing.T, k *kit) {
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "herald.jar")
	if _, err := os.Stat(jar); hostProgram() == "" || err != nil {
		t.Skip("the test plugins are not built")
	}
	service, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	recordings := t.TempDir()
	own := *k
	own.args = hostOptions
	k = &own
	r := k.start(t, k.pluginFolder(t, "online-mode=true\n", jar), "GOPHER_SESSION_SERVICE="+service.URL())
	tapes := map[string]*capture.Writer{}
	recording := func(name string) string { return filepath.Join(recordings, name+".capture") }
	join := func(name string, o client.Options) bot {
		tape, err := capture.Create(recording(name), k.data.Version.Protocol)
		if err != nil {
			t.Fatal(err)
		}
		tapes[name] = tape
		o.Name, o.Account, o.Record = name, service.Account(name), tape.Record
		return r.join(o)
	}
	alice, bob := join("Alice", client.Options{}), join("Bob", client.Options{})
	gets := func(b bot, from, text, original string) {
		t.Helper()
		b.until(fmt.Sprintf("%q from %s", text, from), func() bool {
			for _, m := range b.Heard() {
				if m.From == from && m.Text == text && m.Original == original {
					return true
				}
			}
			return false
		})
	}
	say := func(b bot, text string) { t.Helper(); b.must("say "+text, b.Chat(text)) }
	pause := func() { time.Sleep(200 * time.Millisecond) } // nobody may write too much

	say(alice, "hello there")
	gets(bob, "Alice", "hello there", "hello there")
	gets(alice, "Alice", "hello there", "hello there")
	r.says(`Read "hello there", signed: true, can go: true, system: false, own: true, recent: true`)
	r.command("herald delete")
	bob.until("the message is gone", func() bool { return bob.Heard()[len(bob.Heard())-1].Deleted })
	say(bob, "swap this")
	gets(alice, "Bob", "swapped", "swap this")
	say(bob, "format this")
	gets(alice, "Bob", "[Bob] format this", "format this")
	say(bob, "each of you")
	gets(alice, "Bob", "for Alice: each of you", "each of you")
	gets(bob, "Bob", "for Bob: each of you", "each of you")
	say(bob, "hide this")
	say(bob, "not this")
	gets(alice, "Bob", "not this", "not this")

	pause()
	alice.must("whisper", alice.SignedCommand("msg Bob", "a secret"))
	gets(bob, "Alice", "a secret", "a secret")
	gets(alice, "Alice", "a secret", "a secret")
	alice.must("act", alice.SignedCommand("me", "waves"))
	gets(bob, "Alice", "waves", "waves")
	alice.must("shout", alice.SignedCommand("shout", "to the hills"))
	r.says(`Shouted "to the hills", signed: true`)
	gets(bob, "Alice", "to the hills", "to the hills")
	pause()
	r.command("herald speak Alice")
	gets(bob, "", "I am a puppet", "")
	r.command("herald whisper Alice Bob")
	gets(bob, "", "like this", "")
	say(alice, "still trusted")
	gets(bob, "Alice", "still trusted", "still trusted")

	// Somebody new gets what was said before he came, and a message that others had already.
	carol := join("Carol", client.Options{})
	say(alice, "once more")
	gets(carol, "Alice", "once more", "once more")
	r.says(`Read "once more"`)
	r.command("herald repeat Carol")
	for range 3 {
		pause()
		say(carol, "me too")
		say(bob, "and me")
	}
	bob.must("fetch a new key", bob.Introduce())
	say(bob, "new key")
	for _, b := range []bot{alice, bob, carol} {
		gets(b, "Bob", "new key", "new key")
	}

	// An unsigned message gets through only shortly after the login, when the key may still be on its way.
	quiet := join("Quiet", client.Options{Silent: true})
	say(quiet, "no key yet")
	gets(alice, "", "no key yet", "")
	r.says(`Read "no key yet", signed: false, can go: false`)
	r.command("herald profiles")
	r.says("Secure profiles: true")
	say(alice, "the end")
	gets(quiet, "Alice", "the end", "the end")
	r.stop()
	for name, tape := range tapes {
		if err := tape.Close(); err != nil {
			t.Fatal(err)
		}
		k.showToGame(t, recording(name), "CONFORMANCE_ACCOUNT_KEY="+base64.StdEncoding.EncodeToString(session.PublicKey()))
	}
}

// TestChatWithoutService starts without the account service, and again with it and once more without it.
func TestChatWithoutService(t *testing.T) {
	k := endToEnd(t, newest())
	service, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	dir := k.folder(t, "online-mode=true\n")
	for round, c := range []struct{ hidden, signed bool }{{true, false}, {false, true}, {true, true}} {
		service.Hide(c.hidden)
		r := k.start(t, dir, "GOPHER_SESSION_SERVICE="+service.URL())
		alice := r.join(client.Options{Name: "Alice", Account: service.Account("Alice")})
		bob := r.join(client.Options{Name: "Bob", Account: service.Account("Bob")})
		alice.must("speak", alice.Chat("hello"))
		bob.until("a message", func() bool {
			for _, m := range bob.Heard() {
				if m.From == "Alice" && m.Text == "hello" {
					if (m.Original != "") != c.signed {
						t.Errorf("start %d: signed as %q", round, m.Original)
					}
					return true
				}
			}
			return false
		})
		r.stop()
	}
}

// TestChatBehindProxy signs what one player says, but asks nobody for it, because a proxy may change or hold back messages.
func TestChatBehindProxy(t *testing.T) {
	k := endToEnd(t, newest())
	service, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	dir := k.folder(t, "")
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", "paper-global.yml"), []byte("_version: 32\nproxies:\n  bungee-cord:\n    enabled: true\n    online-mode: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, dir, "GOPHER_SESSION_SERVICE="+service.URL())
	join := func(name string) bot {
		account := service.Account(name)
		return r.join(client.Options{Name: name, Account: account, Forwarded: fmt.Sprintf("play.example.com\x00198.51.100.4\x00%x", account.ID)})
	}
	alice, bob := join("Alice"), join("Bob")
	if r.status().EnforcesSecureChat || alice.AllSigned() {
		t.Error("everybody has to sign")
	}
	alice.must("send a key", alice.Introduce())
	alice.must("speak", alice.Chat("hello"))
	bob.must("speak", bob.Chat("good evening"))
	gets := func(b bot, text, original string) {
		t.Helper()
		b.until(text, func() bool {
			for _, m := range b.Heard() {
				if m.Text == text && m.Original == original {
					return true
				}
			}
			return false
		})
	}
	gets(bob, "hello", "hello")
	gets(alice, "good evening", "")
	r.stop()
}

// TestOtherAccounts lets players come in whom Mojang does not know.
func TestOtherAccounts(t *testing.T) {
	service, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	at := service.URL()
	for name, c := range map[string]struct {
		args   []string
		signed bool
	}{
		"hosts": {[]string{"-Dminecraft.api.session.host=" + at, "-Dminecraft.api.services.host=" + at}, true},
		"agent": {[]string{"-javaagent:authlib-injector.jar=" + at}, false},
	} {
		t.Run(name, func(t *testing.T) {
			k := *endToEnd(t, newest())
			k.args = c.args
			r := k.start(t, k.folder(t, "online-mode=true\n"))
			alice, bob := r.join(client.Options{Name: "Alice", Account: service.Account("Alice")}), r.join(client.Options{Name: "Bob", Account: service.Account("Bob")})
			if alice.AllSigned() != c.signed {
				t.Errorf("chat has to be signed: %v", !c.signed)
			}
			alice.must("speak", alice.Chat("hello"))
			bob.until("a message", func() bool {
				for _, m := range bob.Heard() {
					if m.From == "Alice" && m.Text == "hello" {
						return (m.Original != "") == c.signed
					}
				}
				return false
			})
			r.stop()
		})
	}
}
