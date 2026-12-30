// Package rcon is the console for programs on the network, as enable-rcon in server.properties turns it on.
package rcon

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	kindOutput  = 0
	kindCommand = 2 // also the answer to a login
	kindLogin   = 3
	refused     = -1

	overhead     = 10 // id, kind and two zero bytes
	maxCommand   = 1446
	maxOutput    = 4096
	maxClients   = 64
	maxGuests    = 8 // connections of one network that have not logged in
	loginTimeout = 10 * time.Second
	writeTimeout = 10 * time.Second
	refusalDelay = time.Second // slows down guessing
	acceptDelay  = time.Second
)

// Server runs the commands of clients that know the password.
type Server struct {
	Password string
	// Execute runs a command and returns what it printed. Connections call it at the same time.
	Execute func(ctx context.Context, command string) string
	// Warnf gets a line about every wrong password; may be nil.
	Warnf func(format string, args ...any)
}

func (s *Server) warnf(format string, args ...any) {
	if s.Warnf != nil {
		s.Warnf(format, args...)
	}
}

// door counts the connections that have not logged in, so that one stranger can neither take all places nor guess quickly.
type door struct {
	mu     sync.Mutex
	guests map[netip.Prefix]int
}

// network is what one person usually has: an IPv4 address or an IPv6 network.
func network(address netip.Addr) netip.Prefix {
	address = address.Unmap().WithZone("")
	prefix, _ := address.Prefix(min(address.BitLen(), 64))
	return prefix
}

func (d *door) enter(address netip.Addr) bool {
	from := network(address)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.guests[from] >= maxGuests {
		return false
	}
	d.guests[from]++
	return true
}

func (d *door) leave(address netip.Addr) {
	from := network(address)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.guests[from]--; d.guests[from] == 0 {
		delete(d.guests, from)
	}
}

func addressOf(conn net.Conn) netip.Addr {
	if tcp, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		return tcp.AddrPort().Addr()
	}
	return netip.Addr{}
}

// Serve accepts connections until ctx ends. It closes the listener.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	if s.Password == "" {
		return errors.Join(errors.New("rcon: rcon.password is empty"), listener.Close())
	}
	ctx, cancel := context.WithCancel(ctx)
	var clients sync.WaitGroup
	defer clients.Wait()
	defer cancel()
	defer context.AfterFunc(ctx, func() { _ = listener.Close() })()
	places := make(chan struct{}, maxClients)
	d := &door{guests: map[netip.Prefix]int{}}
	trouble := false
	for {
		conn, err := listener.Accept()
		if ctx.Err() != nil {
			if err == nil {
				_ = conn.Close()
			}
			return nil
		}
		if errors.Is(err, net.ErrClosed) {
			return fmt.Errorf("rcon: %w", err)
		}
		if err != nil { // such as too many open files
			if !trouble {
				s.warnf("RCON cannot take connections at the moment: %v", err)
			}
			trouble = true
			select {
			case <-time.After(acceptDelay):
			case <-ctx.Done():
			}
			continue
		}
		trouble = false
		address := addressOf(conn)
		if !d.enter(address) {
			_ = conn.Close()
			continue
		}
		select {
		case places <- struct{}{}:
		default:
			d.leave(address)
			_ = conn.Close()
			continue
		}
		clients.Go(func() {
			defer func() { <-places }()
			s.serve(ctx, conn, sync.OnceFunc(func() { d.leave(address) }))
		})
	}
}

// serve ends without a word on a broken packet, as there is nobody who would read it. It calls loggedIn at the first login or at its end.
func (s *Server) serve(ctx context.Context, conn net.Conn, loggedIn func()) {
	defer conn.Close()
	defer loggedIn()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if conn.SetReadDeadline(time.Now().Add(loginTimeout)) != nil {
		return
	}
	for known := false; ; {
		id, kind, body, err := read(conn)
		if err != nil {
			return
		}
		switch {
		case kind == kindLogin:
			if known = subtle.ConstantTimeCompare([]byte(body), []byte(s.Password)) == 1; known {
				loggedIn()
				err = errors.Join(write(conn, id, kindCommand, ""), conn.SetReadDeadline(time.Time{}))
			} else {
				err = errors.Join(s.refuse(ctx, conn), conn.SetReadDeadline(time.Now().Add(loginTimeout)))
			}
		case kind != kindCommand:
			err = answer(conn, id, fmt.Sprintf("Unknown request %x", uint32(kind)))
		case !known:
			err = write(conn, refused, kindCommand, "")
		default:
			err = answer(conn, id, s.Execute(ctx, strings.ToValidUTF8(body, "\ufffd")))
		}
		if err != nil {
			return
		}
	}
}

func (s *Server) refuse(ctx context.Context, conn net.Conn) error {
	s.warnf("RCON: wrong password from %s", conn.RemoteAddr())
	select {
	case <-time.After(refusalDelay):
	case <-ctx.Done():
	}
	return write(conn, refused, kindCommand, "")
}

func answer(conn net.Conn, id int32, output string) error {
	for {
		part := cut(output)
		if err := write(conn, id, kindOutput, part); err != nil {
			return err
		}
		if output = output[len(part):]; output == "" {
			return nil
		}
	}
}

func cut(output string) string {
	if len(output) <= maxOutput {
		return output
	}
	end := maxOutput
	for end > maxOutput-utf8.UTFMax && !utf8.RuneStart(output[end]) {
		end--
	}
	return output[:end]
}

func read(r io.Reader) (id, kind int32, body string, err error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, 0, "", err
	}
	size := binary.LittleEndian.Uint32(header[:])
	if size < overhead || size > overhead+maxCommand {
		return 0, 0, "", fmt.Errorf("rcon: packet of %d bytes", size)
	}
	packet := make([]byte, size)
	if _, err := io.ReadFull(r, packet); err != nil {
		return 0, 0, "", err
	}
	body, _, _ = strings.Cut(string(packet[8:]), "\x00")
	return int32(binary.LittleEndian.Uint32(packet)), int32(binary.LittleEndian.Uint32(packet[4:])), body, nil
}

func write(conn net.Conn, id, kind int32, body string) error {
	packet := make([]byte, 0, 4+overhead+len(body))
	packet = binary.LittleEndian.AppendUint32(packet, uint32(overhead+len(body)))
	packet = binary.LittleEndian.AppendUint32(packet, uint32(id))
	packet = binary.LittleEndian.AppendUint32(packet, uint32(kind))
	packet = append(append(packet, body...), 0, 0)
	if err := conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return err
	}
	_, err := conn.Write(packet)
	return err
}
