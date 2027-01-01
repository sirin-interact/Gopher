package native

import (
	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/roma/vm"
)

// registerOptions has the socket options of the module jdk.net.
func registerOptions(m *vm.VM) {
	const c = "jdk/net/LinuxSocketOptions."
	get := func(level, opt int) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			v, err := unix.GetsockoptInt(int(a.Int(0)), level, opt)
			if err != nil {
				return socketError(t, err)
			}
			return vm.Int(int32(v))
		}
	}
	set := func(level, opt int) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			if err := unix.SetsockoptInt(int(a.Int(0)), level, opt, int(a.Int(1))); err != nil {
				return socketError(t, err)
			}
			return 0
		}
	}
	yes := func(*vm.Thread, vm.Args) uint64 { return 1 }
	m.Register(c+"quickAckSupported0()Z", yes)
	m.Register(c+"keepAliveOptionsSupported0()Z", yes)
	m.Register(c+"incomingNapiIdSupported0()Z", yes)
	m.Register(c+"getQuickAck0(I)Z", get(unix.IPPROTO_TCP, unix.TCP_QUICKACK))
	m.Register(c+"setQuickAck0(IZ)V", set(unix.IPPROTO_TCP, unix.TCP_QUICKACK))
	m.Register(c+"getTcpKeepAliveIntvl0(I)I", get(unix.IPPROTO_TCP, unix.TCP_KEEPINTVL))
	m.Register(c+"setTcpKeepAliveIntvl0(II)V", set(unix.IPPROTO_TCP, unix.TCP_KEEPINTVL))
	m.Register(c+"getTcpKeepAliveProbes0(I)I", get(unix.IPPROTO_TCP, unix.TCP_KEEPCNT))
	m.Register(c+"setTcpKeepAliveProbes0(II)V", set(unix.IPPROTO_TCP, unix.TCP_KEEPCNT))
	m.Register(c+"getTcpKeepAliveTime0(I)I", get(unix.IPPROTO_TCP, unix.TCP_KEEPIDLE))
	m.Register(c+"setTcpKeepAliveTime0(II)V", set(unix.IPPROTO_TCP, unix.TCP_KEEPIDLE))
	m.Register(c+"getIncomingNapiId0(I)I", get(unix.SOL_SOCKET, unix.SO_INCOMING_NAPI_ID))
	m.Register(c+"getSoPeerCred0(I)J", func(t *vm.Thread, a vm.Args) uint64 {
		u, err := unix.GetsockoptUcred(int(a.Int(0)), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if err != nil {
			return socketError(t, err)
		}
		return uint64(u.Uid)<<32 | uint64(u.Gid)
	})
	m.Register(c+"getIpDontFragment0(IZ)Z", func(t *vm.Thread, a vm.Args) uint64 {
		v, err := unix.GetsockoptInt(int(a.Int(0)), unix.IPPROTO_IP, unix.IP_MTU_DISCOVER)
		if err != nil {
			return socketError(t, err)
		}
		return vm.Bool(v == unix.IP_PMTUDISC_DO)
	})
	m.Register(c+"setIpDontFragment0(IZZ)V", func(t *vm.Thread, a vm.Args) uint64 {
		v := unix.IP_PMTUDISC_DONT
		if a.Bool(1) {
			v = unix.IP_PMTUDISC_DO
		}
		err := unix.SetsockoptInt(int(a.Int(0)), unix.IPPROTO_IP, unix.IP_MTU_DISCOVER, v)
		if err == nil && a.Bool(2) {
			err = unix.SetsockoptInt(int(a.Int(0)), unix.IPPROTO_IPV6, unix.IPV6_MTU_DISCOVER, v)
		}
		if err != nil {
			return socketError(t, err)
		}
		return 0
	})
}
