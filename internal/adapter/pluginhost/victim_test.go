package pluginhost

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

// victim is a core that gets killed. It brings the JVM into the given state first and prints its process id.
func victim(state string) {
	h := New(Options{
		Java: os.Getenv("BRIDGE_TEST_JAVA"), ClassPath: os.Getenv("BRIDGE_TEST_CLASSES"), Main: "gopher.peer.Peer",
		Output: io.Discard, Log: slog.New(slog.DiscardHandler),
	})
	h.Attach(Game{Core: &core{}, Loop: newQueue()})
	if err := h.Load(context.Background(), port.Boot{Dir: os.Getenv("BRIDGE_TEST_DIR"), Flags: []string{"-Xmx64m", "-XX:+UseSerialGC"}}); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	fmt.Println(h.current.Load().child.(*proc.Process).PID())
	if state != "idle" {
		h.Fire(&event.PlayerCommandPreprocess{Line: "hang " + state})
	}
	select {}
}

func TestJVMEndsWithTheCore(t *testing.T) {
	java, err := compilePeer()
	if err != nil {
		t.Fatal(err)
	}
	if java == "" {
		t.Skip("no JDK 25 found")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"idle", "spin", "sleep"} {
		r, w := io.Pipe()
		core, err := proc.Start(proc.Command{
			Path: exe,
			Env: append(os.Environ(), "BRIDGE_TEST_VICTIM="+state, "BRIDGE_TEST_JAVA="+java, "BRIDGE_TEST_CLASSES="+peerClasses,
				"BRIDGE_TEST_DIR="+t.TempDir()),
			Stdout: w,
		})
		if err != nil {
			t.Fatal(err)
		}
		line, err := bufio.NewReader(r).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		go io.Copy(io.Discard, r)
		pid, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			t.Fatal(line)
		}
		time.Sleep(200 * time.Millisecond)
		if !alive(pid) {
			t.Fatal("the JVM is not running")
		}
		start := time.Now()
		core.Kill()
		for alive(pid) {
			if time.Since(start) > 10*time.Second {
				t.Fatalf("%s: the JVM outlived the core", state)
			}
			time.Sleep(200 * time.Microsecond)
		}
		t.Logf("%-5s ended after %v", state, time.Since(start).Round(100*time.Microsecond))
		<-core.Done()
	}
}
