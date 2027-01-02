package helper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

// Requests, in the numbers of gopher.helper.Main.
const (
	openWorld byte = iota
	makeChunk
	upgradeChunk
	upgradePlayer
	upgradeEntities
	upgradeFolder
	listRegistries
	findOrigin
	closeWorld
	upgradeStatistics
	awaitClosed
	findTreasure
	findPlace
	upgradeStructure
	paint
	upgradeThing
)

const (
	answered = 0
	refused  = 1

	frameHead  = 4
	answerHead = 5
	mostAnswer = 1 << 28

	mostRequest = mostAnswer - answerHead
)

// errLost means that the JVM ended before it had answered.
var errLost = errors.New("the process ended")

// errFull is errLost for a JVM that ran out of memory, for which no single request is to blame.
var errFull = fmt.Errorf("%w for lack of memory", errLost)

const noMemory = "java.lang.OutOfMemoryError"

type answer struct {
	data []byte
	err  error
}

// question is a request without an answer yet.
type question struct {
	kind   byte
	result chan answer
}

// makesLand reports whether the JVM may have begun chunks after such a request, which have to be on the disk before it ends.
func makesLand(kind byte) bool {
	switch kind {
	case makeChunk, upgradeChunk, findTreasure, findPlace, paint:
		return true
	}
	return false
}

// session is one run of the JVM.
type session struct {
	ready   chan struct{}           // closed when conn and child are set or the start has failed
	ended   chan struct{}           // closed when nothing will be answered any more
	abort   context.CancelCauseFunc // of the start
	child   *proc.Process
	conn    *net.TCPConn
	out     chan net.Buffers
	tail    *tail
	last    time.Duration // for ending by itself
	since   time.Time     // when it was started
	archive *archive      // that it was started with, nil for none
	lacks   int           // how many runs in a row before this one ended for lack of memory

	mu      sync.Mutex
	err     error // why it ended
	end     time.Time
	next    uint32
	waiting map[uint32]question
	patient int       // calls that may take any time
	heard   time.Time // of the last answer, or since when somebody waits
	useful  bool      // it has done something at least once
	speaks  bool      // it has answered something
	begun   bool      // somebody has land from it, so that the chunks around that must not get lost
	cut     bool      // it was ended at once, and what it says no longer counts

	dismissed bool // nobody needs it any more

	learning sync.Mutex
	learned  *numbers
}

func newSession(last time.Duration) *session {
	return &session{ready: make(chan struct{}), ended: make(chan struct{}), out: make(chan net.Buffers), waiting: map[uint32]question{}, tail: &tail{}, last: last, since: time.Now()}
}

func (s *session) over() bool {
	select {
	case <-s.ended:
		return true
	default:
		return false
	}
}

func (s *session) call(ctx context.Context, kind byte, request []byte) ([]byte, error) {
	if len(request) > mostRequest {
		return nil, fmt.Errorf("a request of %d bytes", len(request))
	}
	select {
	case <-s.ready:
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	id, result, err := s.expect(kind)
	if err != nil {
		return nil, err
	}
	defer s.forget(id, kind)
	next, out := frame(id, kind, request), s.out
	for {
		select {
		case out <- next:
			out = nil
		case a := <-result:
			if kind != listRegistries && kind != awaitClosed && !errors.Is(a.err, errLost) {
				s.mu.Lock()
				s.useful = true
				s.mu.Unlock()
			}
			return a.data, a.err
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
}

func (s *session) expect(kind byte) (uint32, chan answer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		s.mu.Unlock()
		<-s.ended
		s.mu.Lock()
		return 0, nil, s.err
	}
	if len(s.waiting) == 0 {
		s.heard = time.Now()
	}
	if lastsLong(kind) {
		s.patient++
	}
	s.next++
	result := make(chan answer, 1)
	s.waiting[s.next] = question{kind, result}
	return s.next, result, nil
}

func (s *session) forget(id uint32, kind byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.waiting, id)
	if lastsLong(kind) {
		s.patient--
	}
}

func lastsLong(kind byte) bool {
	return kind == upgradeFolder || kind == findTreasure || kind == findPlace || kind == paint
}

func frame(id uint32, kind byte, request []byte) net.Buffers {
	head := make([]byte, 0, frameHead+answerHead)
	head = binary.BigEndian.AppendUint32(head, uint32(answerHead+len(request)))
	return net.Buffers{append(binary.BigEndian.AppendUint32(head, id), kind), request}
}

// write sends the requests, and before each of them what it has to know about worlds.
func (s *session) write(news func(*told) net.Buffers) {
	known := &told{places: map[key.Key]*opened{}}
	for {
		var next net.Buffers
		select {
		case next = <-s.out:
		case <-s.ended:
			return
		}
		next = append(news(known), next...)
		if _, err := next.WriteTo(s.conn); err != nil {
			s.close(nil)
			return
		}
	}
}

func (s *session) read() {
	s.close(s.receive(bufio.NewReaderSize(s.conn, 1<<16)))
}

// receive returns an error only for an answer that makes no sense. When the connection ends, the JVM knows better why.
func (s *session) receive(r io.Reader) error {
	for {
		var head [frameHead + answerHead]byte
		if _, err := io.ReadFull(r, head[:]); err != nil {
			return nil
		}
		size := binary.BigEndian.Uint32(head[:])
		if size < answerHead || size > mostAnswer {
			return fmt.Errorf("an answer of %d bytes", size)
		}
		data := make([]byte, size-answerHead)
		if _, err := io.ReadFull(r, data); err != nil {
			return nil
		}
		a := answer{data: data}
		switch kind := head[frameHead+4]; kind {
		case answered:
		case refused:
			a = answer{err: explained(string(data))}
		default:
			return fmt.Errorf("an answer of kind %d", kind)
		}
		s.deliver(binary.BigEndian.Uint32(head[frameHead:]), a)
	}
}

// explained adds what an owner can do. Nothing works when Minecraft does not understand one of the datapacks.
func explained(problem string) error {
	if strings.Contains(problem, "Failed to load registries") {
		problem += ". A datapack of the world does not fit this version of Minecraft. Replace it, or start with --safeMode, which leaves all of them out"
	}
	return errors.New(problem)
}

func (s *session) deliver(id uint32, a answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heard, s.speaks = time.Now(), true
	if q, ok := s.waiting[id]; ok && !s.cut {
		s.begun = s.begun || makesLand(q.kind)
		q.result <- a
		delete(s.waiting, id)
	}
}

// watch gives up a JVM that says nothing although somebody waits.
func (s *session) watch(limit time.Duration) {
	every := time.NewTicker(limit / 8)
	defer every.Stop()
	for {
		select {
		case <-s.ended:
			return
		case <-every.C:
		}
		s.mu.Lock()
		silent := len(s.waiting) > 0 && s.patient == 0 && time.Since(s.heard) > limit
		s.mu.Unlock()
		if silent {
			s.close(fmt.Errorf("no answer for %v", limit))
			return
		}
	}
}

// close fails every call and makes sure that the JVM is gone. Without a cause it may end by itself.
func (s *session) close(cause error) {
	s.mu.Lock()
	first := s.err == nil
	if first {
		s.err = errLost
	}
	s.mu.Unlock()
	if !first {
		return
	}
	_ = s.conn.Close()
	if cause != nil {
		_ = s.child.Kill()
	}
	select {
	case <-s.child.Done(): // it says why before it ends
	case <-time.After(s.last):
		_ = s.child.Kill()
	}
	reason := s.child.Exit().String()
	if cause != nil {
		reason = cause.Error()
	}
	why := errLost
	if last := s.tail.last(); last != "" {
		if reason += ": " + last; strings.Contains(last, noMemory) {
			why = errFull
		}
	}
	s.fail(fmt.Errorf("%w: %s", why, reason))
}

func (s *session) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err, s.end = err, time.Now()
	for id, q := range s.waiting {
		q.result <- answer{err: err}
		delete(s.waiting, id)
	}
	close(s.ended)
}

// stop asks the JVM to finish and waits until it is gone. One that has nothing to write is ended at once, because it may still be starting.
func (s *session) stop() {
	s.mu.Lock()
	s.dismissed = true
	s.mu.Unlock()
	<-s.ready
	s.mu.Lock()
	s.cut = !s.begun
	cut := s.cut
	s.mu.Unlock()
	if s.conn != nil && cut {
		s.close(errors.New("nobody needs it"))
	} else if s.conn != nil {
		_ = s.conn.CloseWrite()
		select {
		case <-s.ended:
		case <-time.After(s.last):
			s.close(errors.New("it does not end"))
		}
	}
	<-s.ended
}

// awaitClosed returns when nothing of a dropped world is written any more. Another one of this name may be open by then.
func (s *session) awaitClosed(name key.Key) {
	select {
	case <-s.ended:
		return
	case <-s.ready:
	}
	s.mu.Lock()
	dismissed := s.dismissed
	s.mu.Unlock()
	if !dismissed {
		_, _ = s.call(context.Background(), awaitClosed, appendText(nil, string(name))) // it only fails with the JVM
		return
	}
	<-s.ended
}

// numbers asks once what the numbers in chunks stand for.
func (s *session) numbers(ctx context.Context, d *registry.Data, dim key.Key) (*numbers, error) {
	s.learning.Lock()
	defer s.learning.Unlock()
	if s.learned != nil {
		return s.learned, nil
	}
	list, err := s.call(ctx, listRegistries, appendText(nil, string(dim)))
	if err != nil {
		return nil, err
	}
	s.learned, err = newNumbers(list, d)
	return s.learned, err
}

const mostTail = 4096

// tail keeps the end of what the JVM prints and passes everything on.
type tail struct {
	to io.Writer

	mu   sync.Mutex
	kept []byte
	no   string // what it says about an archive that it cannot use
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.kept = append(t.kept, p...)
	if t.no == "" {
		t.no = string(refusedArchive.Find(t.kept))
	}
	if over := len(t.kept) - mostTail; over > 0 {
		t.kept = append(t.kept[:0], t.kept[over:]...)
	}
	if t.to != nil {
		return t.to.Write(p)
	}
	return len(p), nil
}

func (t *tail) refusal() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.no
}

// crashed reports whether Java itself has crashed.
func (t *tail) crashed() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return bytes.Contains(t.kept, []byte(reportSaved))
}

// last returns the line that says why the JVM ended when it ended by itself. That is the last one, unless it only names a place in the code.
func (t *tail) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	text := strings.TrimSpace(string(t.kept))
	if _, after, crashed := strings.Cut(text, reportSaved); crashed { // Java itself has crashed, and frames its words with "#"
		name, _, _ := strings.Cut(strings.TrimLeft(after, "# \r\n"), "\n")
		return "Java crashed, and its report is in " + strings.ToValidUTF8(strings.TrimSpace(name), "")
	}
	lines := strings.Split(text, "\n")
	for _, line := range slices.Backward(lines) {
		if !strings.HasPrefix(line, "\t") && strings.Trim(line, "# \r") != "" {
			return strings.ToValidUTF8(strings.TrimSpace(line), "")
		}
	}
	return strings.ToValidUTF8(strings.TrimSpace(lines[len(lines)-1]), "")
}

const reportSaved = "with more information is saved as:"
