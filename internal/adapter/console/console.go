// Package console reads commands from the terminal or a pipe and writes the log above the line that is being typed.
package console

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/sirin-interact/gopher/internal/app/port"
	"golang.org/x/term"
)

const (
	waitingLines   = 256
	longestLine    = 64 << 10
	shownWords     = 100
	usualColumns   = 80
	afterEndOfFile = 100 * time.Millisecond
	closeTimeout   = 2 * time.Second

	// Programs written in .NET may put it in front of what they send.
	byteOrderMark = "\uFEFF"
)

// Options are the files of the process and what its start line asks for.
type Options struct {
	In, Out *os.File
	Colour  *bool // nil: when Out is a terminal

	NoInput  bool   // read nothing
	NoEditor bool   // read plain lines
	History  string // file for the typed lines, empty for none
	// Interrupt is called for Ctrl+C in the editor, which gets no signal.
	Interrupt func()
}

// Console is the terminal of the server. Write may be called from any goroutine.
type Console struct {
	in        *os.File // nil when nobody reads
	out       io.Writer
	colour    bool
	lines     chan string
	columns   func() int
	interrupt func()
	restore   []func()
	history   history

	mu        sync.Mutex
	editor    *editor // nil without one
	screen    []byte
	suggest   func(line string) []string
	searching bool
	edits     int // keys that changed the line
	once      sync.Once
	closed    chan struct{}
}

var _ port.Console = (*Console)(nil)

// Open starts reading. Close must be called before the process ends, or the terminal stays in the mode of the editor.
func Open(o Options) *Console {
	c := newConsole(o.Out, o.Interrupt)
	terminal := term.IsTerminal(int(o.Out.Fd())) && os.Getenv("TERM") != "dumb"
	if terminal {
		restore, ok := enableEscapes(o.Out)
		c.restore = append(c.restore, restore)
		terminal = ok
	}
	c.colour = terminal
	if o.Colour != nil {
		c.colour = *o.Colour
	}
	c.columns = func() int {
		if columns, _, err := term.GetSize(int(o.Out.Fd())); err == nil && columns > 0 {
			return columns
		}
		return usualColumns
	}
	typed := term.IsTerminal(int(o.In.Fd()))
	if o.NoInput || typed && !foreground(o.In) {
		close(c.lines)
		return c
	}
	c.in = o.In
	// A container's terminal that nobody looks at has no columns; a panel reads it, not a person.
	columns, _, err := term.GetSize(int(o.Out.Fd()))
	if terminal && typed && !o.NoEditor && err == nil && columns > 0 {
		if old, err := term.MakeRaw(int(o.In.Fd())); err == nil {
			c.restore = append(c.restore, func() { _ = term.Restore(int(o.In.Fd()), old) })
			c.history = history{o.History}
			c.edit(o.In)
			return c
		}
	}
	go c.readLines(o.In, typed)
	return c
}

func newConsole(out io.Writer, interrupt func()) *Console {
	if interrupt == nil {
		interrupt = func() {}
	}
	return &Console{out: out, interrupt: interrupt, lines: make(chan string, waitingLines), closed: make(chan struct{})}
}

// Colour reports whether the log should use colours.
func (c *Console) Colour() bool { return c.colour }

// Lines gives what was typed. The channel is closed when there will be no more; the server goes on without input.
func (c *Console) Lines() <-chan string { return c.lines }

// Complete sets the source of suggestions. It gets the text up to the cursor and returns replacements for the last word.
func (c *Console) Complete(suggest func(line string) []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.suggest = suggest
}

// Write puts whole lines above the line that is being typed.
func (c *Console) Write(p []byte) (int, error) {
	c.mu.Lock()
	if c.editor == nil {
		c.mu.Unlock() // a panel that stopped reading must not hold up Close
		return c.out.Write(p)
	}
	defer c.mu.Unlock()
	c.screen = append(c.screen[:0], eraseLine...)
	for line := range bytes.Lines(p) {
		c.screen = append(append(c.screen, bytes.TrimRight(line, "\r\n")...), "\r\n"...)
	}
	c.screen = c.editor.draw(c.screen, c.columns())
	if _, err := c.out.Write(c.screen); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Close gives the terminal back. Later writes go out as they are.
func (c *Console) Close() error {
	var err error
	c.once.Do(func() {
		close(c.closed)
		defer func() {
			for _, restore := range slices.Backward(c.restore) {
				restore()
			}
		}()
		// Selected text in a Windows console stops everybody who writes to it.
		for deadline := time.Now().Add(closeTimeout); !c.mu.TryLock(); time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				err = errors.New("console: the terminal does not take any output")
				return
			}
		}
		defer c.mu.Unlock()
		if c.editor != nil {
			_, err = io.WriteString(c.out, eraseLine)
			c.editor = nil
		}
	})
	return err
}

// Release ends the reading of a closed console, so that the next program in it gets the next line. It gives up after a while.
func (c *Console) Release() {
	if c.in == nil || !readsOn {
		return
	}
	for deadline := time.Now().Add(closeTimeout); time.Now().Before(deadline); {
		interruptRead(c.in)
		next := time.After(100 * time.Millisecond)
		for waiting := true; waiting; {
			select {
			case _, more := <-c.lines:
				if !more {
					return
				}
			case <-next:
				waiting = false
			}
		}
	}
}

// ended is asked between two reads.
func (c *Console) ended() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

func (c *Console) send(line string) {
	select {
	case c.lines <- strings.ToValidUTF8(line, "\ufffd"):
	case <-c.closed:
	}
}

// readLines reads what a pipe, a panel or a terminal without editor sends. In a terminal the end of the file is only a key.
func (c *Console) readLines(in io.Reader, terminal bool) {
	defer close(c.lines)
	reader := bufio.NewReader(in)
	var line []byte
	send := func() {
		c.send(strings.TrimRight(strings.TrimPrefix(string(line), byteOrderMark), "\r\n"))
		line = line[:0]
	}
	for !c.ended() {
		part, err := reader.ReadSlice('\n')
		if len(line)+len(part) <= longestLine {
			line = append(line, part...)
		}
		switch {
		case err == nil:
			send()
		case errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF) && terminal && !c.wait(afterEndOfFile):
		default:
			if len(line) > 0 {
				send()
			}
			return
		}
	}
}

// wait reports whether the console was closed meanwhile.
func (c *Console) wait(d time.Duration) bool {
	select {
	case <-c.closed:
		return true
	case <-time.After(d):
		return false
	}
}

func (c *Console) edit(in io.Reader) {
	c.editor = &editor{history: c.history.load()}
	c.editor.recall = len(c.editor.history)
	c.redraw()
	go c.readKeys(in)
}

func (c *Console) readKeys(in io.Reader) {
	defer close(c.lines)
	var keys decoder
	input := make([]byte, 4096)
	for !c.ended() {
		n, err := in.Read(input)
		keys.decode(input[:n], c.press)
		// Windows reports Ctrl+Z as the end of the file.
		if err != nil && (!errors.Is(err, io.EOF) || c.wait(afterEndOfFile)) {
			return
		}
	}
}

func (c *Console) press(k key) {
	if k == keyInterrupt {
		c.interrupt()
		return
	}
	line, entered := c.change(k)
	if entered {
		if strings.TrimSpace(line) != "" {
			c.history.add(line)
		}
		c.send(line)
	}
}

func (c *Console) change(k key) (line string, entered bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.editor == nil {
		return "", false
	}
	if k != keyTab {
		c.edits++
	}
	switch k {
	case keyEnter:
		c.editor.press(keyEnd)
		c.screen = append(c.editor.draw(c.screen[:0], c.columns()), "\r\n"...)
		line = c.editor.take()
		c.screen = c.editor.draw(c.screen, c.columns())
		_, _ = c.out.Write(c.screen)
		return line, true
	case keyTab:
		if c.suggest != nil && !c.searching {
			c.searching = true
			go c.search(c.suggest, c.editor.typed(), c.edits)
		}
		return "", false
	case keyClear:
		_, _ = io.WriteString(c.out, "\x1b[2J\x1b[H")
	default:
		c.editor.press(k)
	}
	c.redraw()
	return "", false
}

func (c *Console) redraw() {
	c.screen = c.editor.draw(c.screen[:0], c.columns())
	_, _ = c.out.Write(c.screen)
}

// search may wait for the server, so it must not hold up the keys. A late answer to a line that has changed is dropped.
func (c *Console) search(suggest func(string) []string, typed string, edits int) {
	var words []string
	for _, w := range suggest(typed) {
		words = append(words, strings.Map(printable, w))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.searching = false
	if c.editor == nil || c.edits != edits {
		return
	}
	choices := c.editor.complete(words)
	if len(choices) > 0 {
		more := ""
		if len(choices) > shownWords {
			choices, more = choices[:shownWords], " ..."
		}
		_, _ = io.WriteString(c.out, eraseLine+strings.Join(choices, "  ")+more+"\r\n")
	}
	c.redraw()
}

func printable(r rune) rune {
	if unicode.IsControl(r) {
		return -1
	}
	return r
}
