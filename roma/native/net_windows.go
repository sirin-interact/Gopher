package native

import (
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sirin-interact/gopher/roma/vm"
)

// What WSAPoll reports, which the library takes over as the values of the Net constants.
const (
	pollIn   = 0x0300
	pollOut  = 0x0010
	pollErr  = 0x0001
	pollHup  = 0x0002
	pollNval = 0x0004
)

// The controls of the system that the package does not name.
const (
	fionread       = 0x4004667F
	fionbio        = 0x8004667E
	sioInitialRTO  = 0x98000011 // SIO_TCP_INITIAL_RTO
	sioKeepAlive   = 0x98000004 // SIO_KEEPALIVE_VALS
	ipDontFragment = 15         // IP_DONTFRAGMENT
	ipTos          = 3          // IP_TOS, which the package does not name
	ipTclass       = 39         // IPV6_TCLASS
	soError        = 0x1007     // SO_ERROR
)

// wsapollFd is the structure of WSAPoll: a socket with the events asked for and the ones that came.
type wsapollFd struct {
	S       windows.Handle
	Events  int16
	Revents int16
}

var wsapoll = windows.NewLazySystemDLL("ws2_32.dll").NewProc("WSAPoll")

// wsPoll waits for any of the sockets to have one of the events. It returns the counts of
// revents and the error of the system, as WSAPoll does.
func wsPoll(p []wsapollFd, ms int) (int, error) {
	var list uintptr
	if len(p) > 0 {
		list = uintptr(unsafe.Pointer(&p[0]))
	}
	r, _, err := wsapoll.Call(list, uintptr(len(p)), uintptr(int32(ms)))
	if int32(r) < 0 {
		return 0, err
	}
	return int(int32(r)), nil
}

// winsockReason has the words of the library for errors of sockets. All others are in those of the system.
var winsockReason = map[windows.Errno]string{
	windows.WSAEACCES: "Permission denied", windows.WSAEADDRINUSE: "Address already in use", windows.WSAEADDRNOTAVAIL: "Cannot assign requested address",
	windows.WSAENETDOWN: "Network is down", windows.WSAENETUNREACH: "Network is unreachable", windows.WSAENETRESET: "Network dropped connection on reset",
	windows.WSAECONNABORTED: "Software caused connection abort", windows.WSAECONNRESET: "Connection reset by peer", windows.WSAENOBUFS: "No buffer space available (maximum connections reached?)",
	windows.WSAENOTCONN: "Socket is not connected", windows.WSAETIMEDOUT: "Connection timed out", windows.WSAECONNREFUSED: "Connection refused", windows.WSAEHOSTDOWN: "Host is down",
	windows.WSAEHOSTUNREACH: "No route to host", windows.WSAEMSGSIZE: "The message is larger than the maximum supported by the underlying transport",
}

// socketError throws what the library promises for an error of a socket, with the function of the system that has failed.
func socketError(t *vm.Thread, err error, in string) uint64 {
	c := "java/net/SocketException"
	switch err {
	case windows.WSAECONNREFUSED, windows.WSAETIMEDOUT:
		c = "java/net/ConnectException"
	case windows.WSAEHOSTUNREACH, windows.WSAENETUNREACH:
		c = "java/net/NoRouteToHostException"
	case windows.WSAEADDRINUSE, windows.WSAEADDRNOTAVAIL, windows.WSAEACCES:
		c = "java/net/BindException"
	}
	t.Throw(c, reason(err)+": "+in)
	return 0
}

func sockaddr(a netip.Addr, port int, v6 bool) windows.Sockaddr {
	if !v6 {
		return &windows.SockaddrInet4{Port: port, Addr: a.Unmap().As4()}
	}
	s := &windows.SockaddrInet6{Port: port, Addr: a.As16()}
	if a == netip.IPv4Unspecified() {
		s.Addr = netip.IPv6Unspecified().As16()
	}
	if z, err := strconv.Atoi(a.Zone()); err == nil {
		s.ZoneId = uint32(z)
	}
	return s
}

func fromSockaddr(s windows.Sockaddr) (netip.Addr, int) {
	switch s := s.(type) {
	case *windows.SockaddrInet4:
		return netip.AddrFrom4(s.Addr), s.Port
	case *windows.SockaddrInet6:
		a := netip.AddrFrom16(s.Addr)
		if s.ZoneId != 0 && !a.Is4In6() {
			a = a.WithZone(strconv.Itoa(int(s.ZoneId)))
		}
		return a, s.Port
	}
	return netip.IPv4Unspecified(), 0
}

// setRawFD gives a descriptor the handle of a socket that accept or socket0 made.
func setRawFD(t *vm.Thread, d vm.Ref, h windows.Handle) {
	t.VM.SetInt(d, t.VM.ClassOf(d).FindField("fd", "I").Offset, int32(uint32(h)))
}

// ioResult turns the result of a read or a write of a socket into what the channels expect.
func ioResult(t *vm.Thread, n int, err error, reading bool) uint64 {
	switch err {
	case nil:
		return count(t, n, err, reading)
	case windows.WSAEWOULDBLOCK:
		return vm.Long(ioUnavailable)
	case windows.WSAEINTR:
		return vm.Long(ioInterrupted)
	case windows.WSAESHUTDOWN:
		if reading {
			return vm.Long(ioEOF)
		}
	}
	if err == windows.WSAECONNRESET && reading {
		t.Throw("sun/net/ConnectionResetException", "Connection reset")
		return 0
	}
	return failed(t, err)
}

// socketOf reads the handle of a socket out of a FileDescriptor.
func socketOf(t *vm.Thread, d vm.Ref) windows.Handle { return rawHandle(t, d) }

// fdOfSlot reads the descriptor in slot i.
func fdOfSlot(t *vm.Thread, a vm.Args, i int) windows.Handle { return socketOf(t, a.Ref(i)) }

func registerNet(m *vm.VM) {
	var data windows.WSAData
	if err := windows.WSAStartup(0x0202, &data); err != nil { // version 2.2, as the library expects
		_ = err
	}
	registerNetSockets(m)
	registerSelectors(m)
	registerAddresses(m)
	registerNetOptions(m)
	registerAsync(m)
}

func registerNetSockets(m *vm.VM) {
	const n = "sun/nio/ch/Net."
	value := func(v int) vm.Native { return func(*vm.Thread, vm.Args) uint64 { return vm.Int(int32(v)) } }
	null := func(*vm.Thread, vm.Args) uint64 { return 0 }
	one := func(*vm.Thread, vm.Args) uint64 { return 1 }
	check := func(in string, f func(t *vm.Thread, a vm.Args) error) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			if err := f(t, a); err != nil && t.Exception() == 0 {
				return socketError(t, err, in)
			}
			return 0
		}
	}
	name := func(get func(windows.Handle) (windows.Sockaddr, error), port bool) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			s, err := get(fdOfSlot(t, a, 0))
			if err == windows.WSAEINVAL { // it is not bound yet
				s, err = &windows.SockaddrInet4{}, nil
			}
			if err != nil {
				return socketError(t, err, "connect")
			}
			x, p := fromSockaddr(s)
			if port {
				return vm.Int(int32(p))
			}
			return uint64(newAddress(t, x, ""))
		}
	}
	connect := func(t *vm.Thread, s windows.Handle, to windows.Sockaddr) uint64 {
		if x, _ := fromSockaddr(to); x.Unmap().IsLoopback() { // otherwise the system asks for two seconds whether really nobody listens
			p := [2]uint16{0xffff, 0x00fe} // no time of its own, and nothing is sent again
			var n uint32
			windows.WSAIoctl(s, sioInitialRTO, (*byte)(unsafe.Pointer(&p)), 4, nil, 0, &n, nil, 0)
		}
		var err error
		t.Block(func() { err = windows.Connect(s, to) })
		switch err {
		case nil:
			return 1
		case windows.WSAEWOULDBLOCK, windows.WSAEALREADY, windows.WSAEINPROGRESS:
			return vm.Int(ioUnavailable)
		case windows.WSAEINTR:
			return vm.Int(ioInterrupted)
		}
		return socketError(t, err, "connect")
	}
	poll := func(t *vm.Thread, s windows.Handle, events int16, ms int64) (int16, error) {
		p := []wsapollFd{{S: s, Events: events}}
		var err error
		t.Block(func() {
			for {
				_, e := wsPoll(p, int(min(ms, 1<<31-1)))
				if e != windows.WSAEINTR {
					err = e
					return
				}
			}
		})
		return p[0].Revents, err
	}
	for k, f := range map[string]vm.Native{
		n + "pollinValue()S":                            value(pollIn),
		n + "polloutValue()S":                           value(pollOut),
		n + "pollerrValue()S":                           value(pollErr),
		n + "pollhupValue()S":                           value(pollHup),
		n + "pollnvalValue()S":                          value(pollNval),
		n + "pollconnValue()S":                          value(pollOut),
		n + "isIPv6Available0()Z":                       func(*vm.Thread, vm.Args) uint64 { return vm.Bool(hasIPv6) },
		n + "isReusePortAvailable0()Z":                  null,
		n + "isExclusiveBindAvailable()I":               value(-1),
		n + "canIPv6SocketJoinIPv4Group0()Z":            one,
		n + "canJoin6WithIPv4Group0()Z":                 null,
		n + "canUseIPv6OptionsWithIPv4LocalAddress0()Z": one,
		n + "shouldSetBothIPv4AndIPv6Options0()Z":       one,
		n + "shouldShutdownWriteBeforeClose0()Z":        null,
		n + "socket0(ZZZZ)I": func(t *vm.Thread, a vm.Args) uint64 {
			family, kind := int32(windows.AF_INET), int32(windows.SOCK_DGRAM)
			v6 := a.Bool(0) && hasIPv6
			if v6 {
				family = windows.AF_INET6
			}
			if a.Bool(1) {
				kind = windows.SOCK_STREAM
			}
			s, err := newSocket(family, kind)
			if err != nil {
				return socketError(t, err, "socket")
			}
			if v6 {
				windows.SetsockoptInt(s, int(windows.IPPROTO_IPV6), int(windows.IPV6_V6ONLY), 0)
				if kind == windows.SOCK_DGRAM {
					windows.SetsockoptInt(s, int(windows.IPPROTO_IPV6), int(windows.IPV6_MULTICAST_HOPS), 1)
				}
			}
			if a.Bool(3) {
				windows.SetsockoptInt(s, int(windows.SOL_SOCKET), int(windows.SO_REUSEADDR), 1)
			}
			return uint64(s)
		},
		n + "bind0(Ljava/io/FileDescriptor;ZZLjava/net/InetAddress;I)V": check("bind", func(t *vm.Thread, a vm.Args) error {
			x, ok := addressOf(t, a.Ref(3))
			if !ok {
				return windows.WSAEINVAL
			}
			return windows.Bind(fdOfSlot(t, a, 0), sockaddr(x, int(a.Int(4)), a.Bool(1) && hasIPv6))
		}),
		n + "listen(Ljava/io/FileDescriptor;I)V": check("listen", func(t *vm.Thread, a vm.Args) error {
			return windows.Listen(fdOfSlot(t, a, 0), int(a.Int(1)))
		}),
		n + "connect0(ZLjava/io/FileDescriptor;Ljava/net/InetAddress;I)I": func(t *vm.Thread, a vm.Args) uint64 {
			x, ok := addressOf(t, a.Ref(2))
			if !ok {
				return 0
			}
			return connect(t, fdOfSlot(t, a, 1), sockaddr(x, int(a.Int(3)), a.Bool(0) && hasIPv6))
		},
		n + "accept(Ljava/io/FileDescriptor;Ljava/io/FileDescriptor;[Ljava/net/InetSocketAddress;)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, from, err := takeClient(t, fdOfSlot(t, a, 0))
			switch err {
			case nil:
			case windows.WSAEWOULDBLOCK:
				return vm.Int(ioUnavailable)
			case windows.WSAEINTR:
				return vm.Int(ioInterrupted)
			default:
				return socketError(t, err, "accept")
			}
			setRawFD(t, a.Ref(1), s)
			x, port := fromSockaddr(from)
			r := newAddress(t, x, "")
			if r == 0 {
				return 0
			}
			e := t.Construct(t.LoadClass(t.VM.Boot, "java/net/InetSocketAddress"), "(Ljava/net/InetAddress;I)V", uint64(r), uint64(port))
			t.VM.SetElem(a.Ref(2), 0, e)
			return 1
		},
		n + "shutdown(Ljava/io/FileDescriptor;I)V": check("shutdown", func(t *vm.Thread, a vm.Args) error {
			if err := windows.Shutdown(fdOfSlot(t, a, 0), int(a.Int(1))); err != windows.WSAENOTCONN {
				return err
			}
			return nil
		}),
		n + "localPort(Ljava/io/FileDescriptor;)I":                              name(windows.Getsockname, true),
		n + "localInetAddress(Ljava/io/FileDescriptor;)Ljava/net/InetAddress;":  name(windows.Getsockname, false),
		n + "remotePort(Ljava/io/FileDescriptor;)I":                             name(windows.Getpeername, true),
		n + "remoteInetAddress(Ljava/io/FileDescriptor;)Ljava/net/InetAddress;": name(windows.Getpeername, false),
		n + "getIntOption0(Ljava/io/FileDescriptor;ZII)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, level, opt := fdOfSlot(t, a, 0), int(a.Int(2)), int(a.Int(3))
			if level == int(windows.SOL_SOCKET) && opt == int(windows.SO_LINGER) {
				l := &windows.Linger{}
				n := int32(unsafe.Sizeof(*l))
				if err := winCall(t, func() error { return windows.Getsockopt(s, int32(level), int32(opt), (*byte)(unsafe.Pointer(l)), &n) }); err != nil {
					return socketError(t, err, "getsockopt")
				}
				if l.Onoff == 0 {
					return vm.Int(-1)
				}
				return vm.Int(l.Linger)
			}
			v, err := windows.GetsockoptInt(s, level, opt)
			if err != nil {
				return socketError(t, err, "getsockopt")
			}
			return vm.Int(int32(v))
		},
		n + "setIntOption0(Ljava/io/FileDescriptor;ZIIIZ)V": check("setsockopt", func(t *vm.Thread, a vm.Args) error {
			s, level, opt, v := fdOfSlot(t, a, 0), int(a.Int(2)), int(a.Int(3)), int(a.Int(4))
			if level == int(windows.SOL_SOCKET) && opt == int(windows.SO_LINGER) {
				l := &windows.Linger{}
				if v >= 0 {
					l.Onoff, l.Linger = 1, int32(v)
				}
				return windows.SetsockoptLinger(s, level, opt, l)
			}
			if level == int(windows.IPPROTO_IPV6) && opt == ipTclass || level == int(windows.IPPROTO_IP) && opt == ipTos {
				return nil // the system does not let programs say that
			}
			err := windows.SetsockoptInt(s, level, opt, v)
			return err
		}),
		n + "poll(Ljava/io/FileDescriptor;IJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			r, err := poll(t, fdOfSlot(t, a, 0), int16(a.Int(1)), a.Long(2))
			if err != nil {
				return socketError(t, err, "poll")
			}
			return vm.Int(int32(r))
		},
		n + "pollConnect(Ljava/io/FileDescriptor;J)Z": func(t *vm.Thread, a vm.Args) uint64 {
			s := fdOfSlot(t, a, 0)
			r, err := poll(t, s, pollOut, a.Long(1))
			if err == nil && r != 0 {
				var e int
				if e, err = windows.GetsockoptInt(s, int(windows.SOL_SOCKET), soError); err == nil && e != 0 {
					err = windows.Errno(e)
				}
			}
			if err != nil {
				return socketError(t, err, "getsockopt")
			}
			return vm.Bool(r != 0)
		},
		n + "available(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, v := fdOfSlot(t, a, 0), uint32(0)
			err := winCall(t, func() error {
				return ioctl(s, fionread, &v)
			})
			if err != nil {
				return socketError(t, err, "ioctlsocket")
			}
			return vm.Int(int32(v))
		},
		n + "sendOOB(Ljava/io/FileDescriptor;B)I": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := send(t, fdOfSlot(t, a, 0), [][]byte{{byte(a.Int(1))}}, windows.MSG_OOB)
			return ioResult(t, n, err, false)
		},
		n + "discardOOB(Ljava/io/FileDescriptor;)Z": null,
		n + "joinOrDrop4(ZLjava/io/FileDescriptor;III)I": func(t *vm.Thread, a vm.Args) uint64 {
			r := &windows.IPMreq{}
			putBE(r.Multiaddr[:], uint32(a.Int(2)))
			putBE(r.Interface[:], uint32(a.Int(3)))
			opt := int(windows.IP_DROP_MEMBERSHIP)
			if a.Bool(0) {
				opt = int(windows.IP_ADD_MEMBERSHIP)
			}
			if a.Int(4) != 0 {
				return vm.Int(ioUnavailable) // no lists of sources
			}
			if err := windows.SetsockoptIPMreq(fdOfSlot(t, a, 1), int(windows.IPPROTO_IP), opt, r); err != nil {
				return socketError(t, err, "setsockopt")
			}
			return 0
		},
		n + "joinOrDrop6(ZLjava/io/FileDescriptor;[BI[B)I": func(t *vm.Thread, a vm.Args) uint64 {
			if a.Ref(4) != 0 {
				return vm.Int(ioUnavailable)
			}
			r := &windows.IPv6Mreq{Interface: uint32(a.Int(3))}
			copy(r.Multiaddr[:], t.VM.Bytes(a.Ref(2)))
			opt := int(windows.IPV6_LEAVE_GROUP)
			if a.Bool(0) {
				opt = int(windows.IPV6_JOIN_GROUP)
			}
			if err := windows.SetsockoptIPv6Mreq(fdOfSlot(t, a, 1), int(windows.IPPROTO_IPV6), opt, r); err != nil {
				return socketError(t, err, "setsockopt")
			}
			return 0
		},
		n + "blockOrUnblock4(ZLjava/io/FileDescriptor;III)I":   value(ioUnavailable), // no lists of sources
		n + "blockOrUnblock6(ZLjava/io/FileDescriptor;[BI[B)I": value(ioUnavailable),
		n + "setInterface4(Ljava/io/FileDescriptor;I)V": check("setsockopt", func(t *vm.Thread, a vm.Args) error {
			var b [4]byte
			putBE(b[:], uint32(a.Int(1)))
			return windows.SetsockoptInet4Addr(fdOfSlot(t, a, 0), int(windows.IPPROTO_IP), int(windows.IP_MULTICAST_IF), b)
		}),
		n + "getInterface4(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			s := fdOfSlot(t, a, 0)
			var b [4]byte
			n := int32(len(b))
			if err := winCall(t, func() error {
				return windows.Getsockopt(s, int32(windows.IPPROTO_IP), int32(windows.IP_MULTICAST_IF), &b[0], &n)
			}); err != nil {
				return socketError(t, err, "getsockopt")
			}
			return uint64(b[0])<<24 | uint64(b[1])<<16 | uint64(b[2])<<8 | uint64(b[3])
		},
		n + "setInterface6(Ljava/io/FileDescriptor;I)V": check("setsockopt", func(t *vm.Thread, a vm.Args) error {
			return windows.SetsockoptInt(fdOfSlot(t, a, 0), int(windows.IPPROTO_IPV6), int(windows.IPV6_MULTICAST_IF), int(a.Int(1)))
		}),
		n + "getInterface6(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			v, err := windows.GetsockoptInt(fdOfSlot(t, a, 0), int(windows.IPPROTO_IPV6), int(windows.IPV6_MULTICAST_IF))
			if err != nil {
				return socketError(t, err, "getsockopt")
			}
			return vm.Int(int32(v))
		},
	} {
		m.Register(k, f)
	}
}

func putBE(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
}

// encodeSockaddr writes a Sockaddr in the layout of the NativeSocketAddress class of the library.
func encodeSockaddr(p unsafe.Pointer, s windows.Sockaddr) {
	switch s := s.(type) {
	case *windows.SockaddrInet4:
		*(*uint16)(p) = uint16(windows.AF_INET)
		*(*uint16)(unsafe.Add(p, 2)) = uint16(s.Port)>>8 | uint16(s.Port)<<8
		copy(unsafe.Slice((*byte)(unsafe.Add(p, 4)), 4), s.Addr[:])
	case *windows.SockaddrInet6:
		*(*uint16)(p) = uint16(windows.AF_INET6)
		*(*uint16)(unsafe.Add(p, 2)) = uint16(s.Port)>>8 | uint16(s.Port)<<8
		copy(unsafe.Slice((*byte)(unsafe.Add(p, 8)), 16), s.Addr[:])
		*(*uint32)(unsafe.Add(p, 24)) = s.ZoneId
	}
}

// decodeSockaddr reads the layout of the NativeSocketAddress class back into a Sockaddr.
func decodeSockaddr(p unsafe.Pointer) windows.Sockaddr {
	if *(*uint16)(p) == uint16(windows.AF_INET6) {
		s := &windows.SockaddrInet6{}
		port := *(*uint16)(unsafe.Add(p, 2))
		s.Port = int(port>>8 | port<<8)
		copy(s.Addr[:], unsafe.Slice((*byte)(unsafe.Add(p, 8)), 16))
		s.ZoneId = *(*uint32)(unsafe.Add(p, 24))
		return s
	}
	s := &windows.SockaddrInet4{}
	port := *(*uint16)(unsafe.Add(p, 2))
	s.Port = int(port>>8 | port<<8)
	copy(s.Addr[:], unsafe.Slice((*byte)(unsafe.Add(p, 4)), 4))
	return s
}

func registerSelectors(m *vm.VM) {
	for k, f := range map[string]vm.Native{
		"sun/nio/ch/SocketDispatcher.read0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := receive(t, fdOfSlot(t, a, 0), [][]byte{memory(t, 0, a.Long(1), int64(a.Int(3)))})
			return ioResult(t, n, err, true)
		},
		"sun/nio/ch/SocketDispatcher.write0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := send(t, fdOfSlot(t, a, 0), [][]byte{memory(t, 0, a.Long(1), int64(a.Int(3)))}, 0)
			return ioResult(t, n, err, false)
		},

		"sun/nio/ch/SocketDispatcher.readv0(Ljava/io/FileDescriptor;JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := receive(t, fdOfSlot(t, a, 0), pieces(t, a.Long(1), a.Int(3)))
			return ioResult(t, n, err, true)
		},
		"sun/nio/ch/SocketDispatcher.writev0(Ljava/io/FileDescriptor;JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := send(t, fdOfSlot(t, a, 0), pieces(t, a.Long(1), a.Int(3)), 0)
			return ioResult(t, n, err, false)
		},
		"sun/nio/ch/SocketDispatcher.close0(I)V": func(t *vm.Thread, a vm.Args) uint64 {
			s := windows.Handle(uintptr(uint32(a.Int(0))))
			if err := winCall(t, func() error { return windows.Closesocket(s) }); err != nil {
				return failed(t, err)
			}
			return 0
		},
		"sun/nio/ch/DatagramDispatcher.read0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := receive(t, fdOfSlot(t, a, 0), [][]byte{memory(t, 0, a.Long(1), int64(a.Int(3)))})
			if err == windows.WSAECONNRESET {
				t.Throw("java/net/PortUnreachableException", "")
				return 0
			}
			return ioResult(t, n, err, false) // a datagram may be empty
		},
		"sun/nio/ch/DatagramDispatcher.write0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := send(t, fdOfSlot(t, a, 0), [][]byte{memory(t, 0, a.Long(1), int64(a.Int(3)))}, 0)
			return ioResult(t, n, err, false)
		},

		"sun/nio/ch/DatagramDispatcher.readv0(Ljava/io/FileDescriptor;JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := receive(t, fdOfSlot(t, a, 0), pieces(t, a.Long(1), a.Int(3)))
			return ioResult(t, n, err, true)
		},
		"sun/nio/ch/DatagramDispatcher.writev0(Ljava/io/FileDescriptor;JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := send(t, fdOfSlot(t, a, 0), pieces(t, a.Long(1), a.Int(3)), 0)
			return ioResult(t, n, err, false)
		},
		"sun/nio/ch/DatagramChannelImpl.disconnect0(Ljava/io/FileDescriptor;Z)V": func(t *vm.Thread, a vm.Args) uint64 {
			var err error
			s := fdOfSlot(t, a, 0)
			var none windows.Sockaddr = &windows.SockaddrInet4{}
			if a.Bool(1) {
				none = &windows.SockaddrInet6{}
			}
			t.Block(func() { err = windows.Connect(s, none) })
			if err != nil && err != windows.WSAECONNRESET && err != windows.WSAEADDRNOTAVAIL && t.Exception() == 0 {
				return socketError(t, err, "connect")
			}
			return 0
		},
		"sun/nio/ch/DatagramChannelImpl.receive0(Ljava/io/FileDescriptor;JIJZ)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, b, from := fdOfSlot(t, a, 0), memory(t, 0, a.Long(1), int64(a.Int(3))), t.VM.Pointer(a.Long(4))
			var n int
			var src windows.Sockaddr
			var err error
			connected := a.Bool(6) // an answer that nobody listens is an error of a datagram that was sent before
			t.Block(func() {
				for {
					n, src, err = windows.Recvfrom(s, b, 0)
					if err != windows.WSAECONNRESET || connected {
						return
					}
				}
			})
			if err == windows.WSAECONNRESET {
				t.Throw("java/net/PortUnreachableException", "")
				return 0
			}
			if err == windows.WSAEMSGSIZE { // the rest of it is lost
				n, err = len(b), nil
			}
			if err != nil {
				return ioResult(t, 0, err, false)
			}
			encodeSockaddr(from, src)
			return uint64(n)
		},
		"sun/nio/ch/DatagramChannelImpl.send0(Ljava/io/FileDescriptor;JIJI)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, b := fdOfSlot(t, a, 0), memory(t, 0, a.Long(1), int64(a.Int(3)))
			to := decodeSockaddr(t.VM.Pointer(a.Long(4)))
			var err error
			t.Block(func() { err = windows.Sendto(s, append([]byte(nil), b...), 0, to) })
			if err == windows.WSAECONNRESET {
				t.Throw("java/net/PortUnreachableException", "")
				return 0
			}
			if err != nil && err != windows.WSAEWOULDBLOCK {
				return socketError(t, err, "sendto")
			}
			if err != nil {
				return ioResult(t, 0, err, false)
			}
			return vm.Int(int32(len(b)))
		},

		"sun/nio/ch/NativeSocketAddress.AFINET()I":             valueOf(int(windows.AF_INET)),
		"sun/nio/ch/NativeSocketAddress.AFINET6()I":            valueOf(int(windows.AF_INET6)),
		"sun/nio/ch/NativeSocketAddress.sizeofSockAddr4()I":    valueOf(16),
		"sun/nio/ch/NativeSocketAddress.sizeofSockAddr6()I":    valueOf(28),
		"sun/nio/ch/NativeSocketAddress.sizeofFamily()I":       valueOf(2),
		"sun/nio/ch/NativeSocketAddress.offsetFamily()I":       valueOf(0),
		"sun/nio/ch/NativeSocketAddress.offsetSin4Port()I":     valueOf(2),
		"sun/nio/ch/NativeSocketAddress.offsetSin4Addr()I":     valueOf(4),
		"sun/nio/ch/NativeSocketAddress.offsetSin6Port()I":     valueOf(2),
		"sun/nio/ch/NativeSocketAddress.offsetSin6FlowInfo()I": valueOf(4),
		"sun/nio/ch/NativeSocketAddress.offsetSin6Addr()I":     valueOf(8),
		"sun/nio/ch/NativeSocketAddress.offsetSin6ScopeId()I":  valueOf(24),

		"sun/nio/ch/UnixDomainSockets.init()Z": func(*vm.Thread, vm.Args) uint64 {
			s, err := windows.Socket(windows.AF_UNIX, windows.SOCK_STREAM, 0) // older systems do not have them
			if err != nil {
				return 0
			}
			windows.Closesocket(s)
			return 1
		},
		"sun/nio/ch/UnixDomainSockets.socket0()I": func(t *vm.Thread, _ vm.Args) uint64 {
			s, err := newSocket(windows.AF_UNIX, windows.SOCK_STREAM)
			if err != nil {
				return socketError(t, err, "socket")
			}
			return uint64(s)
		},
		"sun/nio/ch/UnixDomainSockets.bind0(Ljava/io/FileDescriptor;[B)V": func(t *vm.Thread, a vm.Args) uint64 {
			err := windows.Bind(fdOfSlot(t, a, 0), &windows.SockaddrUnix{Name: string(t.VM.Bytes(a.Ref(1)))})
			if err != nil && t.Exception() == 0 {
				return socketError(t, err, "bind")
			}
			return 0
		},
		"sun/nio/ch/UnixDomainSockets.connect0(Ljava/io/FileDescriptor;[B)I": func(t *vm.Thread, a vm.Args) uint64 {
			err := windows.Connect(fdOfSlot(t, a, 0), &windows.SockaddrUnix{Name: string(t.VM.Bytes(a.Ref(1)))})
			switch err {
			case nil:
				return 1
			case windows.WSAEWOULDBLOCK:
				return vm.Int(ioUnavailable)
			case windows.WSAEINTR:
				return vm.Int(ioInterrupted)
			}
			if err != nil {
				return socketError(t, err, "connect")
			}
			return 1
		},
		"sun/nio/ch/UnixDomainSockets.accept0(Ljava/io/FileDescriptor;Ljava/io/FileDescriptor;[Ljava/lang/Object;)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, from, err := takeClient(t, fdOfSlot(t, a, 0))
			switch err {
			case nil:
			case windows.WSAEWOULDBLOCK:
				return vm.Int(ioUnavailable)
			case windows.WSAEINTR:
				return vm.Int(ioInterrupted)
			default:
				return socketError(t, err, "accept")
			}
			setRawFD(t, a.Ref(1), s)
			p := ""
			if u, ok := from.(*windows.SockaddrUnix); ok {
				p = u.Name
			}
			t.VM.SetElem(a.Ref(2), 0, newBytes(t, []byte(p)))
			return 1
		},
		"sun/nio/ch/UnixDomainSockets.localAddress0(Ljava/io/FileDescriptor;)[B": func(t *vm.Thread, a vm.Args) uint64 {
			s, err := windows.Getsockname(fdOfSlot(t, a, 0))
			if err != nil {
				return socketError(t, err, "getsockname")
			}
			if u, ok := s.(*windows.SockaddrUnix); ok {
				return uint64(newBytes(t, []byte(u.Name)))
			}
			return 0
		},

		"sun/nio/ch/WEPoll.eventSize()I":    valueOf(weSize),
		"sun/nio/ch/WEPoll.eventsOffset()I": valueOf(weEvents),
		"sun/nio/ch/WEPoll.dataOffset()I":   valueOf(weData),
		"sun/nio/ch/WEPoll.create()J": func(t *vm.Thread, _ vm.Args) uint64 {
			id, err := wePollCreate()
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(id)
		},
		"sun/nio/ch/WEPoll.close(J)V": func(_ *vm.Thread, a vm.Args) uint64 { wePollClose(a.Long(0)); return 0 },
		"sun/nio/ch/WEPoll.ctl(JIJI)I": func(_ *vm.Thread, a vm.Args) uint64 {
			return vm.Int(wePollCtl(a.Long(0), a.Int(2), windows.Handle(uint64(a.Long(3))), a.Int(5)))
		},
		"sun/nio/ch/WEPoll.wait(JJII)I": func(t *vm.Thread, a vm.Args) uint64 {
			return wePollWait(t, a.Long(0), a.Long(2), a.Int(4), a.Int(5))
		},

		"sun/nio/ch/WindowsSelectorImpl.setWakeupSocket0(I)V": func(t *vm.Thread, a vm.Args) uint64 {
			_, err := send(t, windows.Handle(uintptr(uint32(a.Int(1)))), [][]byte{{1}}, 0)
			if err != nil && err != windows.WSAEWOULDBLOCK {
				return failed(t, err)
			}
			return 0
		},
		"sun/nio/ch/WindowsSelectorImpl.resetWakeupSocket0(I)V": func(t *vm.Thread, a vm.Args) uint64 {
			s := windows.Handle(uintptr(uint32(a.Int(1))))
			b := make([]byte, 16)
			err := winCall(t, func() error {
				for {
					if _, _, e := windows.Recvfrom(s, b, 0); e != nil {
						return e
					}
				}
			})
			if err != nil && err != windows.WSAEWOULDBLOCK {
				return failed(t, err)
			}
			return 0
		},
		"sun/nio/ch/WindowsSelectorImpl$SubSelector.poll0(JI[I[I[IJJ)I": subSelectorPoll,
	} {
		m.Register(k, f)
	}
}

func valueOf(v int) vm.Native { return func(*vm.Thread, vm.Args) uint64 { return vm.Int(int32(v)) } }

// keepAlive holds what the system keeps per socket for the TCP keep-alive.
type keepAlive struct{ time, intvl, probes int32 }

var keepAlives sync.Map // by socket handle

func registerNetOptions(m *vm.VM) {
	// The keep-alive of the system has one pair of values per socket, so we keep the third.
	getKA := func(t *vm.Thread, a vm.Args) keepAlive {
		s := windows.Handle(uintptr(uint32(a.Int(0))))
		k := keepAlive{}
		if v, ok := keepAlives.Load(uint64(s)); ok {
			k = v.(keepAlive)
		}
		var v [3]uint32
		err := winCall(t, func() error {
			return windows.WSAIoctl(s, sioKeepAlive, nil, 0, (*byte)(unsafe.Pointer(&v[0])), 12, nil, nil, 0)
		})
		if err == nil {
			k.time, k.intvl = int32(v[1]), int32(v[2])
		}
		return k
	}
	setKA := func(t *vm.Thread, s windows.Handle, k keepAlive) error {
		keepAlives.Store(uint64(s), k)
		v := [3]uint32{0, uint32(k.time), uint32(k.intvl)}
		if k.time > 0 {
			v[0] = 1
		}
		return winCall(t, func() error {
			return windows.WSAIoctl(s, sioKeepAlive, (*byte)(unsafe.Pointer(&v[0])), 12, nil, 0, nil, nil, 0)
		})
	}
	for k, f := range map[string]vm.Native{
		"jdk/net/WindowsSocketOptions.keepAliveOptionsSupported0()Z": func(*vm.Thread, vm.Args) uint64 { return 1 },
		"jdk/net/WindowsSocketOptions.getIpDontFragment0(IZ)Z": func(t *vm.Thread, a vm.Args) uint64 {
			s := windows.Handle(uintptr(uint32(a.Int(0))))
			v, err := windows.GetsockoptInt(s, int(windows.IPPROTO_IP), ipDontFragment)
			if err != nil {
				return socketError(t, err, "getsockopt")
			}
			return vm.Bool(v != 0)
		},
		"jdk/net/WindowsSocketOptions.setIpDontFragment0(IZZ)V": func(t *vm.Thread, a vm.Args) uint64 {
			s := windows.Handle(uintptr(uint32(a.Int(0))))
			v := 0
			if a.Bool(1) {
				v = 1
			}
			if err := windows.SetsockoptInt(s, int(windows.IPPROTO_IP), ipDontFragment, v); err != nil {
				return socketError(t, err, "setsockopt")
			}
			return 0
		},
		"jdk/net/WindowsSocketOptions.getTcpKeepAliveTime0(I)I": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Int(getKA(t, a).time)
		},
		"jdk/net/WindowsSocketOptions.getTcpKeepAliveIntvl0(I)I": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Int(getKA(t, a).intvl)
		},
		"jdk/net/WindowsSocketOptions.getTcpKeepAliveProbes0(I)I": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Int(getKA(t, a).probes)
		},
		"jdk/net/WindowsSocketOptions.setTcpKeepAliveTime0(II)V": func(t *vm.Thread, a vm.Args) uint64 {
			s := windows.Handle(uintptr(uint32(a.Int(0))))
			k := getKA(t, a)
			k.time = a.Int(1)
			if err := setKA(t, s, k); err != nil {
				return socketError(t, err, "setsockopt")
			}
			return 0
		},
		"jdk/net/WindowsSocketOptions.setTcpKeepAliveIntvl0(II)V": func(t *vm.Thread, a vm.Args) uint64 {
			s := windows.Handle(uintptr(uint32(a.Int(0))))
			k := getKA(t, a)
			k.intvl = a.Int(1)
			if err := setKA(t, s, k); err != nil {
				return socketError(t, err, "setsockopt")
			}
			return 0
		},
		"jdk/net/WindowsSocketOptions.setTcpKeepAliveProbes0(II)V": func(t *vm.Thread, a vm.Args) uint64 {
			s := windows.Handle(uintptr(uint32(a.Int(0))))
			k := getKA(t, a)
			k.probes = a.Int(1)
			if err := setKA(t, s, k); err != nil {
				return socketError(t, err, "setsockopt")
			}
			return 0
		},

		"sun/net/dns/ResolverConfigurationImpl.loadDNSconfig0()V": loadDNSConfig,
		"sun/net/dns/ResolverConfigurationImpl.notifyAddrChange0()I": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},

		"sun/net/sdp/SdpSupport.create0()I":   unsupported,
		"sun/net/sdp/SdpSupport.convert0(I)V": unsupported,

		"sun/net/spi/DefaultProxySelector.getSystemProxies(Ljava/lang/String;Ljava/lang/String;)[Ljava/net/Proxy;": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},

		"sun/net/www/protocol/http/ntlm/NTLMAuthSequence.getCredentialsHandle(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)J": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},
		"sun/net/www/protocol/http/ntlm/NTLMAuthSequence.getNextToken(J[BLsun/net/www/protocol/http/ntlm/NTLMAuthSequence$Status;)[B": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},
		"sun/net/www/protocol/http/ntlm/NTLMAuthentication.isTrustedSite0(Ljava/lang/String;)Z": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},
		"sun/net/www/protocol/http/ntlm/NTLMAuthentication.isTrustedSiteAvailable()Z": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},

		"jdk/internal/agent/FileSystemImpl.isAccessUserOnly0(Ljava/lang/String;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			_, err := openQuery(t, t.VM.Text(a.Ref(0)))
			return vm.Bool(err == nil)
		},
		"jdk/internal/agent/FileSystemImpl.isSecuritySupported0(Ljava/lang/String;)Z": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},
	} {
		m.Register(k, f)
	}
}

// loadDNSConfig fills the static fields of the resolver from the adapters of the machine.
func loadDNSConfig(t *vm.Thread, _ vm.Args) uint64 {
	c := t.LoadClass(t.VM.Boot, "sun/net/dns/ResolverConfigurationImpl")
	if c == nil {
		return 0
	}
	var servers, suffixes []string
	seen := map[string]bool{}
	err := winCall(t, func() error {
		size := uint32(15000)
		for {
			n := int(size) / int(unsafe.Sizeof(windows.IpAdapterAddresses{}))
			buf := make([]windows.IpAdapterAddresses, n)
			e := windows.GetAdaptersAddresses(uint32(windows.AF_UNSPEC), 0, 0, &buf[0], &size)
			if e == windows.ERROR_BUFFER_OVERFLOW {
				continue
			}
			if e != nil {
				return e
			}
			for i := range buf {
				a := &buf[i]
				for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
					if ip := d.Address.IP(); ip != nil {
						servers = append(servers, ip.String())
					}
				}
				for s := a.DnsSuffix; s != nil; {
					u := windows.UTF16ToString(unsafe.Slice(s, 1<<12))
					if i := strings.IndexByte(u, 0); i >= 0 {
						u = u[:i]
					}
					if u != "" && !seen[u] {
						seen[u] = true
						suffixes = append(suffixes, u)
					}
					break
				}
				_ = a.FirstDnsSuffix
			}
			return nil
		}
	})
	if err != nil || c.Statics == 0 || !t.Link(c) {
		return 0
	}
	set := func(name, desc, s string) {
		if f := c.FindField(name, desc); f != nil {
			var r vm.Ref
			if s != "" {
				r = t.NewString(s)
			}
			t.VM.SetRef(vm.Ref(c.Statics), f.Offset, r)
		}
	}
	set("os_nameservers", "Ljava/lang/String;", strings.Join(servers, " "))
	set("os_searchlist", "Ljava/lang/String;", strings.Join(suffixes, " "))
	return 0
}

// iocpPorts remembers the completion port of every handle that was associated with one.
var iocpPorts sync.Map // by handle

func portOfHandle(h windows.Handle) windows.Handle {
	if p, ok := iocpPorts.Load(uint64(h)); ok {
		return p.(windows.Handle)
	}
	return 0
}

// wsabufs reads the array of buffer descriptors of the library, 16 bytes each.
func wsabufs(t *vm.Thread, address int64) []windows.WSABuf {
	p := t.VM.Pointer(address)
	var l []windows.WSABuf
	for i := 0; i < 16; i++ {
		e := unsafe.Add(p, i*16)
		n := *(*uint32)(e)
		if n == 0 {
			break
		}
		l = append(l, windows.WSABuf{Len: n, Buf: (*byte)(t.VM.Address(0, int64(*(*uintptr)(unsafe.Add(e, 8)))))})
	}
	return l
}

func registerAsync(m *vm.VM) {
	// sendOverlapped posts one buffer array to the port of a socket.
	sendOverlapped := func(t *vm.Thread, a vm.Args, write bool) uint64 {
		s := windows.Handle(uint64(a.Long(0)))
		bufs := wsabufs(t, a.Long(3))
		if len(bufs) == 0 {
			return vm.Int(ioUnavailable)
		}
		var done uint32
		var err error
		ov := &windows.Overlapped{}
		err = winCall(t, func() error {
			if write {
				return windows.WSASend(s, &bufs[0], uint32(len(bufs)), &done, 0, ov, nil)
			}
			return windows.WSARecv(s, &bufs[0], uint32(len(bufs)), &done, nil, ov, nil)
		})
		if err == windows.ERROR_IO_PENDING || err == nil {
			return vm.Int(ioUnavailable) // the completion comes with the port
		}
		return failed(t, err)
	}
	for k, f := range map[string]vm.Native{
		"sun/nio/ch/Iocp.createIoCompletionPort(JJII)J": func(t *vm.Thread, a vm.Args) uint64 {
			file, port := uint64(a.Long(0)), uint64(a.Long(2))
			if file == 0 && port != 0 {
				file, port = port, file
			}
			if file == 0 {
				file = uint64(windows.InvalidHandle)
			}
			var h windows.Handle
			err := winCall(t, func() error {
				var e error
				h, e = windows.CreateIoCompletionPort(windows.Handle(file), windows.Handle(port), uintptr(a.Int(4)), uint32(a.Int(5)))
				return e
			})
			if err != nil {
				return failed(t, err)
			}
			if file != uint64(windows.InvalidHandle) {
				iocpPorts.Store(file, h)
			}
			return vm.Long(int64(h))
		},
		"sun/nio/ch/Iocp.close0(J)V": func(t *vm.Thread, a vm.Args) uint64 {
			if err := winCall(t, func() error { return windows.CloseHandle(windows.Handle(uint64(a.Long(0)))) }); err != nil {
				return failed(t, err)
			}
			return 0
		},
		"sun/nio/ch/Iocp.getQueuedCompletionStatus(JLsun/nio/ch/Iocp$CompletionStatus;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var qty uint32
			var key uintptr
			var ov *windows.Overlapped
			err := winCall(t, func() error {
				return windows.GetQueuedCompletionStatus(windows.Handle(uint64(a.Long(0))), &qty, &key, &ov, ^uint32(0))
			})
			if err != nil {
				return failed(t, err)
			}
			r, c := a.Ref(2), t.VM.ClassOf(a.Ref(2))
			for _, fd := range c.Fields {
				switch {
				case fd.Desc == "J" && strings.Contains(fd.Name, "yte"):
					t.VM.SetLong(r, fd.Offset, int64(qty))
				case fd.Desc == "J" && (strings.Contains(fd.Name, "ddress") || strings.Contains(fd.Name, "verlapped")):
					t.VM.SetLong(r, fd.Offset, int64(uintptr(unsafe.Pointer(ov))))
				case fd.Desc == "J" && strings.Contains(fd.Name, "key"):
					t.VM.SetLong(r, fd.Offset, int64(key))
				case fd.Desc == "I" && strings.Contains(fd.Name, "key"):
					t.VM.SetInt(r, fd.Offset, int32(key))
				}
			}
			return 0
		},
		"sun/nio/ch/Iocp.postQueuedCompletionStatus(JI)V": func(t *vm.Thread, a vm.Args) uint64 {
			err := winCall(t, func() error {
				return windows.PostQueuedCompletionStatus(windows.Handle(uint64(a.Long(0))), uint32(a.Int(2)), 0, nil)
			})
			if err != nil {
				return failed(t, err)
			}
			return 0
		},
		"sun/nio/ch/Iocp.getErrorMessage(I)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			buf := make([]uint16, 512)
			n, err := windows.FormatMessage(0x1000, 0, uint32(a.Int(0)), 0, buf, nil)
			if err != nil || n == 0 {
				return 0
			}
			return uint64(t.NewString(strings.TrimRight(windows.UTF16ToString(buf[:n]), "\r\n ")))
		},

		"sun/nio/ch/WindowsAsynchronousSocketChannelImpl.connect0(JZLjava/net/InetAddress;IJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			x, ok := addressOf(t, a.Ref(3))
			if !ok {
				return 0
			}
			s := windows.Handle(uint64(a.Long(0)))
			var err error
			t.Block(func() { err = windows.Connect(s, sockaddr(x, int(a.Int(4)), a.Bool(2) && hasIPv6 && x.Is6())) })
			switch err {
			case nil:
				return 0
			case windows.WSAEWOULDBLOCK:
				return vm.Int(ioUnavailable)
			case windows.WSAEINTR:
				return vm.Int(ioInterrupted)
			}
			if err != nil {
				return socketError(t, err, "connect")
			}
			return 0
		},
		"sun/nio/ch/WindowsAsynchronousSocketChannelImpl.updateConnectContext(J)V": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},
		"sun/nio/ch/WindowsAsynchronousSocketChannelImpl.read0(JIJJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			return sendOverlapped(t, a, false)
		},
		"sun/nio/ch/WindowsAsynchronousSocketChannelImpl.write0(JIJJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			return sendOverlapped(t, a, true)
		},
		"sun/nio/ch/WindowsAsynchronousSocketChannelImpl.shutdown0(JI)V": func(t *vm.Thread, a vm.Args) uint64 {
			if err := windows.Shutdown(windows.Handle(uint64(a.Long(0))), int(a.Int(2))); err != nil {
				return socketError(t, err, "connect")
			}
			return 0
		},
		"sun/nio/ch/WindowsAsynchronousSocketChannelImpl.closesocket0(J)V": func(t *vm.Thread, a vm.Args) uint64 {
			if err := winCall(t, func() error { return windows.Closesocket(windows.Handle(uint64(a.Long(0)))) }); err != nil {
				return failed(t, err)
			}
			return 0
		},

		"sun/nio/ch/WindowsAsynchronousServerSocketChannelImpl.accept0(JJJJ)I": func(*vm.Thread, vm.Args) uint64 {
			return vm.Int(ioUnavailable)
		},
		"sun/nio/ch/WindowsAsynchronousServerSocketChannelImpl.updateAcceptContext(JJ)V": func(*vm.Thread, vm.Args) uint64 {
			return 0
		},
		"sun/nio/ch/WindowsAsynchronousServerSocketChannelImpl.closesocket0(J)V": func(t *vm.Thread, a vm.Args) uint64 {
			if err := winCall(t, func() error { return windows.Closesocket(windows.Handle(uint64(a.Long(0)))) }); err != nil {
				return failed(t, err)
			}
			return 0
		},

		"sun/nio/ch/WindowsAsynchronousFileChannelImpl.readFile(JJIJJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			return transferFile(t, a, true)
		},
		"sun/nio/ch/WindowsAsynchronousFileChannelImpl.writeFile(JJIJJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			return transferFile(t, a, false)
		},
		"sun/nio/ch/WindowsAsynchronousFileChannelImpl.lockFile(JJJZJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			h := windows.Handle(uint64(a.Long(0)))
			flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
			if !a.Bool(6) {
				flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
			}
			ov := windows.Overlapped{Offset: uint32(a.Long(2)), OffsetHigh: uint32(a.Long(2) >> 32)}
			err := winCall(t, func() error {
				return windows.LockFileEx(h, flags, 0, uint32(a.Long(4)), uint32(a.Long(4)>>32), &ov)
			})
			if err == windows.ERROR_LOCK_VIOLATION {
				return vm.Int(-1)
			}
			if err != nil {
				return failed(t, err)
			}
			return 0
		},
	} {
		m.Register(k, f)
	}
}

// transferFile reads or writes one buffer of an asynchronous file at a position.
func transferFile(t *vm.Thread, a vm.Args, read bool) uint64 {
	h := windows.Handle(uint64(a.Long(0)))
	pos, bufs := a.Long(2), wsabufs(t, a.Long(5))
	if len(bufs) == 0 {
		return vm.Int(ioUnavailable)
	}
	var done uint32
	var err error
	t.Block(func() {
		if _, e := seekFile(t, h, pos, windows.FILE_BEGIN); e != nil {
			err = e
			return
		}
		ov := &windows.Overlapped{}
		if read {
			err = windows.ReadFile(h, unsafe.Slice(bufs[0].Buf, bufs[0].Len), &done, ov)
		} else {
			err = windows.WriteFile(h, unsafe.Slice(bufs[0].Buf, bufs[0].Len), &done, ov)
		}
	})
	if err == windows.ERROR_HANDLE_EOF && read {
		return vm.Long(ioEOF)
	}
	if err == windows.ERROR_BROKEN_PIPE && !read {
		err = nil
	}
	if err != nil && err != windows.ERROR_IO_PENDING {
		return failed(t, err)
	}
	return vm.Long(int64(done))
}

// subSelectorPoll runs WSAPoll over the entries of the poll array of the library and puts the
// revents back, so that the selector can tell the keys that are ready.
func subSelectorPoll(t *vm.Thread, a vm.Args) uint64 {
	num := int(a.Int(2))
	if num <= 0 {
		return 0
	}
	base := t.VM.Pointer(a.Long(0))
	revents := t.VM.Ints(a.Ref(4))
	ps := make([]wsapollFd, 0, num)
	idx := make([]int, 0, num)
	for i := 0; i < num; i++ {
		e := unsafe.Add(base, i*8) // the entries are 8 bytes: the fd and the events
		fd := *(*int32)(e)
		if fd < 0 {
			continue
		}
		idx = append(idx, i)
		ps = append(ps, wsapollFd{S: windows.Handle(uintptr(uint32(fd))), Events: *(*int16)(unsafe.Add(e, 4))})
	}
	if len(ps) == 0 {
		return 0
	}
	// The library gives a deadline and a time in nanoseconds; the smaller of the two wins.
	wait := int64(-1)
	if d := a.Long(6); d > 0 {
		wait = (d - time.Now().UnixNano() + 999999) / 1e6
		if wait < 0 {
			wait = 0
		}
	}
	if n := a.Long(8); n > 0 {
		ms := (n + 999999) / 1e6
		if wait < 0 || ms < wait {
			wait = ms
		}
	}
	var err error
	t.Block(func() {
		for {
			step := int(wait)
			if wait > 100 {
				step = 100
			}
			if wait >= 0 && step == 0 {
				_, err = wsPoll(ps, 0)
				return
			}
			var n int
			n, err = wsPoll(ps, step)
			if err == windows.WSAEINTR {
				continue
			}
			if n > 0 || err != nil || wait <= 0 {
				return
			}
			wait -= int64(step)
		}
	})
	if err != nil && err != windows.WSAEINTR {
		return uint64(failed(t, err))
	}
	ready := 0
	for k, i := range idx {
		r := ps[k].Revents
		*(*int16)(unsafe.Add(base, i*8+4)) = r
		if i < len(revents) {
			revents[i] = int32(r)
		}
		if r != 0 {
			ready++
		}
	}
	return uint64(ready)
}
