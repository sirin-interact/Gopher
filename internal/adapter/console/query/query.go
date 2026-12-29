// Package query answers server lists and monitoring programs over UDP in the protocol of GameSpy 4, as enable-query in server.properties turns it on.
package query

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/maphash"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
)

const (
	kindStatus    = 0
	kindChallenge = 9

	header     = 7 // two fixed bytes, the kind and the number of the conversation
	shortQuery = header + 4
	fullQuery  = shortQuery + 4

	maxRequest = 64
	maxAnswer  = 8 << 10 // a larger one would leave in many pieces
	maxText    = 1 << 10
	patience   = 100 // failures in a row before the next one costs time
	waiting    = 64  // requests, further ones are dropped as UDP may do

	tokenLife = 30 * time.Second
	minute    = time.Minute
	most      = 240  // requests of one network in a minute
	networks  = 4096 // that are counted, everybody else shares the rest of a minute
)

// Server answers whoever proves to be at the address that the requests come from, so that nobody can send its answers to others.
type Server struct {
	// Answer is called by one goroutine at a time. It may take a while. Nobody gets an answer when it says no.
	Answer func(ctx context.Context, from netip.AddrPort, full bool) (port.Census, bool)

	secret maphash.Seed
	now    func() time.Duration // since any moment
	counts map[netip.Prefix]int
	since  time.Duration
}

type request struct {
	from   netip.AddrPort
	number [4]byte
	full   bool
}

// Serve answers until ctx ends. It closes conn.
func (s *Server) Serve(ctx context.Context, conn *net.UDPConn) error {
	defer conn.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	s.begin()
	asked, done := make(chan request, waiting), make(chan struct{})
	defer func() { <-done }()
	defer close(asked)
	go func() {
		defer close(done)
		s.answer(ctx, conn, asked)
	}()
	packet := make([]byte, maxRequest)
	for failed := 0; ; {
		n, from, err := conn.ReadFromUDPAddrPort(packet)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, net.ErrClosed) {
			return fmt.Errorf("query: %w", err)
		}
		if err != nil { // such as a request that is too long, or somebody who was gone before the last answer
			if failed++; failed > patience {
				time.Sleep(time.Millisecond)
			}
			continue
		}
		failed = 0
		reply, r := s.read(packet[:n], from)
		if reply != nil {
			_, _ = conn.WriteToUDPAddrPort(reply, from)
		}
		if r != nil {
			select {
			case asked <- *r:
			default:
			}
		}
	}
}

func (s *Server) begin() {
	s.secret, s.counts = maphash.MakeSeed(), map[netip.Prefix]int{}
	if s.now == nil {
		start := time.Now()
		s.now = func() time.Duration { return time.Since(start) }
	}
	s.since = s.now()
}

func (s *Server) answer(ctx context.Context, conn *net.UDPConn, asked <-chan request) {
	for r := range asked {
		if ctx.Err() != nil {
			continue
		}
		if a, ok := s.Answer(ctx, netip.AddrPortFrom(r.from.Addr().Unmap().WithZone(""), r.from.Port()), r.full); ok {
			_, _ = conn.WriteToUDPAddrPort(encode(&a, r), r.from)
		}
	}
}

// read returns the reply to a first request, or a request that deserves an answer, or neither.
func (s *Server) read(packet []byte, from netip.AddrPort) ([]byte, *request) {
	if len(packet) < header || packet[0] != 0xFE || packet[1] != 0xFD || !s.welcome(from.Addr()) {
		return nil, nil
	}
	number := [4]byte(packet[3:])
	switch packet[2] {
	case kindChallenge:
		reply := append([]byte{kindChallenge}, number[:]...)
		return append(strconv.AppendUint(reply, uint64(s.token(from, 0)), 10), 0), nil
	case kindStatus:
		if len(packet) < shortQuery {
			return nil, nil
		}
		if token := binary.BigEndian.Uint32(packet[header:]); token == s.token(from, 0) || token == s.token(from, 1) {
			return nil, &request{from, number, len(packet) >= fullQuery}
		}
	}
	return nil, nil
}

// token is the proof of an address. Nothing has to be remembered for it. It stays valid through the next period.
func (s *Server) token(from netip.AddrPort, ago int64) uint32 {
	period := int64(s.now()/tokenLife) - ago
	return uint32(maphash.Comparable(s.secret, struct {
		from   netip.AddrPort
		period int64
	}{from, period}) >> 33)
}

// welcome counts the requests of a network, which is an IPv4 address or what one customer usually has of IPv6.
func (s *Server) welcome(from netip.Addr) bool {
	if now := s.now(); now-s.since >= minute {
		s.since = now
		clear(s.counts)
	}
	from = from.Unmap().WithZone("")
	network, _ := from.Prefix(min(from.BitLen(), 64))
	if _, known := s.counts[network]; !known && len(s.counts) >= networks {
		network = netip.Prefix{}
	}
	s.counts[network]++
	return s.counts[network] <= most
}

func encode(a *port.Census, r request) []byte {
	b := append([]byte{kindStatus}, r.number[:]...)
	online, highest := strconv.Itoa(a.Online), strconv.Itoa(a.Max)
	if !r.full {
		for _, word := range [...]string{a.MOTD, "SMP", a.Map, online, highest} {
			b = appendText(b, word)
		}
		return appendText(binary.LittleEndian.AppendUint16(b, a.Port), a.Host)
	}
	software := a.Software
	if len(a.Plugins) > 0 {
		software += ": " + strings.Join(a.Plugins, "; ")
	}
	b = append(b, "splitnum\x00\x80\x00"...)
	for _, word := range [...]string{
		"hostname", a.MOTD, "gametype", "SMP", "game_id", "MINECRAFT", "version", a.Version, "plugins", software, "map", a.Map,
		"numplayers", online, "maxplayers", highest, "hostport", strconv.Itoa(int(a.Port)), "hostip", a.Host,
	} {
		b = appendText(b, word)
	}
	b = append(b, "\x00\x01player_\x00\x00"...)
	for _, name := range a.Names {
		if len(b)+len(name)+2 > maxAnswer {
			break
		}
		if name != "" { // it would end the list
			b = appendText(b, name)
		}
	}
	return append(b, 0)
}

func appendText(b []byte, word string) []byte {
	word, _, _ = strings.Cut(word, "\x00")
	return append(append(b, strings.ToValidUTF8(word[:min(len(word), maxText)], "")...), 0)
}
