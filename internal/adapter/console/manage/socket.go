package manage

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The parts of a WebSocket, see RFC 6455.
const (
	frameMore   = 0
	frameText   = 1
	frameBinary = 2
	frameClose  = 8
	framePing   = 9
	framePong   = 10

	finalFrame  = 0x80
	maskedFrame = 0x80
	shortFrame  = 125
	size16      = 126
	size64      = 127

	closeNormal   = 1000
	closeProtocol = 1002
	closeKind     = 1003
	closeText     = 1007
	closeLarge    = 1009

	keySuffix = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

	maxMessage   = 4 << 20 // lists of players can be long
	writeTimeout = 10 * time.Second
	endTimeout   = time.Second
	pingEvery    = 20 * time.Second
	silence      = 60 * time.Second // after which a client is gone
)

var errClosed = errors.New("the client has closed the connection")

// violation ends a connection with a code that tells the client what it did wrong.
type violation struct {
	code uint16
	what string
}

func (v *violation) Error() string { return v.what }

// socket is a WebSocket after its handshake. One goroutine reads, any may write.
type socket struct {
	conn net.Conn
	in   *bufio.Reader

	mu     sync.Mutex
	closed bool // a close frame has gone out
}

func listed(header http.Header, name, token string) bool {
	for _, line := range header.Values(name) {
		for word := range strings.SplitSeq(line, ",") {
			if strings.EqualFold(strings.TrimSpace(word), token) {
				return true
			}
		}
	}
	return false
}

// upgrade answers the handshake. protocol is the one that the client offered, or empty.
func upgrade(w http.ResponseWriter, r *http.Request, protocol string) (*socket, error) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if raw, err := base64.StdEncoding.DecodeString(key); r.Method != http.MethodGet || !listed(r.Header, "Connection", "upgrade") ||
		!listed(r.Header, "Upgrade", "websocket") || err != nil || len(raw) != 16 {
		http.Error(w, "this is the port of the Minecraft server management protocol, which needs a WebSocket", http.StatusBadRequest)
		return nil, errors.New("it does not ask for a WebSocket")
	}
	if r.Header.Get("Sec-WebSocket-Version") != "13" {
		w.Header().Set("Sec-WebSocket-Version", "13")
		http.Error(w, "unknown version of WebSocket", http.StatusUpgradeRequired)
		return nil, errors.New("it wants another version of WebSocket")
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no WebSocket here", http.StatusInternalServerError)
		return nil, errors.New("the connection cannot become a WebSocket")
	}
	conn, buffer, err := hijacker.Hijack()
	if err != nil {
		return nil, err
	}
	digest := sha1.Sum([]byte(key + keySuffix))
	answer := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(digest[:]) + "\r\n"
	if protocol != "" {
		answer += "Sec-WebSocket-Protocol: " + protocol + "\r\n"
	}
	err = conn.SetDeadline(time.Now().Add(writeTimeout))
	if err == nil {
		_, err = conn.Write([]byte(answer + "\r\n"))
	}
	if err == nil {
		err = conn.SetDeadline(time.Time{})
	}
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return &socket{conn: conn, in: buffer.Reader}, nil
}

// next returns the next message of the client. It answers pings meanwhile.
func (s *socket) next() ([]byte, error) {
	var message []byte
	begun := false
	for {
		if err := s.conn.SetReadDeadline(time.Now().Add(silence)); err != nil {
			return nil, err
		}
		var head [2]byte
		if _, err := io.ReadFull(s.in, head[:]); err != nil {
			return nil, err
		}
		final, kind, size := head[0]&finalFrame != 0, head[0]&0x0F, uint64(head[1]&^maskedFrame)
		control := kind >= frameClose
		switch {
		case head[0]&0x70 != 0:
			return nil, &violation{closeProtocol, "a frame has unknown flags"}
		case head[1]&maskedFrame == 0:
			return nil, &violation{closeProtocol, "a frame has no mask"}
		case control && (!final || size > shortFrame):
			return nil, &violation{closeProtocol, "a control frame is too long"}
		case size == size16:
			var b [2]byte
			if _, err := io.ReadFull(s.in, b[:]); err != nil {
				return nil, err
			}
			size = uint64(binary.BigEndian.Uint16(b[:]))
		case size == size64:
			var b [8]byte
			if _, err := io.ReadFull(s.in, b[:]); err != nil {
				return nil, err
			}
			size = binary.BigEndian.Uint64(b[:])
		}
		if size > maxMessage || uint64(len(message))+size > maxMessage {
			return nil, &violation{closeLarge, "a message is too long"}
		}
		var mask [4]byte
		if _, err := io.ReadFull(s.in, mask[:]); err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(s.in, int64(size)))
		if err == nil && uint64(len(body)) < size {
			err = io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}
		for i := range body {
			body[i] ^= mask[i&3]
		}
		switch kind {
		case frameClose:
			_ = s.write(frameClose, body[:min(len(body), 2)])
			return nil, errClosed
		case framePing:
			if err := s.write(framePong, body); err != nil {
				return nil, err
			}
			continue
		case framePong:
			continue
		case frameText, frameMore:
			if begun != (kind == frameMore) {
				return nil, &violation{closeProtocol, "the parts of messages are mixed up"}
			}
		case frameBinary:
			return nil, &violation{closeKind, "a message is no text"}
		default:
			return nil, &violation{closeProtocol, fmt.Sprintf("a frame has the unknown kind %d", kind)}
		}
		begun, message = true, append(message, body...)
		if final {
			if !utf8.Valid(message) {
				return nil, &violation{closeText, "a message is not UTF-8"}
			}
			return message, nil
		}
	}
}

func (s *socket) write(kind byte, body []byte) error { return s.send(kind, body, writeTimeout) }

func (s *socket) send(kind byte, body []byte, limit time.Duration) error {
	frame := make([]byte, 0, len(body)+10)
	switch frame = append(frame, finalFrame|kind); {
	case len(body) <= shortFrame:
		frame = append(frame, byte(len(body)))
	case len(body) <= 0xFFFF:
		frame = binary.BigEndian.AppendUint16(append(frame, size16), uint16(len(body)))
	default:
		frame = binary.BigEndian.AppendUint64(append(frame, size64), uint64(len(body)))
	}
	frame = append(frame, body...)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errClosed
	}
	s.closed = kind == frameClose
	if err := s.conn.SetWriteDeadline(time.Now().Add(limit)); err != nil {
		return err
	}
	_, err := s.conn.Write(frame)
	return err
}

// end tells the client why and closes the connection.
func (s *socket) end(why error) {
	code := uint16(closeNormal)
	var v *violation
	if errors.As(why, &v) {
		code = v.code
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(endTimeout)) // for somebody who is still writing
	_ = s.send(frameClose, binary.BigEndian.AppendUint16(nil, code), endTimeout)
	_ = s.conn.Close()
}
