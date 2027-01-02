package chunks

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	fileShift    = 5 // chunks of a region file
	imagesPerJob = 8
	// imagesInRush go to a file together when everything is saved. The disk is waited for only once then, but the file needs as much free
	// space as they take, because what they replace stays until they are there.
	imagesInRush = 128
	filesInRush  = 16 // at once, whatever the number of processors, because they mostly wait for the disk
	// maxImages limits the memory of images that wait for the disk.
	maxImages = 64 << 20
	// imageExtra is a guess for the part of an image that is not in Data.
	imageExtra = 1 << 10
)

// write is one image on its way to the disk.
type write struct {
	level   *level
	chunk   *chunk
	image   *world.Image
	flushes []*flush
	rush    int // priority when somebody waits for it, or 0
	over    bool
	done    chan struct{} // nil while nobody waits
	err     error
	settled bool // the tick goroutine has seen the result
}

func (w *write) size() int64 { return int64(len(w.image.Data)) + imageExtra }

type fileKey struct {
	level *level
	x, z  int32
}

func fileOf(lv *level, p geom.ChunkPos) fileKey {
	return fileKey{lv, p.X >> fileShift, p.Z >> fileShift}
}

// file is a region file with images to write. Only one job at a time has it, so an old image never replaces a newer one.
type file struct {
	key             fileKey
	queued, writing []*write
}

// flush calls done when a number of writes is over. Any goroutine may finish the last one.
type flush struct {
	open atomic.Int64
	done func(error)

	mu     sync.Mutex
	failed int
	err    error
}

// newFlush is over after one more finish than there are writes.
func newFlush(done func(error)) *flush {
	f := &flush{done: done}
	f.open.Store(1)
	return f
}

// fail counts a chunk that cannot even be handed to the disk.
func (f *flush) fail(err error) {
	f.open.Add(1)
	f.finish(err)
}

func (f *flush) finish(err error) {
	if err != nil {
		f.mu.Lock()
		f.failed++
		f.err = err
		f.mu.Unlock()
	}
	if f.open.Add(-1) > 0 {
		return
	}
	if f.failed > 0 {
		f.done(fmt.Errorf("%d chunks are not saved, the last one because of: %w", f.failed, f.err))
		return
	}
	f.done(nil)
}

// writer saves images in the background.
type writer struct {
	store   port.ChunkStore
	log     tick.Logger
	jobs    work.Background
	workers int
	deliver func(*write)
	run     func(context.Context, func())
	most    int64        // bytes that may wait
	bytes   atomic.Int64 // in images that are not delivered yet

	mu      sync.Mutex
	files   map[fileKey]*file
	order   []*file // files with queued images and without a job
	rush    bool    // everything is saved, and the jobs are goroutines of their own
	batch   int     // images that a job takes
	limit   int
	waiting int // jobs that have not started
	running int // jobs, waiting ones included
	drains  []drain
}

type drain struct {
	below int64
	done  chan struct{}
}

func newWriter(o Options, deliver func(*write)) *writer {
	w := &writer{store: o.Store, log: o.Log, jobs: o.Background, workers: max(o.Workers, 1), deliver: deliver, most: maxImages, files: map[fileKey]*file{}}
	w.run = w.work
	w.hurry(false)
	return w
}

// hurry lets the writer take many files and images at once, without the workers that load, instead of half of these.
func (w *writer) hurry(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.rush, w.limit, w.batch = on, filesInRush, imagesInRush
	if !on {
		w.limit, w.batch = max(w.workers/2, 1), imagesPerJob
	}
	w.launch()
	if on {
		for range min(w.waiting, w.limit) { // in place of those that wait for their turn among the jobs that load
			w.start(usual)
		}
	}
}

// full reports whether too many images wait already.
func (w *writer) full() bool { return w.bytes.Load() >= w.most }

// add queues images. They replace those of the same chunks that no job has yet.
func (w *writer) add(images ...*write) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, n := range images {
		w.queue(n)
	}
	w.launch()
}

func (w *writer) queue(n *write) {
	w.bytes.Add(n.size())
	key := fileOf(n.level, n.chunk.pos)
	f := w.files[key]
	if f == nil {
		f = &file{key: key}
		w.files[key] = f
	}
	for i, old := range f.queued {
		if old.image.Pos == n.image.Pos {
			w.bytes.Add(-old.size())
			n.flushes = append(n.flushes, old.flushes...)
			f.queued[i] = n
			return
		}
	}
	f.queued = append(f.queued, n)
	if len(f.queued) == 1 && f.writing == nil {
		w.order = append(w.order, f)
	}
}

func (w *writer) launch() {
	for w.running < w.limit && w.waiting < len(w.order) {
		w.start(usual)
	}
}

func (w *writer) start(prio int) {
	w.running++
	w.waiting++
	if !w.rush {
		w.jobs.Go(context.Background(), prio, w.run)
		return
	}
	go work.Roomy(func() {
		if err := work.Protected(func() error { w.work(context.Background(), nil); return nil }); err != nil {
			w.log.Errorf("Chunks could not be saved: %v", err)
		}
	})
}

// hasten writes n before the others. An urgent one does not wait for a free job either.
func (w *writer) hasten(n *write, prio int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	f := w.files[fileOf(n.level, n.chunk.pos)]
	if f == nil || prio <= n.rush {
		return
	}
	i := slices.Index(f.queued, n)
	if i < 0 {
		return
	}
	n.rush = prio
	copy(f.queued[1:i+1], f.queued[:i])
	f.queued[0] = n
	if at := slices.Index(w.order, f); at >= 0 {
		w.order = slices.Delete(w.order, at, at+1)
		w.first(f)
	}
}

// first puts f before all others because of its first image.
func (w *writer) first(f *file) {
	w.order = slices.Insert(w.order, 0, f)
	if f.queued[0].rush == urgent {
		w.start(urgent)
	}
}

// join makes f wait for everything that is not on the disk yet, in one level or in all for nil. It does nothing and returns false while
// settled does, which has to know whether all results so far have been seen.
func (w *writer) join(f *flush, lv *level, settled func() bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !settled() {
		return false
	}
	for key, file := range w.files {
		if lv != nil && key.level != lv {
			continue
		}
		for _, list := range [...][]*write{file.queued, file.writing} {
			f.open.Add(int64(len(list)))
			for _, n := range list {
				n.flushes = append(n.flushes, f)
			}
		}
	}
	return true
}

// wait returns what is closed when n was written or has failed.
func (w *writer) wait(n *write) <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if n.done == nil {
		n.done = make(chan struct{})
		if n.over {
			close(n.done)
		}
	}
	return n.done
}

// below returns what is closed when at most limit bytes are left.
func (w *writer) below(limit int64) <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	d := drain{limit, make(chan struct{})}
	w.drains = append(w.drains, d)
	w.drain()
	return d.done
}

func (w *writer) drain() {
	left := w.bytes.Load()
	keep := w.drains[:0]
	for _, d := range w.drains {
		if left <= d.below {
			close(d.done)
		} else {
			keep = append(keep, d)
		}
	}
	w.drains = keep
}

func (w *writer) work(ctx context.Context, _ func()) {
	f := w.take()
	if f == nil {
		return
	}
	for _, n := range f.writing {
		n.err = errAborted // stands when the store panics
	}
	defer func() { w.finish(f) }()
	if len(f.writing) <= imagesPerJob {
		_ = w.save(ctx, f.writing)
		return
	}
	if work.Protected(func() error { return w.save(ctx, f.writing) }) == nil {
		return
	}
	// A few may fit on a full disk where many do not, and what they replace makes room for others.
	for some := range slices.Chunk(f.writing, imagesPerJob) {
		if err := work.Protected(func() error { return w.save(ctx, some) }); err != nil {
			for _, n := range some {
				n.err = err
			}
		}
	}
}

func (w *writer) save(ctx context.Context, some []*write) error {
	images := make([]*world.Image, len(some))
	for i, n := range some {
		images[i] = n.image
	}
	err := w.store.Save(ctx, images)
	for _, n := range some {
		n.err = err
	}
	return err
}

// take returns nil when nothing is left for this job.
func (w *writer) take() *file {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.waiting--
	if len(w.order) == 0 { // an urgent job was faster
		w.running--
		return nil
	}
	f := w.order[0]
	w.order = slices.Delete(w.order, 0, 1)
	n := 0
	for n < min(len(f.queued), w.batch) && (f.queued[0].rush == 0 || f.queued[n].rush > 0) {
		n++
	}
	f.writing = f.queued[:n:n]
	f.queued = f.queued[n:]
	return f
}

func (w *writer) finish(f *file) {
	w.mu.Lock()
	written := f.writing
	f.writing = nil
	switch {
	case len(f.queued) == 0:
		delete(w.files, f.key)
	case f.queued[0].rush > 0:
		w.first(f)
	default:
		w.order = append(w.order, f)
	}
	size := int64(0)
	for _, n := range written {
		n.over = true
		if n.done != nil {
			close(n.done)
		}
		size += n.size()
		w.deliver(n) // under the lock, so that join misses none
	}
	w.running--
	w.launch()
	w.bytes.Add(-size)
	w.drain()
	w.mu.Unlock()
	for _, n := range written {
		for _, f := range n.flushes {
			f.finish(n.err)
		}
	}
}
