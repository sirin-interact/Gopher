package native

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/roma/vm"
)

// socketError throws what the library promises for an error of a socket.
func socketError(t *vm.Thread, err error) uint64 {
	c := "java/net/SocketException"
	switch {
	case errors.Is(err, unix.ECONNREFUSED), errors.Is(err, unix.ETIMEDOUT), errors.Is(err, unix.ENOTCONN):
		c = "java/net/ConnectException"
	case errors.Is(err, unix.EHOSTUNREACH):
		c = "java/net/NoRouteToHostException"
	case errors.Is(err, unix.EADDRINUSE), errors.Is(err, unix.EADDRNOTAVAIL), errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
		c = "java/net/BindException"
	case errors.Is(err, unix.EPROTO):
		c = "java/net/ProtocolException"
	}
	t.Throw(c, reason(err))
	return 0
}

// addressOf reads a java.net.InetAddress, null being the address for all interfaces.
func addressOf(t *vm.Thread, r vm.Ref) (netip.Addr, bool) {
	if r == 0 {
		return netip.IPv4Unspecified(), true
	}
	b := vm.Ref(t.CallVirtual(r, "getAddress", "()[B"))
	if t.Exception() != 0 || b == 0 {
		return netip.Addr{}, false
	}
	a, ok := netip.AddrFromSlice(t.VM.Bytes(b))
	if ok && a.Is6() {
		if n := int32(t.CallVirtual(r, "getScopeId", "()I")); n > 0 {
			a = a.WithZone(strconv.Itoa(int(n)))
		}
		t.Catch()
	}
	return a, ok
}

func sockaddr(a netip.Addr, port int, v6 bool) unix.Sockaddr {
	if !v6 {
		return &unix.SockaddrInet4{Port: port, Addr: a.Unmap().As4()}
	}
	s := &unix.SockaddrInet6{Port: port, Addr: a.As16()}
	if a == netip.IPv4Unspecified() {
		s.Addr = netip.IPv6Unspecified().As16()
	}
	if z, err := strconv.Atoi(a.Zone()); err == nil {
		s.ZoneId = uint32(z)
	}
	return s
}

func newAddress(t *vm.Thread, a netip.Addr, host string) vm.Ref {
	zone, _ := strconv.Atoi(a.Zone())
	a = a.Unmap().WithZone("")
	b := newBytes(t, a.AsSlice())
	h := newText(t, host)
	if a.Is4() {
		return t.Construct(t.LoadClass(t.VM.Boot, "java/net/Inet4Address"), "(Ljava/lang/String;[B)V", uint64(h), uint64(b))
	}
	if zone == 0 {
		zone = -1
	}
	return t.Construct(t.LoadClass(t.VM.Boot, "java/net/Inet6Address"), "(Ljava/lang/String;[BI)V", uint64(h), uint64(b), vm.Int(int32(zone)))
}

func fromSockaddr(s unix.Sockaddr) (netip.Addr, int) {
	switch s := s.(type) {
	case *unix.SockaddrInet4:
		return netip.AddrFrom4(s.Addr), s.Port
	case *unix.SockaddrInet6:
		a := netip.AddrFrom16(s.Addr)
		if s.ZoneId != 0 && !a.Is4In6() {
			a = a.WithZone(strconv.Itoa(int(s.ZoneId)))
		}
		return a, s.Port
	}
	return netip.IPv4Unspecified(), 0
}

func setRawFD(t *vm.Thread, d vm.Ref, fd int) {
	t.VM.SetInt(d, t.VM.ClassOf(d).FindField("fd", "I").Offset, int32(fd))
}

var hasIPv6 = func() bool {
	fd, err := unix.Socket(unix.AF_INET6, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return false
	}
	unix.Close(fd)
	b, err := os.ReadFile("/proc/net/if_inet6")
	return err == nil && len(b) > 0
}()

func registerNet(m *vm.VM) {
	registerOptions(m)
	null := func(*vm.Thread, vm.Args) uint64 { return 0 }
	one := func(*vm.Thread, vm.Args) uint64 { return 1 }
	value := func(v int) vm.Native { return func(*vm.Thread, vm.Args) uint64 { return vm.Int(int32(v)) } }
	fd := func(t *vm.Thread, a vm.Args, i int) int { return rawFD(t, a.Ref(i)) }
	check := func(f func(t *vm.Thread, a vm.Args) error) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			if err := f(t, a); err != nil && t.Exception() == 0 {
				return socketError(t, err)
			}
			return 0
		}
	}
	name := func(get func(int) (unix.Sockaddr, error), port bool) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			s, err := get(fd(t, a, 0))
			if err != nil {
				return socketError(t, err)
			}
			x, p := fromSockaddr(s)
			if port {
				return uint64(p)
			}
			return uint64(newAddress(t, x, ""))
		}
	}
	accept := func(t *vm.Thread, from int) (n int, s unix.Sockaddr, err error) {
		t.Block(func() {
			for {
				n, s, err = unix.Accept4(from, unix.SOCK_CLOEXEC)
				if err != unix.ECONNABORTED {
					return
				}
			}
		})
		return n, s, err
	}
	connect := func(t *vm.Thread, fd int, s unix.Sockaddr) uint64 {
		var err error
		t.Block(func() { err = unix.Connect(fd, s) })
		switch err {
		case nil:
			return 1
		case unix.EINPROGRESS, unix.EAGAIN:
			return vm.Int(ioUnavailable)
		case unix.EINTR:
			return vm.Int(ioInterrupted)
		}
		return socketError(t, err)
	}
	poll := func(t *vm.Thread, fd int, events int16, ms int64) (int16, error) {
		p := []unix.PollFd{{Fd: int32(fd), Events: events}}
		var err error
		t.Block(func() { _, err = unix.Poll(p, int(min(ms, 1<<31-1))) })
		if err == unix.EINTR {
			return 0, nil
		}
		return p[0].Revents, err
	}
	const n = "sun/nio/ch/Net."
	for k, f := range map[string]vm.Native{
		n + "initIDs()V":                                null,
		n + "pollinValue()S":                            value(unix.POLLIN),
		n + "polloutValue()S":                           value(unix.POLLOUT),
		n + "pollerrValue()S":                           value(unix.POLLERR),
		n + "pollhupValue()S":                           value(unix.POLLHUP),
		n + "pollnvalValue()S":                          value(unix.POLLNVAL),
		n + "pollconnValue()S":                          value(unix.POLLOUT),
		n + "isIPv6Available0()Z":                       func(*vm.Thread, vm.Args) uint64 { return vm.Bool(hasIPv6) },
		n + "isReusePortAvailable0()Z":                  one,
		n + "isExclusiveBindAvailable()I":               value(-1),
		n + "canIPv6SocketJoinIPv4Group0()Z":            one,
		n + "canJoin6WithIPv4Group0()Z":                 null,
		n + "canUseIPv6OptionsWithIPv4LocalAddress0()Z": one,
		n + "shouldSetBothIPv4AndIPv6Options0()Z":       one,
		n + "shouldShutdownWriteBeforeClose0()Z":        null,
		n + "socket0(ZZZZ)I": func(t *vm.Thread, a vm.Args) uint64 {
			family, kind := unix.AF_INET, unix.SOCK_DGRAM
			v6 := a.Bool(0) && hasIPv6
			if v6 {
				family = unix.AF_INET6
			}
			if a.Bool(1) {
				kind = unix.SOCK_STREAM
			}
			s, err := unix.Socket(family, kind|unix.SOCK_CLOEXEC, 0)
			if err != nil {
				return socketError(t, err)
			}
			if v6 {
				unix.SetsockoptInt(s, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, 0)
				if kind == unix.SOCK_DGRAM {
					unix.SetsockoptInt(s, unix.IPPROTO_IPV6, unix.IPV6_MULTICAST_HOPS, 1)
				}
			}
			if a.Bool(2) {
				unix.SetsockoptInt(s, unix.SOL_SOCKET, unix.SO_REUSEADDR, 1)
			}
			return uint64(s)
		},
		n + "bind0(Ljava/io/FileDescriptor;ZZLjava/net/InetAddress;I)V": check(func(t *vm.Thread, a vm.Args) error {
			x, ok := addressOf(t, a.Ref(3))
			if !ok {
				return unix.EINVAL
			}
			return unix.Bind(fd(t, a, 0), sockaddr(x, int(a.Int(4)), a.Bool(1) && hasIPv6))
		}),
		n + "listen(Ljava/io/FileDescriptor;I)V": check(func(t *vm.Thread, a vm.Args) error { return unix.Listen(fd(t, a, 0), int(a.Int(1))) }),
		n + "connect0(ZLjava/io/FileDescriptor;Ljava/net/InetAddress;I)I": func(t *vm.Thread, a vm.Args) uint64 {
			x, ok := addressOf(t, a.Ref(2))
			if !ok {
				return 0
			}
			return connect(t, fd(t, a, 1), sockaddr(x, int(a.Int(3)), a.Bool(0) && hasIPv6))
		},
		n + "accept(Ljava/io/FileDescriptor;Ljava/io/FileDescriptor;[Ljava/net/InetSocketAddress;)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, from, err := accept(t, fd(t, a, 0))
			switch err {
			case nil:
			case unix.EAGAIN:
				return vm.Int(ioUnavailable)
			case unix.EINTR:
				return vm.Int(ioInterrupted)
			default:
				return socketError(t, err)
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
		n + "shutdown(Ljava/io/FileDescriptor;I)V": check(func(t *vm.Thread, a vm.Args) error {
			if err := unix.Shutdown(fd(t, a, 0), int(a.Int(1))); err != unix.ENOTCONN {
				return err
			}
			return nil
		}),
		n + "localPort(Ljava/io/FileDescriptor;)I":                              name(unix.Getsockname, true),
		n + "localInetAddress(Ljava/io/FileDescriptor;)Ljava/net/InetAddress;":  name(unix.Getsockname, false),
		n + "remotePort(Ljava/io/FileDescriptor;)I":                             name(unix.Getpeername, true),
		n + "remoteInetAddress(Ljava/io/FileDescriptor;)Ljava/net/InetAddress;": name(unix.Getpeername, false),
		n + "getIntOption0(Ljava/io/FileDescriptor;ZII)I": func(t *vm.Thread, a vm.Args) uint64 {
			level, opt := int(a.Int(2)), int(a.Int(3))
			if level == unix.SOL_SOCKET && opt == unix.SO_LINGER {
				l, err := getLinger(fd(t, a, 0))
				if err != nil {
					return socketError(t, err)
				}
				if l.Onoff == 0 {
					return vm.Int(-1)
				}
				return vm.Int(l.Linger)
			}
			v, err := unix.GetsockoptInt(fd(t, a, 0), level, opt)
			if err != nil {
				return socketError(t, err)
			}
			if a.Bool(1) && level == unix.SOL_SOCKET && (opt == unix.SO_SNDBUF || opt == unix.SO_RCVBUF) {
				v /= 2 // the system counts its own part as well
			}
			return vm.Int(int32(v))
		},
		n + "setIntOption0(Ljava/io/FileDescriptor;ZIIIZ)V": check(func(t *vm.Thread, a vm.Args) error {
			s, level, opt, v := fd(t, a, 0), int(a.Int(2)), int(a.Int(3)), int(a.Int(4))
			if level == unix.SOL_SOCKET && opt == unix.SO_LINGER {
				l := &unix.Linger{}
				if v >= 0 {
					l.Onoff, l.Linger = 1, int32(v)
				}
				return unix.SetsockoptLinger(s, level, opt, l)
			}
			err := unix.SetsockoptInt(s, level, opt, v)
			if level == unix.IPPROTO_IPV6 && opt == unix.IPV6_TCLASS && a.Bool(5) {
				unix.SetsockoptInt(s, unix.IPPROTO_IP, unix.IP_TOS, v)
			}
			return err
		}),
		n + "poll(Ljava/io/FileDescriptor;IJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			r, err := poll(t, fd(t, a, 0), int16(a.Int(1)), a.Long(2))
			if err != nil {
				return socketError(t, err)
			}
			return vm.Int(int32(r))
		},
		n + "pollConnect(Ljava/io/FileDescriptor;J)Z": func(t *vm.Thread, a vm.Args) uint64 {
			r, err := poll(t, fd(t, a, 0), unix.POLLOUT, a.Long(1))
			if err == nil && r != 0 {
				var e int
				if e, err = unix.GetsockoptInt(fd(t, a, 0), unix.SOL_SOCKET, unix.SO_ERROR); err == nil && e != 0 {
					err = unix.Errno(e)
				}
			}
			if err != nil {
				return socketError(t, err)
			}
			return vm.Bool(r != 0)
		},
		n + "available(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			v, err := unix.IoctlGetInt(fd(t, a, 0), fionread)
			if err != nil {
				return socketError(t, err)
			}
			return vm.Int(int32(v))
		},
		n + "sendOOB(Ljava/io/FileDescriptor;B)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, b := fd(t, a, 0), []byte{byte(a.Int(1))}
			var err error
			t.Block(func() { err = unix.Send(s, b, unix.MSG_OOB) })
			return count(t, 1, err, false)
		},
		n + "discardOOB(Ljava/io/FileDescriptor;)Z": null,
		n + "joinOrDrop4(ZLjava/io/FileDescriptor;III)I": func(t *vm.Thread, a vm.Args) uint64 {
			r := &unix.IPMreq{}
			putBE(r.Multiaddr[:], uint32(a.Int(2)))
			putBE(r.Interface[:], uint32(a.Int(3)))
			opt := unix.IP_DROP_MEMBERSHIP
			if a.Bool(0) {
				opt = unix.IP_ADD_MEMBERSHIP
			}
			if a.Int(4) != 0 {
				return vm.Int(ioUnavailable) // no lists of sources
			}
			if err := unix.SetsockoptIPMreq(fd(t, a, 1), unix.IPPROTO_IP, opt, r); err != nil {
				return socketError(t, err)
			}
			return 0
		},
		n + "joinOrDrop6(ZLjava/io/FileDescriptor;[BI[B)I": func(t *vm.Thread, a vm.Args) uint64 {
			if a.Ref(4) != 0 {
				return vm.Int(ioUnavailable)
			}
			r := &unix.IPv6Mreq{Interface: uint32(a.Int(3))}
			copy(r.Multiaddr[:], t.VM.Bytes(a.Ref(2)))
			opt := unix.IPV6_LEAVE_GROUP
			if a.Bool(0) {
				opt = unix.IPV6_JOIN_GROUP
			}
			if err := unix.SetsockoptIPv6Mreq(fd(t, a, 1), unix.IPPROTO_IPV6, opt, r); err != nil {
				return socketError(t, err)
			}
			return 0
		},
		n + "blockOrUnblock4(ZLjava/io/FileDescriptor;III)I":   value(ioUnavailable),
		n + "blockOrUnblock6(ZLjava/io/FileDescriptor;[BI[B)I": value(ioUnavailable),
		n + "setInterface4(Ljava/io/FileDescriptor;I)V": check(func(t *vm.Thread, a vm.Args) error {
			var b [4]byte
			putBE(b[:], uint32(a.Int(1)))
			return unix.SetsockoptInet4Addr(fd(t, a, 0), unix.IPPROTO_IP, unix.IP_MULTICAST_IF, b)
		}),
		n + "getInterface4(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			b, err := unix.GetsockoptInet4Addr(fd(t, a, 0), unix.IPPROTO_IP, unix.IP_MULTICAST_IF)
			if err != nil {
				return socketError(t, err)
			}
			return uint64(b[0])<<24 | uint64(b[1])<<16 | uint64(b[2])<<8 | uint64(b[3])
		},
		n + "setInterface6(Ljava/io/FileDescriptor;I)V": check(func(t *vm.Thread, a vm.Args) error {
			return unix.SetsockoptInt(fd(t, a, 0), unix.IPPROTO_IPV6, unix.IPV6_MULTICAST_IF, int(a.Int(1)))
		}),
		n + "getInterface6(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			v, err := unix.GetsockoptInt(fd(t, a, 0), unix.IPPROTO_IPV6, unix.IPV6_MULTICAST_IF)
			if err != nil {
				return socketError(t, err)
			}
			return vm.Int(int32(v))
		},

		"sun/nio/ch/EPoll.eventSize()I":    value(int(unsafe.Sizeof(unix.EpollEvent{}))),
		"sun/nio/ch/EPoll.eventsOffset()I": value(int(unsafe.Offsetof(unix.EpollEvent{}.Events))),
		"sun/nio/ch/EPoll.dataOffset()I":   value(int(unsafe.Offsetof(unix.EpollEvent{}.Fd))),
		"sun/nio/ch/EPoll.create()I": func(t *vm.Thread, _ vm.Args) uint64 {
			s, err := unix.EpollCreate1(unix.EPOLL_CLOEXEC)
			if err != nil {
				return failed(t, err)
			}
			return uint64(s)
		},
		"sun/nio/ch/EPoll.ctl(IIII)I": func(_ *vm.Thread, a vm.Args) uint64 {
			var n unix.Errno
			if errors.As(unix.EpollCtl(int(a.Int(0)), int(a.Int(1)), int(a.Int(2)), &unix.EpollEvent{Events: uint32(a.Int(3)), Fd: a.Int(2)}), &n) {
				return uint64(n)
			}
			return 0
		},
		"sun/nio/ch/EPoll.wait(IJII)I": func(t *vm.Thread, a vm.Args) uint64 {
			ev := unsafe.Slice((*unix.EpollEvent)(t.VM.Pointer(a.Long(1))), a.Int(3))
			var n int
			var err error
			t.Block(func() { n, err = unix.EpollWait(int(a.Int(0)), ev, int(a.Int(4))) })
			if err == unix.EINTR {
				return vm.Int(ioInterrupted)
			}
			if err != nil {
				return failed(t, err)
			}
			return uint64(n)
		},
		"sun/nio/ch/EventFD.eventfd0()I": func(t *vm.Thread, _ vm.Args) uint64 {
			s, err := unix.Eventfd(0, unix.EFD_CLOEXEC)
			if err != nil {
				return failed(t, err)
			}
			return uint64(s)
		},
		"sun/nio/ch/EventFD.set0(I)I": func(t *vm.Thread, a vm.Args) uint64 {
			return writeFrom(t, int(a.Int(0)), []byte{1, 0, 0, 0, 0, 0, 0, 0})
		},
		"sun/nio/ch/PollSelectorImpl.poll(JII)I": func(t *vm.Thread, a vm.Args) uint64 {
			p := unsafe.Slice((*unix.PollFd)(t.VM.Pointer(a.Long(0))), a.Int(2))
			var n int
			var err error
			t.Block(func() { n, err = unix.Poll(p, int(a.Int(3))) })
			if err == unix.EINTR {
				return vm.Int(ioInterrupted)
			}
			if err != nil {
				return failed(t, err)
			}
			return uint64(n)
		},

		"sun/nio/ch/SocketDispatcher.read0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			return readInto(t, fd(t, a, 0), memory(t, 0, a.Long(1), int64(a.Int(3))))
		},
		"sun/nio/ch/SocketDispatcher.write0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			return writeFrom(t, fd(t, a, 0), memory(t, 0, a.Long(1), int64(a.Int(3))))
		},
		"sun/nio/ch/SocketDispatcher.readv0(Ljava/io/FileDescriptor;JI)J":  readv,
		"sun/nio/ch/SocketDispatcher.writev0(Ljava/io/FileDescriptor;JI)J": writev,
		"sun/nio/ch/DatagramDispatcher.read0(Ljava/io/FileDescriptor;JI)I": datagramRead,
		"sun/nio/ch/DatagramDispatcher.write0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			return writeFrom(t, fd(t, a, 0), memory(t, 0, a.Long(1), int64(a.Int(3))))
		},
		"sun/nio/ch/DatagramDispatcher.readv0(Ljava/io/FileDescriptor;JI)J":  readv,
		"sun/nio/ch/DatagramDispatcher.writev0(Ljava/io/FileDescriptor;JI)J": writev,
		"sun/nio/ch/DatagramDispatcher.dup0(Ljava/io/FileDescriptor;Ljava/io/FileDescriptor;)V": check(func(t *vm.Thread, a vm.Args) error {
			return unix.Dup3(fd(t, a, 0), fd(t, a, 1), unix.O_CLOEXEC)
		}),
		"sun/nio/ch/DatagramChannelImpl.disconnect0(Ljava/io/FileDescriptor;Z)V": check(func(t *vm.Thread, a vm.Args) error {
			s := [16]byte{} // AF_UNSPEC
			_, _, e := unix.Syscall(unix.SYS_CONNECT, uintptr(fd(t, a, 0)), uintptr(unsafe.Pointer(&s)), 16)
			if e != 0 {
				return e
			}
			return nil
		}),
		"sun/nio/ch/DatagramChannelImpl.receive0(Ljava/io/FileDescriptor;JIJZ)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, b, from := fd(t, a, 0), memory(t, 0, a.Long(1), int64(a.Int(3))), a.Long(4)
			size := uint32(28)
			var n uintptr
			var e unix.Errno
			p := uintptr(0)
			if len(b) > 0 {
				p = uintptr(unsafe.Pointer(&b[0]))
			}
			t.Block(func() {
				for {
					n, _, e = unix.Syscall6(unix.SYS_RECVFROM, uintptr(s), p, uintptr(len(b)), 0, uintptr(t.VM.Pointer(from)), uintptr(unsafe.Pointer(&size)))
					if e != unix.ECONNREFUSED || a.Bool(6) {
						return
					}
				}
			})
			if e == unix.ECONNREFUSED {
				t.Throw("java/net/PortUnreachableException", "")
				return 0
			}
			if e != 0 {
				return count(t, 0, e, false)
			}
			return uint64(n)
		},
		"sun/nio/ch/DatagramChannelImpl.send0(Ljava/io/FileDescriptor;JIJI)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, b, to := fd(t, a, 0), memory(t, 0, a.Long(1), int64(a.Int(3))), a.Long(4)
			var n uintptr
			var e unix.Errno
			p := uintptr(0)
			if len(b) > 0 {
				p = uintptr(unsafe.Pointer(&b[0]))
			}
			t.Block(func() {
				n, _, e = unix.Syscall6(unix.SYS_SENDTO, uintptr(s), p, uintptr(len(b)), 0, uintptr(t.VM.Pointer(to)), uintptr(a.Int(6)))
			})
			if e == unix.ECONNREFUSED {
				t.Throw("java/net/PortUnreachableException", "")
				return 0
			}
			if e != 0 {
				return count(t, 0, e, false)
			}
			return uint64(n)
		},

		"sun/nio/ch/NativeSocketAddress.AFINET()I":             value(unix.AF_INET),
		"sun/nio/ch/NativeSocketAddress.AFINET6()I":            value(unix.AF_INET6),
		"sun/nio/ch/NativeSocketAddress.sizeofSockAddr4()I":    value(16),
		"sun/nio/ch/NativeSocketAddress.sizeofSockAddr6()I":    value(28),
		"sun/nio/ch/NativeSocketAddress.sizeofFamily()I":       value(2),
		"sun/nio/ch/NativeSocketAddress.offsetFamily()I":       value(0),
		"sun/nio/ch/NativeSocketAddress.offsetSin4Port()I":     value(2),
		"sun/nio/ch/NativeSocketAddress.offsetSin4Addr()I":     value(4),
		"sun/nio/ch/NativeSocketAddress.offsetSin6Port()I":     value(2),
		"sun/nio/ch/NativeSocketAddress.offsetSin6FlowInfo()I": value(4),
		"sun/nio/ch/NativeSocketAddress.offsetSin6Addr()I":     value(8),
		"sun/nio/ch/NativeSocketAddress.offsetSin6ScopeId()I":  value(24),

		"sun/nio/ch/UnixDomainSockets.init()Z": one,
		"sun/nio/ch/UnixDomainSockets.socket0()I": func(t *vm.Thread, _ vm.Args) uint64 {
			s, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
			if err != nil {
				return socketError(t, err)
			}
			return uint64(s)
		},
		"sun/nio/ch/UnixDomainSockets.bind0(Ljava/io/FileDescriptor;[B)V": check(func(t *vm.Thread, a vm.Args) error {
			return unix.Bind(fd(t, a, 0), &unix.SockaddrUnix{Name: string(t.VM.Bytes(a.Ref(1)))})
		}),
		"sun/nio/ch/UnixDomainSockets.connect0(Ljava/io/FileDescriptor;[B)I": func(t *vm.Thread, a vm.Args) uint64 {
			return connect(t, fd(t, a, 0), &unix.SockaddrUnix{Name: string(t.VM.Bytes(a.Ref(1)))})
		},
		"sun/nio/ch/UnixDomainSockets.accept0(Ljava/io/FileDescriptor;Ljava/io/FileDescriptor;[Ljava/lang/Object;)I": func(t *vm.Thread, a vm.Args) uint64 {
			s, from, err := accept(t, fd(t, a, 0))
			if err == unix.EAGAIN {
				return vm.Int(ioUnavailable)
			}
			if err == unix.EINTR {
				return vm.Int(ioInterrupted)
			}
			if err != nil {
				return socketError(t, err)
			}
			setRawFD(t, a.Ref(1), s)
			p := ""
			if u, ok := from.(*unix.SockaddrUnix); ok {
				p = u.Name
			}
			t.VM.SetElem(a.Ref(2), 0, newBytes(t, []byte(p)))
			return 1
		},
		"sun/nio/ch/UnixDomainSockets.localAddress0(Ljava/io/FileDescriptor;)[B": func(t *vm.Thread, a vm.Args) uint64 {
			s, err := unix.Getsockname(fd(t, a, 0))
			if err != nil {
				return socketError(t, err)
			}
			if u, ok := s.(*unix.SockaddrUnix); ok {
				return uint64(newBytes(t, []byte(u.Name)))
			}
			return 0
		},
		"sun/nio/ch/UnixAsynchronousSocketChannelImpl.checkConnect(I)V": check(func(_ *vm.Thread, a vm.Args) error {
			e, err := unix.GetsockoptInt(int(a.Int(0)), unix.SOL_SOCKET, unix.SO_ERROR)
			if err == nil && e != 0 {
				err = unix.Errno(e)
			}
			return err
		}),

		"java/net/InetAddress.init()V":                                                           null,
		"java/net/Inet4Address.init()V":                                                          null,
		"java/net/Inet6Address.init()V":                                                          null,
		"java/net/InetAddress.isIPv4Available()Z":                                                one,
		"java/net/InetAddress.isIPv6Supported()Z":                                                func(*vm.Thread, vm.Args) uint64 { return vm.Bool(hasIPv6) },
		"java/net/Inet4AddressImpl.getLocalHostName()Ljava/lang/String;":                         hostname,
		"java/net/Inet6AddressImpl.getLocalHostName()Ljava/lang/String;":                         hostname,
		"java/net/Inet4AddressImpl.lookupAllHostAddr(Ljava/lang/String;)[Ljava/net/InetAddress;": func(t *vm.Thread, a vm.Args) uint64 { return lookup(t, a.Ref(1), 1) },
		// 1 is only IPv4, 2 only IPv6; 4 and 8 say which comes first.
		"java/net/Inet6AddressImpl.lookupAllHostAddr(Ljava/lang/String;I)[Ljava/net/InetAddress;": func(t *vm.Thread, a vm.Args) uint64 { return lookup(t, a.Ref(1), a.Int(2)) },
		"java/net/Inet4AddressImpl.getHostByAddr([B)Ljava/lang/String;":                           hostByAddress,
		"java/net/Inet6AddressImpl.getHostByAddr([B)Ljava/lang/String;":                           hostByAddress,
		"java/net/Inet4AddressImpl.isReachable0([BI[BI)Z":                                         null,
		"java/net/Inet6AddressImpl.isReachable0([BII[BII)Z":                                       null,

		"java/net/NetworkInterface.init()V": null,
		"java/net/NetworkInterface.getAll()[Ljava/net/NetworkInterface;": func(t *vm.Thread, _ vm.Args) uint64 {
			l, err := net.Interfaces()
			if err != nil || len(l) == 0 {
				return 0
			}
			r := t.NewArray(t.VM.ArrayOf(t.LoadClass(t.VM.Boot, "java/net/NetworkInterface")), len(l))
			for i := range l {
				e := newInterface(t, &l[i])
				if e == 0 || r == 0 {
					return 0
				}
				t.VM.SetElem(r, i, e)
			}
			return uint64(r)
		},
		"java/net/NetworkInterface.getByIndex0(I)Ljava/net/NetworkInterface;": func(t *vm.Thread, a vm.Args) uint64 {
			i, err := net.InterfaceByIndex(int(a.Int(0)))
			if err != nil {
				return 0
			}
			return uint64(newInterface(t, i))
		},
		"java/net/NetworkInterface.getByName0(Ljava/lang/String;)Ljava/net/NetworkInterface;": func(t *vm.Thread, a vm.Args) uint64 {
			i, err := net.InterfaceByName(t.VM.Text(a.Ref(0)))
			if err != nil {
				return 0
			}
			return uint64(newInterface(t, i))
		},
		"java/net/NetworkInterface.getByInetAddress0(Ljava/net/InetAddress;)Ljava/net/NetworkInterface;": func(t *vm.Thread, a vm.Args) uint64 {
			if i := interfaceOf(t, a.Ref(0)); i != nil {
				return uint64(newInterface(t, i))
			}
			return 0
		},
		"java/net/NetworkInterface.boundInetAddress0(Ljava/net/InetAddress;)Z": func(t *vm.Thread, a vm.Args) uint64 { return vm.Bool(interfaceOf(t, a.Ref(0)) != nil) },
		"java/net/NetworkInterface.isUp0(Ljava/lang/String;I)Z":                interfaceFlag(net.FlagUp),
		"java/net/NetworkInterface.isLoopback0(Ljava/lang/String;I)Z":          interfaceFlag(net.FlagLoopback),
		"java/net/NetworkInterface.isP2P0(Ljava/lang/String;I)Z":               interfaceFlag(net.FlagPointToPoint),
		"java/net/NetworkInterface.supportsMulticast0(Ljava/lang/String;I)Z":   interfaceFlag(net.FlagMulticast),
		"java/net/NetworkInterface.getMTU0(Ljava/lang/String;I)I": func(_ *vm.Thread, a vm.Args) uint64 {
			if i, err := net.InterfaceByIndex(int(a.Int(1))); err == nil {
				return uint64(i.MTU)
			}
			return 0
		},
		"java/net/NetworkInterface.getMacAddr0([BLjava/lang/String;I)[B": func(t *vm.Thread, a vm.Args) uint64 {
			i, err := net.InterfaceByIndex(int(a.Int(2)))
			if err != nil || len(i.HardwareAddr) == 0 {
				return 0
			}
			return uint64(newBytes(t, i.HardwareAddr))
		},
		"sun/net/PortConfig.getLower0()I":          func(*vm.Thread, vm.Args) uint64 { return portRange(0) },
		"sun/net/PortConfig.getUpper0()I":          func(*vm.Thread, vm.Args) uint64 { return portRange(1) },
		"sun/net/spi/DefaultProxySelector.init()Z": null,
		"sun/net/spi/DefaultProxySelector.getSystemProxies(Ljava/lang/String;Ljava/lang/String;)[Ljava/net/Proxy;": null,
		"sun/net/sdp/SdpSupport.create0()I":                                         unsupported,
		"sun/net/sdp/SdpSupport.convert0(I)V":                                       unsupported,
		"sun/net/dns/ResolverConfigurationImpl.fallbackDomain0()Ljava/lang/String;": null,

		"sun/nio/fs/LinuxWatchService.eventSize()I": value(unix.SizeofInotifyEvent),
		"sun/nio/fs/LinuxWatchService.eventOffsets()[I": func(t *vm.Thread, _ vm.Args) uint64 {
			r := t.NewArray(t.VM.Well.Arrays['I'], 5)
			if r != 0 {
				copy(t.VM.Ints(r), []int32{0, 4, 8, 12, 16})
			}
			return uint64(r)
		},
		"sun/nio/fs/LinuxWatchService.inotifyInit()I": func(t *vm.Thread, _ vm.Args) uint64 {
			s, err := unix.InotifyInit1(unix.IN_CLOEXEC)
			if err != nil {
				return unixError(t, err)
			}
			return uint64(s)
		},
		"sun/nio/fs/LinuxWatchService.inotifyAddWatch(IJI)I": func(t *vm.Thread, a vm.Args) uint64 {
			w, err := unix.InotifyAddWatch(int(a.Int(0)), cstring(t, a.Long(1)), uint32(a.Int(3)))
			if err != nil {
				return unixError(t, err)
			}
			return uint64(w)
		},
		"sun/nio/fs/LinuxWatchService.inotifyRmWatch(II)V": func(t *vm.Thread, a vm.Args) uint64 {
			if _, err := unix.InotifyRmWatch(int(a.Int(0)), uint32(a.Int(1))); err != nil {
				return unixError(t, err)
			}
			return 0
		},
		"sun/nio/fs/LinuxWatchService.configureBlocking(IZ)V": func(t *vm.Thread, a vm.Args) uint64 {
			if err := unix.SetNonblock(int(a.Int(0)), !a.Bool(1)); err != nil {
				return unixError(t, err)
			}
			return 0
		},
		"sun/nio/fs/LinuxWatchService.socketpair([I)V": func(t *vm.Thread, a vm.Args) uint64 {
			p, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
			if err != nil {
				return unixError(t, err)
			}
			l := t.VM.Ints(a.Ref(0))
			l[0], l[1] = int32(p[0]), int32(p[1])
			return 0
		},
		"sun/nio/fs/LinuxWatchService.poll(II)I": func(t *vm.Thread, a vm.Args) uint64 {
			p := []unix.PollFd{{Fd: a.Int(0), Events: unix.POLLIN}, {Fd: a.Int(1), Events: unix.POLLIN}}
			var n int
			var err error
			t.Block(func() { n, err = unix.Poll(p, -1) })
			if err == unix.EINTR {
				return 0
			}
			if err != nil {
				return unixError(t, err)
			}
			return uint64(n)
		},

		"jdk/internal/platform/CgroupMetrics.isUseContainerSupport()Z": one,
		"jdk/internal/platform/CgroupMetrics.isContainerized0()Z":      null,
		"jdk/internal/platform/CgroupMetrics.getTotalMemorySize0()J": func(*vm.Thread, vm.Args) uint64 {
			var s unix.Sysinfo_t
			unix.Sysinfo(&s)
			return uint64(s.Totalram) * uint64(s.Unit)
		},
		"jdk/internal/platform/CgroupMetrics.getTotalSwapSize0()J": func(*vm.Thread, vm.Args) uint64 {
			var s unix.Sysinfo_t
			unix.Sysinfo(&s)
			return uint64(s.Totalswap) * uint64(s.Unit)
		},
		"jdk/internal/vm/ForeignLinkerSupport.isSupported0()Z":  null,
		"jdk/internal/foreign/abi/fallback/LibFallback.init()Z": null,

		"java/lang/ProcessImpl.init()V":                        null,
		"java/lang/ProcessImpl.forkAndExec(I[B[B[BI[BI[B[IZ)I": forkAndExec,
		"java/lang/ProcessHandleImpl.initNative()V":            null,
		"java/lang/ProcessHandleImpl.getCurrentPid0()J":        func(*vm.Thread, vm.Args) uint64 { return uint64(os.Getpid()) },
		"java/lang/ProcessHandleImpl.isAlive0(J)J": func(_ *vm.Thread, a vm.Args) uint64 {
			if unix.Kill(int(a.Long(0)), 0) != nil {
				return vm.Long(-1)
			}
			return 0
		},
		"java/lang/ProcessHandleImpl.parent0(JJ)J": func(_ *vm.Thread, a vm.Args) uint64 {
			if int(a.Long(0)) == os.Getpid() {
				return uint64(os.Getppid())
			}
			return vm.Long(-1)
		},
		"java/lang/ProcessHandleImpl.getProcessPids0(J[J[J[J)I": null,
		"java/lang/ProcessHandleImpl.destroy0(JJZ)Z": func(_ *vm.Thread, a vm.Args) uint64 {
			s := unix.SIGTERM
			if a.Bool(4) {
				s = unix.SIGKILL
			}
			return vm.Bool(unix.Kill(int(a.Long(0)), s) == nil)
		},
		"java/lang/ProcessHandleImpl.waitForProcessExit0(JZ)I": func(t *vm.Thread, a vm.Args) uint64 {
			var s unix.WaitStatus
			pid := int(a.Long(0))
			err := system(t, func() error { _, err := unix.Wait4(pid, &s, 0, nil); return err })
			switch {
			case err != nil:
				return vm.Int(-1)
			case s.Signaled():
				return vm.Int(128 + int32(s.Signal()))
			}
			return vm.Int(int32(s.ExitStatus()))
		},
		"java/lang/ProcessHandleImpl$Info.info0(J)V": null,
	} {
		m.Register(k, f)
	}
	for _, k := range strings.Fields("addressFamily(I)I close0(I)V dup(I)I dup2(II)V inetPeerAddress0(I)Ljava/net/InetAddress; isConnected(I)Z open0(Ljava/lang/String;I)I peerPort0(I)I soType0(I)I unixPeerAddress0(I)[B") {
		m.Register("sun/nio/ch/InheritedChannel."+k, null)
	}
}

func getLinger(fd int) (unix.Linger, error) {
	var l unix.Linger
	n := uint32(unsafe.Sizeof(l))
	_, _, e := unix.Syscall6(unix.SYS_GETSOCKOPT, uintptr(fd), unix.SOL_SOCKET, unix.SO_LINGER, uintptr(unsafe.Pointer(&l)), uintptr(unsafe.Pointer(&n)), 0)
	if e != 0 {
		return l, e
	}
	return l, nil
}

func putBE(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
}

func readv(t *vm.Thread, a vm.Args) uint64 {
	fd, l, n := rawFD(t, a.Ref(0)), pieces(t, a.Long(1), a.Int(3)), 0
	var err error
	t.Block(func() { n, err = unix.Readv(fd, l) })
	return count(t, n, err, true)
}

func writev(t *vm.Thread, a vm.Args) uint64 {
	fd, l, n := rawFD(t, a.Ref(0)), pieces(t, a.Long(1), a.Int(3)), 0
	var err error
	t.Block(func() { n, err = unix.Writev(fd, l) })
	return count(t, n, err, false)
}

func datagramRead(t *vm.Thread, a vm.Args) uint64 {
	fd, b, n := rawFD(t, a.Ref(0)), memory(t, 0, a.Long(1), int64(a.Int(3))), 0
	var err error
	t.Block(func() { n, err = unix.Read(fd, b) })
	if err == unix.ECONNREFUSED {
		t.Throw("java/net/PortUnreachableException", "")
		return 0
	}
	return count(t, n, err, false) // a datagram may be empty
}

func hostname(t *vm.Thread, _ vm.Args) uint64 {
	h, err := os.Hostname()
	if err != nil {
		h = "localhost"
	}
	return uint64(t.NewString(h))
}

func lookup(t *vm.Thread, name vm.Ref, want int32) uint64 {
	if name == 0 {
		t.Throw("java/lang/NullPointerException", "host argument is null")
		return 0
	}
	h := t.VM.Text(name)
	var l []net.IPAddr
	var err error
	t.Block(func() { l, err = net.DefaultResolver.LookupIPAddr(context.Background(), h) })
	var four, six []netip.Addr
	for _, a := range l {
		x, ok := netip.AddrFromSlice(a.IP)
		if !ok {
			continue
		}
		if x = x.Unmap(); x.Is4() {
			four = append(four, x)
		} else {
			if i, e := net.InterfaceByName(a.Zone); e == nil {
				x = x.WithZone(strconv.Itoa(i.Index))
			}
			six = append(six, x)
		}
	}
	all := append(append([]netip.Addr(nil), four...), six...)
	switch {
	case want&1 != 0 && want&2 == 0:
		all = four
	case want&2 != 0 && want&1 == 0:
		all = six
	case want&8 != 0:
		all = append(append([]netip.Addr(nil), six...), four...)
	}
	if len(all) == 0 {
		why := "Name or service not known"
		if d, _ := errors.AsType[*net.DNSError](err); d != nil && (d.IsTemporary || d.IsTimeout) {
			why = "Temporary failure in name resolution"
		}
		t.Throw("java/net/UnknownHostException", h+": "+why)
		return 0
	}
	r := t.NewArray(t.VM.ArrayOf(t.LoadClass(t.VM.Boot, "java/net/InetAddress")), len(all))
	for i, x := range all {
		e := newAddress(t, x, h)
		if e == 0 || r == 0 {
			return 0
		}
		t.VM.SetElem(r, i, e)
	}
	return uint64(r)
}

func hostByAddress(t *vm.Thread, a vm.Args) uint64 {
	x, ok := netip.AddrFromSlice(t.VM.Bytes(a.Ref(1)))
	var l []string
	if ok {
		t.Block(func() { l, _ = net.DefaultResolver.LookupAddr(context.Background(), x.Unmap().String()) })
	}
	if len(l) == 0 {
		t.Throw("java/net/UnknownHostException", "")
		return 0
	}
	return uint64(t.NewString(strings.TrimSuffix(l[0], ".")))
}

func newInterface(t *vm.Thread, i *net.Interface) vm.Ref {
	m := t.VM
	c := t.LoadClass(m.Boot, "java/net/NetworkInterface")
	b := t.LoadClass(m.Boot, "java/net/InterfaceAddress")
	if c == nil || b == nil || !t.Link(b) {
		return 0
	}
	var l []net.Addr
	t.Block(func() { l, _ = i.Addrs() })
	var addrs []vm.Ref
	var nets []*net.IPNet
	for _, a := range l {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		x, _ := netip.AddrFromSlice(n.IP)
		if x = x.Unmap(); x.Is6() && x.IsLinkLocalUnicast() {
			x = x.WithZone(strconv.Itoa(i.Index))
		}
		r := newAddress(t, x, "")
		if r == 0 {
			return 0
		}
		addrs, nets = append(addrs, r), append(nets, n)
	}
	list := t.NewArray(m.ArrayOf(t.LoadClass(m.Boot, "java/net/InetAddress")), len(addrs))
	bindings := t.NewArray(m.ArrayOf(b), len(addrs))
	children := t.NewArray(m.ArrayOf(c), 0)
	if list == 0 || bindings == 0 || children == 0 {
		return 0
	}
	for k, r := range addrs {
		m.SetElem(list, k, r)
		e := t.New(b)
		if e == 0 {
			return 0
		}
		ones, size := nets[k].Mask.Size()
		m.SetRef(e, b.FindField("address", "Ljava/net/InetAddress;").Offset, r)
		m.SetShort(e, b.FindField("maskLength", "S").Offset, int16(ones))
		if v4 := nets[k].IP.To4(); v4 != nil && i.Flags&net.FlagBroadcast != 0 && size == 32 {
			x := [4]byte(v4)
			for j := range x {
				x[j] |= ^nets[k].Mask[j]
			}
			m.SetRef(e, b.FindField("broadcast", "Ljava/net/Inet4Address;").Offset, newAddress(t, netip.AddrFrom4(x), ""))
		}
		m.SetElem(bindings, k, e)
	}
	r := t.Construct(c, "(Ljava/lang/String;I[Ljava/net/InetAddress;)V", uint64(t.NewString(i.Name)), uint64(i.Index), uint64(list))
	if r == 0 {
		return 0
	}
	m.SetRef(r, c.FindField("displayName", "Ljava/lang/String;").Offset, t.NewString(i.Name))
	m.SetRef(r, c.FindField("bindings", "[Ljava/net/InterfaceAddress;").Offset, bindings)
	m.SetRef(r, c.FindField("childs", "[Ljava/net/NetworkInterface;").Offset, children)
	return r
}

func interfaceOf(t *vm.Thread, r vm.Ref) *net.Interface {
	x, ok := addressOf(t, r)
	if !ok {
		return nil
	}
	l, _ := net.Interfaces()
	for i := range l {
		a, _ := l[i].Addrs()
		for _, e := range a {
			if n, ok := e.(*net.IPNet); ok {
				if y, ok := netip.AddrFromSlice(n.IP); ok && y.Unmap() == x.Unmap().WithZone("") {
					return &l[i]
				}
			}
		}
	}
	return nil
}

func interfaceFlag(f net.Flags) vm.Native {
	return func(_ *vm.Thread, a vm.Args) uint64 {
		i, err := net.InterfaceByIndex(int(a.Int(1)))
		return vm.Bool(err == nil && i.Flags&f != 0)
	}
}

func portRange(i int) uint64 {
	b, err := os.ReadFile("/proc/sys/net/ipv4/ip_local_port_range")
	if l := strings.Fields(string(b)); err == nil && len(l) == 2 {
		if n, err := strconv.Atoi(l[i]); err == nil {
			return uint64(n)
		}
	}
	return vm.Int(-1)
}

// forkAndExec starts a program. Texts end with zeros. Where fds has -1, the program gets a pipe, whose other end takes that place.
func forkAndExec(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	text := func(r vm.Ref) string {
		if r == 0 {
			return ""
		}
		s, _, _ := strings.Cut(string(m.Bytes(r)), "\x00")
		return s
	}
	block := func(r vm.Ref) []string {
		if r == 0 {
			return nil
		}
		s := strings.TrimSuffix(string(m.Bytes(r)), "\x00")
		if s == "" {
			return nil
		}
		return strings.Split(s, "\x00")
	}
	prog := text(a.Ref(3))
	args := append([]string{prog}, block(a.Ref(4))...)
	env := os.Environ()
	if a.Ref(6) != 0 {
		env = append([]string{}, block(a.Ref(6))...)
	}
	fds := m.Ints(a.Ref(9))
	var files [3]uintptr
	var ours, theirs []int
	done := func(l []int) {
		for _, f := range l {
			unix.Close(f)
		}
	}
	for i := range files {
		if fds[i] != -1 {
			files[i] = uintptr(fds[i])
			continue
		}
		if i == 2 && a.Bool(10) {
			files[2] = files[1]
			continue
		}
		var p [2]int
		if err := unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
			done(ours)
			done(theirs)
			return failed(t, err)
		}
		theirs, ours = append(theirs, p[min(i, 1)]), append(ours, p[1-min(i, 1)])
		files[i] = uintptr(p[min(i, 1)])
		fds[i] = int32(p[1-min(i, 1)])
	}
	if a.Bool(10) {
		files[2] = files[1]
	}
	path := prog
	if !strings.Contains(prog, "/") {
		for _, d := range strings.Split(os.Getenv("PATH"), ":") {
			if p := d + "/" + prog; unix.Access(p, unix.X_OK) == nil {
				path = p
				break
			}
		}
	}
	var pid int
	var err error
	dir := text(a.Ref(8))
	t.Block(func() {
		pid, err = syscall.ForkExec(path, args, &syscall.ProcAttr{Dir: dir, Env: env, Files: files[:]})
	})
	done(theirs)
	if err != nil {
		done(ours)
		n := unix.ENOENT
		errors.As(err, &n)
		t.Throw("java/io/IOException", "Exec failed, error: "+strconv.Itoa(int(n))+" ("+reason(err)+") ")
		return 0
	}
	return uint64(pid)
}
