//go:build linux && (amd64 || arm64)

package network

import (
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

const (
	wakeTag   = 0
	cancelTag = 1
	// Keep a burst from successive clients on one ring, then distribute
	// the next group to the following shard.
	connectionsPerGroup = 64
)

type readShards []*readShard

type readShard struct {
	ring   *receiveRing
	wake   int // eventfd for new connections, interruptions and shutdown
	done   chan struct{}
	mu     sync.Mutex
	closed bool
	queue  []readCommand

	// Only the owner of the ring accesses these.
	next   uint64
	active map[uint64]*subscription
	spare  []readCommand
}

type readCommand struct {
	sub    *subscription // nil stops the shard
	cancel bool
}

type subscription struct {
	shard  *readShard
	play   *playState
	tag    uint64 // unique even when the same client joins again
	result error  // needInput until the receive is ending, nil for reconfiguration
}

func openReceivers(n *Network) receivers {
	var group readShards
	for range min(4, n.Workers) {
		s, err := newReadShard()
		if err != nil {
			group.stop()
			n.Log.Warnf("Cannot start io_uring, using ordinary socket reads: %v", err)
			return nil
		}
		group = append(group, s)
		go s.run(n)
	}
	return group
}

func newReadShard() (*readShard, error) {
	r, err := newReceiveRing()
	if err != nil {
		return nil, err
	}
	wake, err := unix.Eventfd(0, unix.EFD_NONBLOCK|unix.EFD_CLOEXEC)
	if err != nil {
		r.close()
		return nil, err
	}
	return &readShard{ring: r, wake: wake, done: make(chan struct{}), next: cancelTag, active: make(map[uint64]*subscription)}, nil
}

func (group readShards) stop() {
	for _, s := range group {
		s.post(readCommand{})
	}
	for _, s := range group {
		<-s.done
	}
}

func (group readShards) take(p *playState) bool {
	if _, ok := p.conn.(*net.TCPConn); !ok {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.phase != open {
		return false
	}
	s := group[int((p.id-1)/connectionsPerGroup)%len(group)]
	sub := &subscription{shard: s, play: p, result: needInput}
	p.interrupt = sub.interrupt
	if !s.post(readCommand{sub: sub}) {
		p.interrupt = nil
		return false
	}
	return true
}

func (sub *subscription) interrupt() {
	sub.shard.post(readCommand{sub: sub, cancel: true})
}

func (s *readShard) post(cmd readCommand) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	if len(s.queue) == 0 {
		one := [8]byte{1}
		for {
			_, err := unix.Write(s.wake, one[:])
			if err == unix.EINTR {
				continue
			}
			if err != nil && err != unix.EAGAIN {
				return false
			}
			break
		}
	}
	s.queue = append(s.queue, cmd)
	return true
}

func (s *readShard) run(n *Network) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(s.done)
	err := s.loop()
	s.mu.Lock()
	s.closed = true
	unix.Close(s.wake)
	s.mu.Unlock()
	if len(s.active) > 0 {
		err = errors.Join(err, net.ErrClosed, s.ring.abort())
	}
	s.ring.close()
	if err != nil {
		n.Log.Warnf("Stopping an io_uring reader: %v", err)
	}
	// If the ring itself failed, some active reads may have consumed bytes.
	// Only connections not yet submitted can safely fall back to net.Conn.
	for _, sub := range s.active {
		sub.release(fmt.Errorf("network: io_uring: %w", err))
	}
	for _, cmd := range s.queue {
		if cmd.sub != nil && !cmd.cancel {
			cmd.sub.release(readSocket)
		}
	}
	// A failed shard stays in the group to decline future connections.
	// Do not retain the sessions or the old mappings along with it.
	s.active, s.spare, s.queue, s.ring = nil, nil, nil, nil
}

func (s *readShard) poll() error {
	return s.ring.submit(submission{op: opPoll, fd: int32(s.wake), options: unix.POLLIN, tag: wakeTag})
}

func (s *readShard) loop() error {
	if err := s.ring.enable(); err != nil {
		return err
	}
	if err := s.poll(); err != nil {
		return err
	}
	r := s.ring
	for {
		if err := r.wait(); err != nil {
			return err
		}
		head, tail := atomic.LoadUint32(r.cqHead), atomic.LoadUint32(r.cqTail)
		wake := false
		for head != tail {
			c := r.cq[head&uint32(len(r.cq)-1)]
			head++
			atomic.StoreUint32(r.cqHead, head)
			switch c.tag {
			case wakeTag:
				if c.result < 0 {
					return unix.Errno(-c.result)
				}
				wake = true
			case cancelTag:
				if c.result < 0 && c.result != -int32(unix.ENOENT) && c.result != -int32(unix.EALREADY) {
					return unix.Errno(-c.result)
				}
			default:
				if err := s.complete(c); err != nil {
					return err
				}
			}
		}
		r.publish()
		if wake {
			if stop, err := s.commands(); stop || err != nil {
				return err
			}
			if err := s.poll(); err != nil {
				return err
			}
		}
	}
}

func (s *readShard) commands() (stop bool, err error) {
	var b [8]byte
	for {
		_, e := unix.Read(s.wake, b[:])
		if e == unix.EINTR {
			continue
		}
		if e != nil && e != unix.EAGAIN {
			return false, e
		}
		break
	}
	s.mu.Lock()
	batch := s.queue
	s.queue = s.spare
	s.mu.Unlock()
	for _, cmd := range batch {
		sub := cmd.sub
		switch {
		case sub == nil:
			stop = true
		case cmd.cancel:
			if s.active[sub.tag] == sub && sub.result == needInput {
				sub.result = net.ErrClosed
				if e := sub.cancel(); e != nil {
					err = e
				}
			}
		default:
			// The last login read may already contain complete play packets.
			sub.result = sub.feed(nil)
			if sub.result != needInput {
				sub.release(sub.result)
				continue
			}
			s.next++
			sub.tag = s.next
			if !sub.receive() {
				sub.release(readSocket)
				continue
			}
			s.active[sub.tag] = sub
		}
	}
	clear(batch)
	s.spare = batch[:0]
	return
}

func (sub *subscription) receive() bool {
	var submit error
	err := sub.play.raw.Control(func(fd uintptr) {
		submit = sub.shard.ring.submit(submission{op: opRecv, fd: int32(fd), flags: selectBuffer, priority: recvMultishot, group: bufferGroup, tag: sub.tag})
	})
	return err == nil && submit == nil
}

func (sub *subscription) cancel() error {
	return sub.shard.ring.submit(submission{op: opCancel, fd: -1, addr: sub.tag, tag: cancelTag})
}

func (sub *subscription) feed(b []byte) error {
	p := sub.play
	return p.protected(func() error {
		if len(b) > 0 {
			if err := p.session.Reader.Feed(b); err != nil {
				return broken(err)
			}
		}
		// Preserve any read-ahead for configuration.
		if sub.result == nil {
			return nil
		}
		return p.read(false)
	})
}

func (s *readShard) complete(c completion) error {
	sub := s.active[c.tag]
	if sub == nil {
		return fmt.Errorf("unexpected receive completion %d", c.tag)
	}
	reading := sub.result == needInput
	if c.flags&cqeBuffer != 0 {
		id := int(c.flags >> 16)
		if id >= readBuffers || c.result > readSize {
			return fmt.Errorf("invalid receive buffer %d (%d bytes)", id, c.result)
		}
		if c.result > 0 && (reading || sub.result == nil) {
			start := id * readSize
			sub.result = sub.feed(s.ring.data[start : start+int(c.result)])
		}
		s.ring.put(id)
	} else if c.result > 0 {
		return fmt.Errorf("receive without a buffer")
	}
	if reading && c.result <= 0 {
		switch c.result {
		case 0:
			sub.result = io.EOF
		case -int32(unix.ENOBUFS), -int32(unix.EAGAIN), -int32(unix.EINTR):
			// No data was consumed. Rearm below if the multishot ended.
		case -int32(unix.EINVAL), -int32(unix.EOPNOTSUPP):
			sub.result = readSocket
		default:
			sub.result = fmt.Errorf("network: %w", unix.Errno(-c.result))
		}
	}
	if c.flags&cqeMore != 0 {
		if reading && sub.result != needInput {
			return sub.cancel()
		}
		return nil
	}
	if sub.result == needInput {
		s.ring.publish()
		if sub.receive() {
			return nil
		}
		sub.result = readSocket
	}
	// The terminal receive, not the cancellation response, transfers ownership.
	delete(s.active, c.tag)
	sub.release(sub.result)
	return nil
}

func (sub *subscription) release(result error) {
	p := sub.play
	p.mu.Lock()
	p.interrupt = nil
	p.mu.Unlock()
	go p.play(result)
}
