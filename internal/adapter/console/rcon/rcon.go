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
	maxClients   = 32
	loginTimeout = 10 * time.Second
	writeTimeout = 10 * time.Second
	refusalDelay = time.Second // slows down guessing
)

// Server runs the commands of clients that know the password.
type Server struct {
	Password string
	// Execute runs a command and returns what it printed. Connections call it at the same time.
	Execute func(ctx context.Context, command string) string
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
	for {
		conn, err := listener.Accept()
		if ctx.Err() != nil {
			if err == nil {
				_ = conn.Close()
			}
			return nil
		}
		if err != nil {
			return errors.Join(fmt.Errorf("rcon: %w", err), listener.Close())
		}
		select {
		case places <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		clients.Go(func() {
			defer func() { <-places }()
			s.serve(ctx, conn)
		})
	}
}

// serve ends without a word on any mistake, as there is nobody who would read it.
func (s *Server) serve(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if conn.SetReadDeadline(time.Now().Add(loginTimeout)) != nil {
		return
	}
	id, kind, password, err := read(conn)
	if err != nil || kind != kindLogin {
		return
	}
	if subtle.ConstantTimeCompare([]byte(password), []byte(s.Password)) != 1 {
		select {
		case <-time.After(refusalDelay):
		case <-ctx.Done():
		}
		_ = write(conn, refused, kindCommand, "")
		return
	}
	if write(conn, id, kindCommand, "") != nil || conn.SetReadDeadline(time.Time{}) != nil {
		return
	}
	for {
		id, kind, command, err := read(conn)
		if err != nil {
			return
		}
		output := fmt.Sprintf("Unknown request %x", kind)
		if kind == kindCommand {
			output = s.Execute(ctx, command)
		}
		for {
			part := cut(output)
			if write(conn, id, kindOutput, part) != nil {
				return
			}
			if output = output[len(part):]; output == "" {
				break
			}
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
