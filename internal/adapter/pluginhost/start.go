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
	"strconv"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/msg"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/proc"
	"github.com/sirin-interact/gopher/internal/platform/shm"
)

const (
	envRegion = "GOPHER_REGION" // file to map
	envDoor   = "GOPHER_DOOR"   // unix:<path> or tcp:<port>
	envToken  = "GOPHER_TOKEN"  // hex, sent first on every connection, followed by the channel number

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
	defer l.Close()

	child, err := proc.Start(proc.Command{
		Path:     h.o.Java,
		Args:     h.arguments(b),
		Env:      append(os.Environ(), envRegion+"="+mem.Name(), envDoor+"="+address, envToken+"="+hex.EncodeToString(token[:])),
		Dir:      b.Dir,
		Stdout:   h.o.Output,
		Stderr:   h.o.Output,
		Files:    mem.Files(),
		OOMScore: hostOOMScore,
	})
	if err != nil {
		return nil, err
	}
	if err := child.Degraded(); err != nil {
		h.o.Log.Warn("the plugin host is less protected than usual", "error", err)
	}
	doors, err := connect(ctx, l, token, child)
	if err != nil {
		return nil, errors.Join(err, child.Kill())
	}
	data := b.Data
	if data == nil {
		data = &registry.Data{}
	}
	table := msg.NewTable(data)
	table.Component = h.o.Component
	s = newSession(region, doors, table, h.game, h.o.Log)
	s.mem, s.child = mem, child
	s.run()
	if err := s.within(ctx, s.main.hello); err != nil {
		s.close()
		return nil, err
	}
	if err := mem.Unlink(); err != nil {
		h.o.Log.Warn("a file of the plugin host stays behind", "error", err)
	}
	return s, nil
}

func (h *Host) arguments(b port.Boot) []string {
	args := append([]string{}, b.Flags...)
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

// connect accepts one connection per channel. Anybody on this machine may be able to connect, so each has to show the token.
func connect(ctx context.Context, l net.Listener, token [tokenSize]byte, child *proc.Process) (doors [ring.Channels]net.Conn, err error) {
	ready := make(chan greeted)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				channel, err := greet(c, token)
				if err != nil {
					c.Close()
					return
				}
				select {
				case ready <- greeted{channel, c}:
				case <-done:
					c.Close()
				}
			}()
		}
	}()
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
	for missing := len(doors); missing > 0; {
		select {
		case g := <-ready:
			if doors[g.channel] != nil {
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
