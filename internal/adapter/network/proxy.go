package network

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const (
	proxyHeaderWait = 5 * time.Second
	proxyTextSize   = 107
	proxyStart      = 12 // bytes that tell the two forms apart
)

var (
	proxySignature = []byte("\r\n\r\n\x00\r\nQUIT\n")

	errProxyHeader = errors.New("network: no valid PROXY header")
)

// origin returns the address of the client, which a proxy may know better than the socket.
func (n *Network) origin(conn *net.TCPConn) (netip.AddrPort, error) {
	remote := conn.RemoteAddr().(*net.TCPAddr).AddrPort()
	if n.ProxyProtocol {
		if err := conn.SetReadDeadline(time.Now().Add(proxyHeaderWait)); err != nil {
			return remote, fmt.Errorf("network: %w", err)
		}
		source, err := readProxyHeader(conn)
		if err != nil {
			return remote, err
		}
		if source.IsValid() {
			remote = source
		}
	}
	return netip.AddrPortFrom(remote.Addr().Unmap(), remote.Port()), nil
}

// readProxyHeader reads exactly the header. The result is not valid when the proxy speaks for itself.
func readProxyHeader(r io.Reader) (netip.AddrPort, error) {
	b := make([]byte, proxyStart, proxyTextSize)
	if _, err := io.ReadFull(r, b); err != nil {
		return netip.AddrPort{}, fmt.Errorf("network: PROXY header: %w", err)
	}
	if bytes.Equal(b, proxySignature) {
		return readBinaryHeader(r)
	}
	if !bytes.HasPrefix(b, []byte("PROXY ")) {
		return netip.AddrPort{}, errProxyHeader
	}
	for b[len(b)-1] != '\n' {
		if len(b) == proxyTextSize {
			return netip.AddrPort{}, errProxyHeader
		}
		b = b[:len(b)+1]
		if _, err := io.ReadFull(r, b[len(b)-1:]); err != nil {
			return netip.AddrPort{}, fmt.Errorf("network: PROXY header: %w", err)
		}
	}
	line, ended := strings.CutSuffix(string(b), "\r\n")
	fields := strings.Split(line, " ")
	if ended && fields[1] == "UNKNOWN" {
		return netip.AddrPort{}, nil
	}
	if !ended || len(fields) != 6 || fields[1] != "TCP4" && fields[1] != "TCP6" {
		return netip.AddrPort{}, errProxyHeader
	}
	addr, err := netip.ParseAddr(fields[2])
	if err != nil || addr.Is4() != (fields[1] == "TCP4") || addr.Zone() != "" {
		return netip.AddrPort{}, errProxyHeader
	}
	port, err := strconv.ParseUint(fields[4], 10, 16)
	if err != nil {
		return netip.AddrPort{}, errProxyHeader
	}
	return netip.AddrPortFrom(addr, uint16(port)), nil
}

const (
	proxyVersion = 0x20
	proxyLocal   = proxyVersion | 0
	proxyRemote  = proxyVersion | 1
	proxyTCP4    = 0x11
	proxyTCP6    = 0x21
)

func readBinaryHeader(r io.Reader) (source netip.AddrPort, err error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return source, fmt.Errorf("network: PROXY header: %w", err)
	}
	body := make([]byte, binary.BigEndian.Uint16(head[2:]))
	if _, err := io.ReadFull(r, body); err != nil {
		return source, fmt.Errorf("network: PROXY header: %w", err)
	}
	if head[0] == proxyLocal {
		return source, nil
	}
	if head[0] != proxyRemote {
		return source, errProxyHeader
	}
	size := 0
	switch head[1] {
	case proxyTCP4:
		size = 4
	case proxyTCP6:
		size = 16
	default:
		return source, nil
	}
	if len(body) < 2*size+4 {
		return source, errProxyHeader
	}
	addr, _ := netip.AddrFromSlice(body[:size])
	return netip.AddrPortFrom(addr, binary.BigEndian.Uint16(body[2*size:])), nil
}
