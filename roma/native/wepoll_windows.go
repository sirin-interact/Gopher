package native

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sirin-interact/gopher/roma/vm"
)

// The selectors of the library use something like epoll on Windows, for which it has a library of its own in C. Here it is WSAPoll.

const (
	weIn      = 0x1 // as WEPoll has them
	weOut     = 0x4
	weErr     = 0x8
	weHup     = 0x10
	weOneShot = -1 << 31

	weSize, weData, weEvents = 16, 8, 0 // of an event in memory
)

// wePoll is a set of sockets and the events that are wanted of each.
type wePoll struct {
	mu      sync.Mutex
	sockets []weSocket
	waiting int
	wake    windows.Handle // sends to itself what ends a wait, when the set is changed meanwhile
}

type weSocket struct {
	s      windows.Handle
	events int32 // 0 after a one-shot event has come
}

var (
	wePolls  sync.Map // by number
	weNumber int64
	weMutex  sync.Mutex
)

func wePollCreate() (int64, error) {
	s, err := windows.Socket(windows.AF_INET, windows.SOCK_DGRAM, 0)
	if err != nil {
		return 0, err
	}
	err = windows.Bind(s, &windows.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}})
	if err == nil {
		var a windows.Sockaddr
		if a, err = windows.Getsockname(s); err == nil {
			err = windows.Connect(s, a)
		}
	}
	if err != nil {
		windows.Closesocket(s)
		return 0, err
	}
	weMutex.Lock()
	defer weMutex.Unlock()
	weNumber++
	wePolls.Store(weNumber, &wePoll{wake: s})
	return weNumber, nil
}

func wePollFind(id int64) *wePoll {
	p, _ := wePolls.Load(id)
	s, _ := p.(*wePoll)
	return s
}

func wePollClose(id int64) {
	if p := wePollFind(id); p != nil {
		wePolls.Delete(id)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.changed()
		windows.Closesocket(p.wake)
		p.wake = windows.InvalidHandle
	}
}

// changed lets those who wait look at the set again. mu is held.
func (p *wePoll) changed() {
	if p.waiting > 0 {
		windows.Sendto(p.wake, []byte{1}, 0, nil)
	}
}

// wePollCtl adds, changes or removes a socket: 1, 2 and 3. It returns an error of the system or 0.
func wePollCtl(id int64, how int32, s windows.Handle, events int32) int32 {
	p := wePollFind(id)
	if p == nil {
		return int32(windows.ERROR_INVALID_HANDLE)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	at := -1
	for i := range p.sockets {
		if p.sockets[i].s == s {
			at = i
		}
	}
	switch {
	case how == 1 && at >= 0:
		return int32(windows.ERROR_ALREADY_EXISTS)
	case how == 1:
		p.sockets = append(p.sockets, weSocket{s, events})
	case at < 0:
		return int32(windows.ERROR_NOT_FOUND)
	case how == 2:
		p.sockets[at].events = events
	default:
		p.sockets = append(p.sockets[:at], p.sockets[at+1:]...)
	}
	p.changed()
	return 0
}

// wePollWait waits until something has happened to one of the sockets, for milliseconds or for ever below 0. It writes the events to an
// address and returns how many there are.
func wePollWait(t *vm.Thread, id, address int64, most, timeout int32) uint64 {
	p := wePollFind(id)
	if p == nil {
		return failed(t, windows.ERROR_INVALID_HANDLE)
	}
	end := time.Now().Add(time.Duration(timeout) * time.Millisecond)
	type event struct {
		s      windows.Handle
		events int32
	}
	var found []event
	var err error
	t.Block(func() {
		for {
			p.mu.Lock()
			if p.wake == windows.InvalidHandle {
				p.mu.Unlock()
				return
			}
			l := []wsapollFd{{S: p.wake, Events: pollIn}}
			for _, x := range p.sockets {
				if x.events&^weOneShot == 0 {
					continue
				}
				var e int16
				if x.events&weIn != 0 {
					e |= pollIn
				}
				if x.events&weOut != 0 {
					e |= pollOut
				}
				l = append(l, wsapollFd{S: x.s, Events: e})
			}
			p.waiting++
			p.mu.Unlock()

			left := -1
			if timeout >= 0 {
				left = int(max(0, time.Until(end)+time.Millisecond-1) / time.Millisecond)
			}
			_, err = wsPoll(l, left)

			p.mu.Lock()
			p.waiting--
			if l[0].Revents != 0 && p.waiting == 0 && p.wake != windows.InvalidHandle {
				var b [8]byte
				windows.Recvfrom(p.wake, b[:], 0)
			}
			for _, x := range l[1:] {
				if x.Revents == 0 || len(found) >= int(most) {
					continue
				}
				for i := range p.sockets { // it may be gone by now
					if y := &p.sockets[i]; y.s == x.S && y.events&^weOneShot != 0 {
						var e int32
						if x.Revents&pollIn != 0 {
							e |= weIn
						}
						if x.Revents&pollOut != 0 {
							e |= weOut
						}
						if x.Revents&pollErr != 0 {
							e |= weErr
						}
						if x.Revents&(pollHup|pollNval) != 0 {
							e |= weHup
						}
						found = append(found, event{y.s, e})
						if y.events&weOneShot != 0 {
							y.events = 0
						}
					}
				}
			}
			p.mu.Unlock()
			if len(found) > 0 || err != nil || left == 0 {
				return
			}
		}
	})
	if err != nil {
		return failed(t, err)
	}
	for i, x := range found {
		e := t.VM.Pointer(address + int64(i)*weSize)
		*(*int32)(unsafe.Add(e, weEvents)) = x.events
		*(*int64)(unsafe.Add(e, weData)) = int64(x.s)
	}
	return vm.Int(int32(len(found)))
}
