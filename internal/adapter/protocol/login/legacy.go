package login

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/app/port"
)

const (
	legacyKind   = 0xFE
	legacyMarker = 0xFA // starts the plugin message that 1.6 clients append
	legacyHeader = 3 + 2 + 2*len("MC|PingHost") + 2
	legacyBuffer = 512
	legacyNumber = 127
)

type verdict uint8

const (
	undecided verdict = iota
	modern
	legacy
)

// classify tells a ping of a client before 1.7 from a modern frame, whose length may start with the same bytes.
func classify(b []byte) verdict {
	switch {
	case len(b) == 0:
		return undecided
	case b[0] != legacyKind, len(b) > 1 && b[1] != 1, len(b) > 2 && b[2] != legacyMarker:
		return modern
	case len(b) == legacyBuffer:
		return legacy
	case len(b) < legacyHeader, len(b) < legacyHeader+int(binary.BigEndian.Uint16(b[legacyHeader-2:])):
		return undecided
	}
	return legacy
}

// legacyPing reports whether the connection was such a ping. Otherwise the bytes it read go to the frame reader.
func (s *Server) legacyPing(ctx context.Context, c *stream, remote netip.AddrPort, door port.Door) (bool, error) {
	overall := time.Now().Add(s.loginTimeout)
	b := make([]byte, 0, legacyBuffer)
	for classify(b) == undecided {
		first := len(b) == 0
		n, err := c.raw.Read(b[len(b):cap(b)])
		b = b[:len(b)+n]
		if n == 0 && err != nil {
			if !first && errors.Is(err, os.ErrDeadlineExceeded) {
				break
			}
			return false, fmt.Errorf("login: handshake: %w", err)
		}
		if first && classify(b) == undecided {
			if err := c.raw.SetReadDeadline(time.Now().Add(s.legacyWait)); err != nil {
				return false, fmt.Errorf("login: handshake: %w", err)
			}
		}
	}
	if classify(b) == modern {
		c.ahead = b
		if err := c.raw.SetReadDeadline(overall); err != nil {
			return false, fmt.Errorf("login: handshake: %w", err)
		}
		return false, nil
	}
	reply := door.Status(ctx, legacyQuery(b, remote))
	if reply.Hidden {
		return true, nil
	}
	err := c.raw.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err == nil {
		_, err = c.raw.Write(s.legacyReply(reply, len(b) > 1))
	}
	if err != nil {
		err = fmt.Errorf("login: legacy ping: %w", err)
	}
	return true, err
}

func legacyQuery(b []byte, remote netip.AddrPort) port.StatusQuery {
	q := port.StatusQuery{Legacy: true, Remote: remote}
	if len(b) < legacyHeader+3 {
		return q
	}
	q.Protocol = int32(b[legacyHeader])
	b = b[legacyHeader+1:]
	n := 2 * int(binary.BigEndian.Uint16(b))
	if b = b[2:]; len(b) != n+4 {
		return q
	}
	units := make([]uint16, n/2)
	for i := range units {
		units[i] = binary.BigEndian.Uint16(b[2*i:])
	}
	q.Host = net.JoinHostPort(string(utf16.Decode(units)), strconv.Itoa(int(binary.BigEndian.Uint32(b[n:]))))
	return q
}

func (s *Server) legacyReply(reply port.StatusReply, numbered bool) []byte {
	version := reply.VersionName
	if version == "" {
		version = s.Data.Version.Name
	}
	motd, online, most := plain(reply.MOTD.Value), strconv.Itoa(reply.Online), strconv.Itoa(reply.Max)
	var line string
	if numbered {
		line = strings.Join([]string{"\u00a71", strconv.Itoa(legacyNumber), version, motd, online, most}, "\x00")
	} else {
		line = strings.ReplaceAll(motd, "\u00a7", "") + "\u00a7" + online + "\u00a7" + most
	}
	units := utf16.Encode([]rune(line))
	b := binary.BigEndian.AppendUint16([]byte{0xFF}, uint16(len(units)))
	for _, u := range units {
		b = binary.BigEndian.AppendUint16(b, u)
	}
	return b
}
