package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// order returns the last letters of the markers in the order in which a client got them, whatever packets they are in.
func (t *trace) order(what string) string {
	marker := regexp.MustCompile("lurk-" + what + "-([A-Z])")
	t.mu.Lock()
	defer t.mu.Unlock()
	var b strings.Builder
	for _, p := range t.packets {
		if m := marker.FindSubmatch(p.body); m != nil {
			b.Write(m[1])
		}
	}
	return b.String()
}

func (e *insider) saw(what string) string {
	var b strings.Builder
	for _, m := range regexp.MustCompile("Saw lurk-"+what+"-([A-Z])").FindAllStringSubmatch(e.output(), -1) {
		b.WriteString(m[1])
	}
	return b.String()
}

func (e *insider) lurks(c *trace, name, what, sees, gets string) {
	e.Helper()
	e.command("lurk " + what + " " + name)
	e.says("Lurks " + what)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && (e.saw(what) != sees || c.order(what) != gets); {
		time.Sleep(20 * time.Millisecond)
	}
	if seen, got := e.saw(what), c.order(what); seen != sees || got != gets {
		e.Errorf("%s: the plugin saw %q and %s got %q, want %q and %q", what, seen, name, got, sees, gets)
	}
}

func (t *trace) numbers() (all []int) {
	marker := regexp.MustCompile("lurk-storm-([0-9]+)")
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.packets {
		if m := marker.FindSubmatch(p.body); m != nil {
			n, _ := strconv.Atoi(string(m[1]))
			all = append(all, n)
		}
	}
	return all
}

func upTo(n int) []int {
	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	return all
}

// Every player has a handler that takes no packets, so the server could believe that nobody looks.
func TestLurkers(t *testing.T) {
	k := *endToEnd(t, newest())
	k.args = hostOptions
	dir := k.pluginFolder(t, "difficulty=peaceful\n", testPlugin(t, "lurker"))
	e := &insider{running: k.start(t, dir)}
	e.hasSaid("Prepared server internals for plugins")
	e.begin()
	e.lurks(e.toBob, "Bob", "quiet", "", "ABCDEF")
	for _, what := range []string{"late", "reach", "field"} {
		who, to := e.enter("Carl")
		want := "AB"
		if what == "late" {
			want = "ABC"
		}
		e.lurks(to, "Carl", what, want, want)
		who.Close()
		e.says("Carl left the game")
	}
	e.command("lurk cut Alice")
	e.says("Lurks cut")
	e.alice.must("chat", e.alice.Chat("lurk-cut-A"))
	time.Sleep(time.Second)
	if got := e.toBob.order("cut"); got != "" {
		t.Errorf("chat without the handler of the game reached Bob: %q", got)
	}
	e.stop()
}

func TestProtocolLurkers(t *testing.T) {
	k, jars := insiderFolder(t, newest())
	dir := k.pluginFolder(t, "difficulty=peaceful\n", append(jars("protocollib"), testPlugin(t, "lurker"))...)
	e := &insider{running: k.start(t, dir)}
	e.hasSaid("Prepared server internals for plugins")
	e.begin()
	e.lurks(e.toBob, "Bob", "inner", "AB", "AB")
	e.lurks(e.toBob, "Bob", "answer", "BAD", "ABCDE")
	e.lurks(e.toBob, "Bob", "reply", "BAD", "ABCDE")
	e.lurks(e.toBob, "Bob", "async", "ABC", "ABC")
	e.command("lurk storm Bob")
	e.says("Sent 1260")
	if !strings.Contains(e.output(), "missed chats [] and titles []") {
		t.Error("somebody missed what he wanted to see")
	}
	if got := e.toBob.numbers(); !slices.Equal(got, upTo(1260)) {
		t.Errorf("Bob got %v", got)
	}
	e.stop()
	e.checkPacketPaths("Lurker")
}
