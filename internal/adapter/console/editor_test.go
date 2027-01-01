package console

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	up, down, right, left = "\x1b[A", "\x1b[B", "\x1b[C", "\x1b[D"
	home, end, del, back  = "\x1b[H", "\x1b[F", "\x1b[3~", "\x7f"
)

// editing returns a console on a pipe and a function that types.
func editing(t testing.TB, columns int) (*Console, *screen, func(string)) {
	s := newScreen(t, columns)
	c := newConsole(s, nil)
	c.columns = func() int { return columns }
	c.editor = &editor{}
	c.redraw()
	var keys decoder
	return c, s, func(text string) { keys.decode([]byte(text), c.press) }
}

func (s *screen) expect(t *testing.T, name, row string, cursor int) {
	t.Helper()
	if s.text(s.row) != row || s.column != cursor {
		t.Errorf("%s: got %q with the cursor at %d, want %q and %d", name, s.text(s.row), s.column, row, cursor)
	}
}

func TestEditing(t *testing.T) {
	for _, c := range []struct {
		name, typed, row string
		cursor           int
	}{
		{"nothing", "", "> ", 2},
		{"append", "say hi", "> say hi", 8},
		{"korean", "say 한글", "> say 한글", 10},
		{"insert between syllables", "say 한글" + left + "x", "> say 한x글", 9},
		{"insert before syllables", "say 한글" + left + left + "x", "> say x한글", 7},
		{"backspace over a syllable", "한글날" + left + back, "> 한날", 4},
		{"delete a syllable", "한글날" + home + del, "> 글날", 2},
		{"typing on after a correction", "안녕하세" + left + left + back + "녕" + end + "요", "> 안녕하세요", 12},
		{"single jamo", "ㅎㅏㄴ" + left, "> ㅎㅏㄴ", 6},
		{"decomposed syllable moves as one", "x\u1112\u1161\u11ab" + left + "y", "> xy\u1112\u1161\u11ab", 4},
		{"decomposed syllable is deleted as one", "x\u1112\u1161\u11aby" + left + back, "> xy", 3},
		{"accent", "e\u0301a" + left + left, "> e\u0301a", 2},
		{"emoji", "a😀b" + left + back, "> ab", 3},
		{"joined emoji is one", "👨\u200d👩" + left + "x", "> x👨\u200d👩", 3},
		{"chinese and japanese", "你好カ" + home + right, "> 你好カ", 4},
		{"words", "one two  three\x17\x17", "> one ", 6},
		{"word moves", "one two" + "\x1b[1;5D" + "\x1bb" + "\x1b[1;5C" + "x", "> onex two", 6},
		{"cut before and after", "one two three" + "\x1bb\x15" + right + "\x0b", "> t", 3},
		{"control keys", "abc\x01\x04x\x05y\x02\x02\x06z", "> xbczy", 6},
		{"borders", "a" + left + left + back + right + right + del, "> a", 3},
		{"unknown keys do nothing", "a\x1b[15~\x1bOP\x1b[I\x1az\x1c\x00", "> az", 4},
	} {
		_, s, typeIn := editing(t, 80)
		typeIn(c.typed)
		s.expect(t, c.name, c.row, c.cursor)
	}
}

func TestLinesAreSentAsTyped(t *testing.T) {
	c, s, typeIn := editing(t, 40)
	typeIn("say 한글" + left + "x\rstop\r\nlist\n")
	for _, want := range []string{"say 한x글", "stop", "list"} {
		if got := <-c.Lines(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if len(c.Lines()) != 0 {
		t.Errorf("one more line: %q", <-c.Lines())
	}
	if got := s.all(); got != `"> say 한x글" "> stop" "> list" "> " ` {
		t.Errorf("got %s", got)
	}
}

func TestHistory(t *testing.T) {
	_, s, typeIn := editing(t, 40)
	typeIn("one\rtwo\rtwo\r  \rthr")
	for i, step := range []struct{ keys, row string }{
		{up, "> two"}, {up, "> one"}, {up, "> one"}, {down, "> two"}, {down, "> thr"}, {down, "> thr"}, {"ee" + up + "x" + up + down, "> two"}, {down, "> three"},
	} {
		typeIn(step.keys)
		if got := s.text(s.row); got != step.row {
			t.Errorf("step %d: got %q, want %q", i, got, step.row)
		}
	}
	e := editor{}
	for i := range 2 * maxHistory {
		e.line = []rune(fmt.Sprint(i))
		e.take()
	}
	if len(e.history) != maxHistory || e.history[0] != fmt.Sprint(maxHistory) || e.recall != maxHistory {
		t.Errorf("history has %d lines from %s", len(e.history), e.history[0])
	}
}

func TestSearchInHistory(t *testing.T) {
	c, s, typeIn := editing(t, 60)
	c.editor.history = []string{"gamerule pvp true", "say one", "gamerule pvp false", "list"}
	c.editor.recall = 4
	for _, step := range []struct{ name, typed, row string }{
		{"begin", "draft\x12", "(search)`': draft"},
		{"the newest", "pvp", "(search)`pvp': gamerule pvp false"},
		{"the one before", "\x12", "(search)`pvp': gamerule pvp true"},
		{"no more", "\x12", "(nothing)`pvp': gamerule pvp true"},
		{"shorter", back + back + back + "sa", "(search)`sa': say one"},
		{"go on with it", end + "!", "> say one!"},
		{"the draft comes back", "\x12li\x07", "> say one!"},
	} {
		typeIn(step.typed)
		if got := s.text(s.row); got != step.row {
			t.Errorf("%s: got %q, want %q", step.name, got, step.row)
		}
	}
}

func TestHistoryOutlastsTheServer(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".console_history")
	if err := os.WriteFile(path, []byte("1700000000000:say of Paper\nplain\n1700000000001:a\\\\b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := history{path}
	h.add(`say c:\d`)
	h.add("say 한글")
	if got, want := h.load(), []string{"say of Paper", "plain", `a\b`, `say c:\d`, "say 한글"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	for range 3 {
		if err := os.WriteFile(path, []byte(strings.Repeat("1:one\n2:"+strings.Repeat("x", 500)+"\n", 3000)), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := h.load(); len(got) != maxHistory {
			t.Fatalf("%d lines", len(got))
		}
	}
	if about, err := os.Stat(path); err != nil || about.Size() > largestHistory/2 {
		t.Errorf("%v, %v", about, err)
	}
	if got := h.load(); len(got) != maxHistory {
		t.Errorf("%d lines after the file began again", len(got))
	}
}

func TestOutputGoesAboveTheLine(t *testing.T) {
	c, s, typeIn := editing(t, 40)
	typeIn("say 한글" + left)
	const lines = "[12:00:00 INFO]: one\n[12:00:00 INFO]: 둘\n"
	if n, err := io.WriteString(c, lines); n != len(lines) || err != nil {
		t.Errorf("got %d, %v", n, err)
	}
	typeIn("!")
	if got, want := s.all(), `"[12:00:00 INFO]: one" "[12:00:00 INFO]: 둘" "> say 한!글" `; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	s.expect(t, "cursor", "> say 한!글", 9)
	if err := c.Close(); err != nil {
		t.Error(err)
	}
	if got := s.text(s.row); got != "" {
		t.Errorf("the prompt %q is left behind", got)
	}
	if _, err := io.WriteString(c, "bye\r\n"); err != nil || s.text(s.row-1) != "bye" {
		t.Errorf("after closing: %s, %v", s.all(), err)
	}
}

func TestLongLinesScroll(t *testing.T) {
	_, s, typeIn := editing(t, 12)
	typeIn("abcdefghijklm")
	s.expect(t, "end", "> efghijklm", 11)
	typeIn(home)
	s.expect(t, "home", "> abcdefghi", 2)
	typeIn("\x15\x0b" + "가나다라마바사")
	s.expect(t, "korean", "> 라마바사", 10)
	typeIn(home + right)
	s.expect(t, "korean home", "> 가나다라", 4)
}

// Every key must leave one row that shows the text around the cursor, in every width.
func TestRandomKeys(t *testing.T) {
	alphabet := []string{
		"a", "b", " ", "한", "글", "\u1112", "\u1161", "e\u0301", "😀", "\u200d", "漢", left, right, up, down, home, end, del, back,
		"\x17", "\x15", "\x0b", "\x1bb", "\x1bf", "\r",
	}
	random := rand.New(rand.NewPCG(1, 2))
	for columns := range 30 {
		c, s, typeIn := editing(t, columns+5)
		go func() {
			for range c.Lines() {
			}
		}()
		for range 3000 {
			k := alphabet[random.IntN(len(alphabet))]
			if k == "\r" && random.IntN(10) > 0 {
				k = "x"
			}
			typeIn(k)
			e := c.editor
			shown := strings.TrimPrefix(s.text(s.row), prompt)
			whole, before := string(e.line[e.first:]), string(e.line[e.first:e.cursor])
			column := len(prompt)
			for _, r := range before {
				column += cells(r)
			}
			if !strings.HasPrefix(whole, shown) || !strings.HasPrefix(shown, before) || s.column != column {
				t.Fatalf("%d columns, key %q: line %q, cursor %d, first %d; shown %q at %d, want %d", columns+5, k, string(e.line), e.cursor, e.first, shown, s.column, column)
			}
		}
		close(c.lines)
	}
}

func TestKeysMayArriveInPieces(t *testing.T) {
	input := "a한\x1b[1;5C\x1bOA\x1b[3~😀\r\n\x1b\x1b[D\x1bb\xff\x1b[2 q\u0085z"
	var whole []key
	(&decoder{}).decode([]byte(input), func(k key) { whole = append(whole, k) })
	want := []key{'a', '한', keyWordRight, keyUp, keyDelete, '😀', keyEnter, keyLeft, keyWordLeft, 'z'}
	if !slices.Equal(whole, want) {
		t.Fatalf("got %d, want %d", whole, want)
	}
	for size := 1; size < 6; size++ {
		var got []key
		var d decoder
		for piece := range slices.Chunk([]byte(input), size) {
			d.decode(piece, func(k key) { got = append(got, k) })
		}
		if !slices.Equal(got, want) {
			t.Errorf("pieces of %d: got %d", size, got)
		}
	}
}

func TestCompletion(t *testing.T) {
	c, s, typeIn := editing(t, 60)
	answer := map[string][]string{
		"ga": {"gamemode", "gamerule"}, "game": {"gamemode", "gamerule"}, "gamem": {"gamemode"}, "gamemode CRE": {"creative"},
		"give 한": {"한글\x1b[31m"}, "x": nil,
	}
	calls := make(chan string, 1)
	c.Complete(func(line string) []string {
		calls <- line
		return answer[line]
	})
	tab := func() {
		typeIn("\t")
		<-calls
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
			c.mu.Lock()
			busy := c.searching
			c.mu.Unlock()
			if !busy {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("no answer")
			}
		}
	}
	typeIn("ga")
	tab()
	s.expect(t, "common part", "> game", 6)
	tab()
	s.expect(t, "choices", "> game", 6)
	if got := s.text(s.row - 1); got != "gamemode  gamerule" {
		t.Errorf("got %q", got)
	}
	typeIn("m")
	tab()
	s.expect(t, "single choice", "> gamemode ", 11)
	typeIn("CRE")
	tab()
	s.expect(t, "other case", "> gamemode creative ", 20)
	typeIn("\x15give 한")
	tab()
	s.expect(t, "control characters are left out", "> give 한글[31m ", 16)
	typeIn("\x15x")
	tab()
	s.expect(t, "no choice", "> x", 3)
}

func TestKeysWorkWhileCompletionHangs(t *testing.T) {
	c, s, typeIn := editing(t, 60)
	interrupted, asked, answer, answered := false, make(chan struct{}), make(chan struct{}), make(chan struct{})
	c.interrupt = func() { interrupted = true }
	c.Complete(func(string) []string {
		close(asked)
		<-answer
		return []string{"stop"}
	})
	typeIn("st\t")
	<-asked
	typeIn("\top\x03")
	if !interrupted {
		t.Error("Ctrl+C waits for the completion")
	}
	go func() {
		defer close(answered)
		close(answer)
		for busy := true; busy; time.Sleep(time.Millisecond) {
			c.mu.Lock()
			busy = c.searching
			c.mu.Unlock()
		}
	}()
	<-answered
	s.expect(t, "late answer", "> stop", 6)
}

func TestLateCompletionDoesNotReachTheNextLine(t *testing.T) {
	c, s, typeIn := editing(t, 60)
	asked, answer := make(chan struct{}), make(chan []string)
	c.Complete(func(string) []string {
		close(asked)
		return <-answer
	})
	typeIn("\t")
	<-asked
	typeIn("\r")
	answer <- []string{"stop"}
	for busy := true; busy; time.Sleep(time.Millisecond) {
		c.mu.Lock()
		busy = c.searching
		c.mu.Unlock()
	}
	s.expect(t, "next line", "> ", 2)
}

func TestTypingDoesNotAllocate(t *testing.T) {
	c := newConsole(io.Discard, nil)
	c.columns = func() int { return 80 }
	c.editor = &editor{line: []rune("say 한글 and more"), cursor: 5}
	line := []byte("[12:00:00 INFO]: a line of the log\n")
	if n := testing.AllocsPerRun(1000, func() {
		c.press(keyLeft)
		c.press(keyRight)
		_, _ = c.Write(line)
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// Lines of the log wait while a key is handled, so a long text in the search must not take long.
func TestLongTextInTheSearch(t *testing.T) {
	c, s, typeIn := editing(t, 40)
	begun := time.Now()
	typeIn("\x12" + strings.Repeat("ab", maxLine/2-1) + "한c")
	for range 100 {
		if _, err := c.Write([]byte("a line\n")); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(begun); took > 30*time.Second {
		t.Errorf("took %v", took)
	}
	s.expect(t, "the end is shown", "ababababababab한c': ", 20)
}

// FuzzKeys types whatever a terminal may send. The pieces in which it arrives make no difference.
func FuzzKeys(f *testing.F) {
	f.Add([]byte("a한\x1b[1;5C\x1bOA\x1b[3~😀\r\n\x1b\x1b[D\x1bb\xff\x1b[2 q\u0085z"), uint8(3), uint8(40))
	f.Fuzz(func(t *testing.T, input []byte, size, columns uint8) {
		var whole, parts []key
		(&decoder{}).decode(input, func(k key) { whole = append(whole, k) })
		var d decoder
		for piece := range slices.Chunk(input, int(size)+1) {
			d.decode(piece, func(k key) { parts = append(parts, k) })
		}
		if !slices.Equal(parts, whole) {
			t.Errorf("got %d in pieces and %d at once", parts, whole)
		}
		c := newConsole(io.Discard, nil)
		c.columns = func() int { return int(columns) }
		c.editor = &editor{history: []string{"say hi", "stop"}}
		go func() {
			for range c.Lines() {
			}
		}()
		for _, k := range whole {
			c.press(k)
		}
		close(c.lines)
	})
}
