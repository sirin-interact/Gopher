package pluginhost

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/msg"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/proc"
	"github.com/sirin-interact/gopher/internal/platform/shm"
	"github.com/sirin-interact/gopher/roma/vm"
)

const (
	envRegion = "GOPHER_REGION" // file to map
	envDoor   = "GOPHER_DOOR"   // unix:<path> or tcp:<port>
	envToken  = "GOPHER_TOKEN"  // hex, sent first on every connection, followed by the channel number
	envWorlds = "GOPHER_WORLDS" // <descriptor>:<size>, empty when the host cannot read worlds by itself

	firstFile = 3 // what the first of Command.Files is in the child

	tokenSize = 16
	// maxSocketPath stays below sun_path, which has 104 to 108 bytes depending on the system.
	maxSocketPath = 90

	hostOOMScore = 500
)

type noTransport struct{}

func (noTransport) Begin() *msg.Writer { return &msg.Writer{} }

func (noTransport) Call(uint16) (*msg.Reader, error) { return nil, ErrLost }
func (noTransport) End(*msg.Reader) error            { return ErrLost }
func (noTransport) Note(uint16) error                { return ErrLost }

func (h *Host) start(ctx context.Context, b port.Boot) (s *session, err error) {
	ctx, cancel := context.WithTimeoutCause(ctx, h.o.StartTimeout, fmt.Errorf("no answer within %v", h.o.StartTimeout))
	defer cancel()

	dir, err := h.runDir(b)
	if err != nil {
		return nil, err
	}
	mem, err := shm.Create(dir, ring.Size)
	if err != nil {
		return nil, err
	}
	defer func() {
		if s == nil {
			err = errors.Join(err, mem.Close())
		}
	}()
	var token [tokenSize]byte
	var id [8]byte
	rand.Read(token[:])
	rand.Read(id[:])
	spin := newSpinner()
	region, err := ring.Format(mem.Bytes(), gen.Schema, binary.LittleEndian.Uint64(id[:]), spin.budget)
	if err != nil {
		return nil, err
	}
	l, address, err := listenDoor(dir)
	if err != nil {
		return nil, err
	}
	lobby := newLobby(l, token)
	defer func() {
		if s == nil {
			lobby.close()
		}
	}()

	environment, flags, err := surroundings(os.Environ(), dir)
	if err != nil {
		return nil, err
	}
	child, err := h.run(b, mem, append(flags, h.arguments(b)...), append(environment, envDoor+"="+address, envToken+"="+hex.EncodeToString(token[:])))
	if err != nil {
		return nil, err
	}
	c, _ := child.(*inside)
	if c != nil { // it connects when it gets its turn for the first time, which it gives back behind its greeting
		stop := context.AfterFunc(ctx, func() { child.Kill() })
		c.hand.Resume()
		stop()
	}
	doors, err := lobby.connect(ctx, child)
	if err != nil {
		return nil, errors.Join(err, child.Kill())
	}
	if err := child.Degraded(); err != nil {
		h.o.Log.Warn("the plugin host is less protected than usual", "error", err)
	}
	data := b.Data
	if data == nil {
		data = &registry.Data{}
	}
	table := msg.NewTable(data)
	table.Component = h.o.Component
	s = newSession(region, doors, table, h.game, h.o.Log)
	s.mem, s.child, s.lobby = mem, child, lobby
	if c != nil {
		s.main.hand = c.hand
		c.hand.SetWork(&vm.Work{Pending: s.loop.Pending, Signal: s.loop.Signal(), Serve: s.main.servePlugins})
	}
	s.run()
	s.tasks.Go(func() { h.farewell(s) })
	s.tasks.Go(func() { s.welcome(h.o.Packets) })
	if err := s.within(ctx, s.main.hello); err != nil {
		s.close()
		return nil, err
	}
	if err := mem.Unlink(); err != nil {
		h.o.Log.Warn("a file of the plugin host stays behind", "error", err)
	}
	return s, nil
}

// run starts the program of the host, which finds the memory that it shares with the core in its environment.
func (h *Host) run(b port.Boot, mem *shm.Region, args, env []string) (child, error) {
	files, worlds := mem.Files(), ""
	if h.o.Inside {
		if h.o.Worlds != nil {
			worlds = fmt.Sprintf("%d:%d", h.o.Worlds.Fd(), h.o.WorldsSize)
		}
		name := mem.Name()
		if len(files) > 0 {
			name = fmt.Sprintf("/proc/self/fd/%d", files[0].Fd())
		}
		return startInside(filepath.Dir(filepath.Dir(h.o.Java)), b.Dir, args, append(env, envRegion+"="+name, envWorlds+"="+worlds), h.o.Output)
	}
	if h.o.Worlds != nil {
		worlds = fmt.Sprintf("%d:%d", firstFile+len(files), h.o.WorldsSize)
		files = append(slices.Clip(files), h.o.Worlds)
	}
	return proc.Start(proc.Command{
		Path:     h.o.Java,
		Args:     args,
		Env:      append(env, envRegion+"="+mem.Name(), envWorlds+"="+worlds),
		Dir:      b.Dir,
		Stdout:   h.o.Output,
		Stderr:   h.o.Output,
		Files:    files,
		OOMScore: hostOOMScore,
	})
}

func (h *Host) arguments(b port.Boot) []string {
	// Profilers and some libraries load agents, and Java writes four lines of warnings about each. It comes first, so that operators may forbid it.
	args := append([]string{"-XX:+EnableDynamicAgentLoading"}, b.Flags...)
	args = append(args, "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8",
		// Inlined, the stack check would guard its caller too late. Tuning flags of operators can cause that.
		"-XX:CompileCommand=quiet", "-XX:CompileCommand=dontinline,gopher/gen/Stack.check")
	if needsBase64Workaround(javaVersion(h.o.Java)) {
		args = append(args, "-XX:-UseBASE64Intrinsics")
		h.o.Log.Warn("this Java has a security hole in its Base64 decoder (CVE-2026-114938), please update it", "java", h.o.Java)
	}
	return append(args, "-cp", h.o.ClassPath, h.o.Main)
}

// runDir makes a fresh directory and removes what earlier runs left behind.
func (h *Host) runDir(b port.Boot) (string, error) {
	root := h.o.RunDir
	if root == "" {
		root = filepath.Join(b.Dir, ".gopher", "run")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	old, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	for _, e := range old {
		// Windows refuses while the last run is still mapped. The next start tries again.
		_ = os.RemoveAll(filepath.Join(root, e.Name()))
	}
	return os.MkdirTemp(root, "")
}

type door struct {
	net.Listener
	dir string
}

func (d door) Close() error { return errors.Join(d.Listener.Close(), removeAll(d.dir)) }

func removeAll(dir string) error {
	if dir == "" {
		return nil
	}
	return os.RemoveAll(dir)
}

// listenDoor prefers a socket file. Its path must be short, so the temporary directory is the second choice and TCP the last.
func listenDoor(dir string) (net.Listener, string, error) {
	name := filepath.Join(dir, "door")
	if l, err := listenUnix(name); err == nil {
		return l, "unix:" + name, nil
	}
	if tmp, err := os.MkdirTemp("", "gopher-"); err == nil {
		name = filepath.Join(tmp, "door")
		if l, err := listenUnix(name); err == nil {
			return door{l, tmp}, "unix:" + name, nil
		}
		_ = os.Remove(tmp)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, "", fmt.Errorf("doorbell: %w", err)
	}
	return l, "tcp:" + strconv.Itoa(l.Addr().(*net.TCPAddr).Port), nil
}

func listenUnix(name string) (net.Listener, error) {
	if len(name) > maxSocketPath {
		return nil, fmt.Errorf("socket path of %d bytes is too long", len(name))
	}
	return net.Listen("unix", name)
}

type greeted struct {
	channel byte
	conn    net.Conn
}

// lobby accepts the connections of the host. Anybody on this machine may be able to connect, so each has to show the token.
type lobby struct {
	listener net.Listener
	ready    chan greeted
	done     chan struct{}
	once     sync.Once
}

func newLobby(l net.Listener, token [tokenSize]byte) *lobby {
	b := &lobby{listener: l, ready: make(chan greeted), done: make(chan struct{})}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go b.admit(c, token)
		}
	}()
	return b
}

func (b *lobby) admit(c net.Conn, token [tokenSize]byte) {
	channel, err := greet(c, token)
	if err != nil {
		c.Close()
		return
	}
	select {
	case b.ready <- greeted{channel, c}:
	case <-b.done:
		c.Close()
	}
}

func (b *lobby) close() {
	b.once.Do(func() {
		close(b.done)
		b.listener.Close()
	})
}

// connect waits for the channels that every host needs.
func (b *lobby) connect(ctx context.Context, child child) (doors [ring.Channels]net.Conn, err error) {
	defer func() {
		if err != nil {
			for _, c := range doors {
				if c != nil {
					c.Close()
				}
			}
		}
	}()
	var ended <-chan struct{}
	if child != nil {
		ended = child.Done()
	}
	for missing := ring.PacketChannel; missing > 0; {
		select {
		case g := <-b.ready:
			if g.channel >= ring.PacketChannel || doors[g.channel] != nil {
				g.conn.Close()
				continue
			}
			doors[g.channel] = g.conn
			missing--
		case <-ended:
			return doors, fmt.Errorf("the plugin host ended early: %s", child.Exit())
		case <-ctx.Done():
			return doors, context.Cause(ctx)
		}
	}
	return doors, nil
}

func greet(c net.Conn, token [tokenSize]byte) (byte, error) {
	var hello [tokenSize + 1]byte
	if err := c.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return 0, err
	}
	if _, err := io.ReadFull(c, hello[:]); err != nil {
		return 0, err
	}
	channel := hello[tokenSize]
	if subtle.ConstantTimeCompare(hello[:tokenSize], token[:]) != 1 || channel >= ring.Channels {
		return 0, errors.New("wrong greeting")
	}
	return channel, c.SetReadDeadline(time.Time{})
}
