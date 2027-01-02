package native

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/roma/vm"
)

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

// registerAddresses has what every system can do in the same way: names, addresses and interfaces.
func registerAddresses(m *vm.VM) {
	null := func(*vm.Thread, vm.Args) uint64 { return 0 }
	one := func(*vm.Thread, vm.Args) uint64 { return 1 }
	for k, f := range map[string]vm.Native{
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
	} {
		m.Register(k, f)
	}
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
