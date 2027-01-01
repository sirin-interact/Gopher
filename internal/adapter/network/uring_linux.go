//go:build linux && (amd64 || arm64)

package network

import (
	"encoding/binary"
	"errors"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The subset of linux/io_uring.h used by the receive loop. All addresses
// kept by the kernel point into mmap storage. Only the shard touches the
// queues, with no SQPOLL thread and at most one unsubmitted request.
const (
	opPoll             = 6
	opCancel           = 14
	opRecv             = 27
	selectBuffer       = 1 << 5
	recvMultishot      = 1 << 1
	cqeBuffer          = 1
	cqeMore            = 2
	setupDisabled      = 1 << 6
	singleIssuer       = 1 << 12
	deferTaskRun       = 1 << 13
	enableRings        = 12
	registerBufferRing = 22
	syncCancel         = 24
	cancelAll          = 1
	cancelAny          = 1 << 2
	getEvents          = 1
	singleMap          = 1
	noDrop             = 2
	sqeOffset          = 0x10000000

	readBuffers = 1024
	readSize    = 2048
	bufferGroup = 1
)

type ringParams struct {
	sqEntries, cqEntries           uint32
	flags, cpu, idle, features, wq uint32
	_                              [3]uint32
	sq                             struct {
		head, tail, mask, entries, flags, dropped, array uint32
		_                                                [3]uint32
	}
	cq struct {
		head, tail, mask, entries, overflow, events, flags uint32
		_                                                  [3]uint32
	}
}

type submission struct {
	op, flags     uint8
	priority      uint16
	fd            int32
	off, addr     uint64
	size, options uint32
	tag           uint64
	group         uint16
	_             [22]byte
}

type completion struct {
	tag    uint64
	result int32
	flags  uint32
}

type receiveRing struct {
	fd                             int
	queues, entries                []byte
	sqHead, sqTail, cqHead, cqTail *uint32
	sq                             []submission
	cq                             []completion
	buffers, data                  []byte
	tail                           uint16
}

func newReceiveRing() (_ *receiveRing, err error) {
	// Defer completion work to the shard's waits. Enable the ring on
	// its owning thread, which may differ from the one creating it.
	p := ringParams{flags: setupDisabled | singleIssuer | deferTaskRun}
	fd, _, e := unix.Syscall(unix.SYS_IO_URING_SETUP, readBuffers, uintptr(unsafe.Pointer(&p)), 0)
	if e != 0 {
		return nil, e
	}
	r := &receiveRing{fd: int(fd)}
	defer func() {
		if err != nil {
			r.close()
		}
	}()
	if p.features&(singleMap|noDrop) != singleMap|noDrop {
		return nil, unix.EOPNOTSUPP
	}
	size := max(p.sq.array+p.sqEntries*4, p.cq.events+p.cqEntries*16)
	r.queues, err = unix.Mmap(r.fd, 0, int(size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	r.entries, err = unix.Mmap(r.fd, sqeOffset, int(p.sqEntries)*64, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	word := func(off uint32) *uint32 { return (*uint32)(unsafe.Pointer(&r.queues[off])) }
	r.sqHead, r.sqTail = word(p.sq.head), word(p.sq.tail)
	r.cqHead, r.cqTail = word(p.cq.head), word(p.cq.tail)
	r.sq = unsafe.Slice((*submission)(unsafe.Pointer(&r.entries[0])), int(p.sqEntries))
	r.cq = unsafe.Slice((*completion)(unsafe.Pointer(&r.queues[p.cq.events])), int(p.cqEntries))
	for i := range r.sq {
		*word(p.sq.array + 4*uint32(i)) = uint32(i)
	}
	if err = r.provide(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *receiveRing) enable() error {
	_, _, e := unix.Syscall6(unix.SYS_IO_URING_REGISTER, uintptr(r.fd), enableRings, 0, 0, 0, 0)
	if e != 0 {
		return e
	}
	return nil
}

func (r *receiveRing) close() {
	unix.Close(r.fd)
	for _, b := range [][]byte{r.entries, r.queues, r.buffers, r.data} {
		if b != nil {
			unix.Munmap(b)
		}
	}
}

// abort is only for a failed shard. Normal shutdown has already received
// a terminal CQE for every socket. A close alone does not wait for all
// outstanding operations to stop using their selected buffers.
func (r *receiveRing) abort() error {
	reg := struct {
		addr      uint64
		fd        int32
		flags     uint32
		sec, nsec int64
		_         [32]byte
	}{fd: -1, flags: cancelAll | cancelAny, sec: -1, nsec: -1}
	for {
		_, _, e := unix.Syscall6(unix.SYS_IO_URING_REGISTER, uintptr(r.fd), syncCancel, uintptr(unsafe.Pointer(&reg)), 1, 0, 0)
		if e == 0 || e == unix.ENOENT {
			// With DEFER_TASKRUN a successful cancellation can still have
			// a completion waiting for the issuing thread to enter the ring.
			_, _, e = unix.Syscall6(unix.SYS_IO_URING_ENTER, uintptr(r.fd), 0, 0, getEvents, 0, 0)
		}
		switch e {
		case 0:
			return nil
		case unix.EINTR:
			continue
		default:
			// Keep this shard's receive memory mapped. The kernel might
			// still use its addresses after the descriptor is closed.
			r.data = nil
			return e
		}
	}
}

func (r *receiveRing) provide() error {
	const flags = unix.MAP_PRIVATE | unix.MAP_ANON
	var err error
	r.buffers, err = unix.Mmap(-1, 0, 16*readBuffers, unix.PROT_READ|unix.PROT_WRITE, flags)
	if err != nil {
		return err
	}
	r.data, err = unix.Mmap(-1, 0, readSize*readBuffers, unix.PROT_READ|unix.PROT_WRITE, flags)
	if err != nil {
		return err
	}
	reg := struct {
		addr    uint64
		entries uint32
		group   uint16
		_       [26]byte
	}{addr: uint64(uintptr(unsafe.Pointer(&r.buffers[0]))), entries: readBuffers, group: bufferGroup}
	_, _, e := unix.Syscall6(unix.SYS_IO_URING_REGISTER, uintptr(r.fd), registerBufferRing, uintptr(unsafe.Pointer(&reg)), 1, 0, 0)
	if e != 0 {
		return e
	}
	for i := range readBuffers {
		r.put(i)
	}
	r.publish()
	return nil
}

func (r *receiveRing) put(id int) {
	entry := r.buffers[int(r.tail&(readBuffers-1))*16:]
	binary.LittleEndian.PutUint64(entry, uint64(uintptr(unsafe.Pointer(&r.data[id*readSize]))))
	binary.LittleEndian.PutUint32(entry[8:], readSize)
	binary.LittleEndian.PutUint16(entry[12:], uint16(id))
	r.tail++
}

// The ring tail occupies the last two bytes of descriptor zero. Publish
// it with a release store, preserving the adjacent buffer ID.
func (r *receiveRing) publish() {
	id := binary.LittleEndian.Uint16(r.buffers[12:])
	atomic.StoreUint32((*uint32)(unsafe.Pointer(&r.buffers[12])), uint32(r.tail)<<16|uint32(id))
}

// submit consumes the SQE before returning. For a receive this runs inside
// RawConn.Control, so the kernel takes its socket reference before the
// descriptor can be reused.
func (r *receiveRing) submit(req submission) error {
	tail := atomic.LoadUint32(r.sqTail)
	r.sq[tail&uint32(len(r.sq)-1)] = req
	atomic.StoreUint32(r.sqTail, tail+1)
	for {
		_, _, e := unix.Syscall6(unix.SYS_IO_URING_ENTER, uintptr(r.fd), 1, 0, 0, 0, 0)
		if atomic.LoadUint32(r.sqHead) == tail+1 {
			return nil
		}
		if e == unix.EINTR {
			continue
		}
		atomic.StoreUint32(r.sqTail, tail)
		if e != 0 {
			return e
		}
		return errors.New("io_uring did not consume the request")
	}
}

func (r *receiveRing) wait() error {
	for atomic.LoadUint32(r.cqHead) == atomic.LoadUint32(r.cqTail) {
		_, _, e := unix.Syscall6(unix.SYS_IO_URING_ENTER, uintptr(r.fd), 0, 1, getEvents, 0, 0)
		if e != 0 && e != unix.EINTR {
			return e
		}
	}
	return nil
}
