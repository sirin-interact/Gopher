package network

import (
	"bytes"
	"context"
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

// origin returns the address of the client, which a proxy may know better than the socket, and that of such a proxy.
func (n *Network) origin(ctx context.Context, conn Socket) (remote, balancer netip.AddrPort, err error) {
	remote = netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), 0) // of a unix socket
	if tcp, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		remote = unmapped(tcp.AddrPort())
		balancer = remote
	}
	if !n.ProxyProtocol {
		return remote, netip.AddrPort{}, nil
	}
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	if err := conn.SetReadDeadline(time.Now().Add(proxyHeaderWait)); err != nil {
		return remote, balancer, fmt.Errorf("network: %w", err)
	}
	source, err := readProxyHeader(conn)
	if err != nil {
		return remote, balancer, err
	}
	if source.IsValid() {
		remote = unmapped(source)
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return remote, balancer, fmt.Errorf("network: %w", err)
	}
	return remote, balancer, nil
}

func unmapped(a netip.AddrPort) netip.AddrPort { return netip.AddrPortFrom(a.Addr().Unmap(), a.Port()) }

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
	proxyPorts   = 4
)

func readBinaryHeader(r io.Reader) (source netip.AddrPort, err error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return source, fmt.Errorf("network: PROXY header: %w", err)
	}
	left, size := int(binary.BigEndian.Uint16(head[2:])), 0
	switch {
	case head[0] == proxyLocal:
	case head[0] != proxyRemote:
		return source, errProxyHeader
	case head[1] == proxyTCP4:
		size = net.IPv4len
	case head[1] == proxyTCP6:
		size = net.IPv6len
	}
	var space [2*net.IPv6len + proxyPorts]byte
	if size > 0 {
		body := space[:2*size+proxyPorts]
		if left < len(body) {
			return source, errProxyHeader
		}
		if _, err := io.ReadFull(r, body); err != nil {
			return source, fmt.Errorf("network: PROXY header: %w", err)
		}
		left -= len(body)
		addr, _ := netip.AddrFromSlice(body[:size])
		source = netip.AddrPortFrom(addr, binary.BigEndian.Uint16(body[2*size:]))
	}
	if _, err := io.CopyN(io.Discard, r, int64(left)); err != nil {
		return netip.AddrPort{}, fmt.Errorf("network: PROXY header: %w", err)
	}
	return source, nil
}
