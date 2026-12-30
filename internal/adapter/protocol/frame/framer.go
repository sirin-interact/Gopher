package frame

import (
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Framer frames the output of a codec, one packet or a batch. Every worker has its own compressor.
type Framer struct {
	threshold int
	reuse     *compressedFrames
	workers   []workspace
	frames    func(size int) *buf.Frame
}

type workspace struct {
	deflater *deflater
	scratch  []byte
	_        [64]byte
}

var _ port.Framer = (*Framer)(nil)

// NewFramer takes the source of pooled frames. A negative threshold means compression is off.
func NewFramer(workers, level, threshold int, frames func(size int) *buf.Frame) (*Framer, error) {
	f := &Framer{threshold: threshold, reuse: newCompressedFrames(), workers: make([]workspace, workers), frames: frames}
	for i := range f.workers {
		var err error
		if f.workers[i].deflater, err = newDeflater(level); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// Append adds the frames of packet to dst. An empty packet adds nothing.
func (f *Framer) Append(worker int, dst, packet []byte) ([]byte, error) {
	start := len(dst)
	for p := range wire.Packets(packet) {
		var err error
		if f.threshold < 0 || len(p) < f.threshold {
			dst, err = appendPlain(dst, p, f.threshold)
		} else {
			dst, err = f.reuse.append(dst, p, f.workers[worker].deflater, nil)
		}
		if err != nil {
			return dst[:start], err
		}
	}
	return dst, nil
}

// Shared returns a frame of its own that several links may queue.
func (f *Framer) Shared(worker int, packet []byte) (*buf.Frame, error) {
	w := &f.workers[worker]
	var err error
	if w.scratch, err = f.Append(worker, w.scratch[:0], packet); err != nil {
		return nil, err
	}
	frame := f.frames(len(w.scratch))
	frame.B = append(frame.B[:0], w.scratch...)
	return frame, nil
}
