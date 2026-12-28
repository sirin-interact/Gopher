package cmds

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
)

// lang shows a message as its key and arguments, for every message in testdata/messages.txt.
var lang = func() *command.Lang {
	messages := map[string]string{}
	for _, l := range lines("testdata/messages.txt") {
		k, count, _ := strings.Cut(l, " ")
		n, err := strconv.Atoi(count)
		if err != nil {
			panic(err)
		}
		messages[k] = k
		if n > 0 {
			messages[k] += "(" + strings.TrimSuffix(strings.Repeat("%s, ", n), ", ") + ")"
		}
	}
	b, err := json.Marshal(messages)
	if err != nil {
		panic(err)
	}
	l, err := command.ParseLang(b, nil)
	if err != nil {
		panic(err)
	}
	return l
}()

func lines(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// anyone may do what level says.
type anyone int

func (a anyone) May(level int, _ string) bool { return int(a) >= level }

// lineSource takes a leading ! as somebody without rights, as in the recorded files.
func lineSource(line string) (string, command.Source) {
	if rest, ok := strings.CutPrefix(line, "!"); ok {
		return rest, anyone(command.Everyone)
	}
	return line, anyone(command.Owner)
}

// Reading NBT fails for the same lines as in vanilla, but words the reason in its own way.
func aboutNBT(key string) bool {
	return strings.HasPrefix(key, "snbt.") || strings.HasPrefix(key, "argument.nbt.") || key == "argument.literal.incorrect" || key == "argument.id.invalid" ||
		key == "argument.component.invalid" || key == "argument.style.invalid"
}

// TestParseLikeVanilla compares with testdata/parse.txt, recorded from the parser of 26.4.1:
// the line, "ok" or the key of the failure, its place and its arguments.
func TestParseLikeVanilla(t *testing.T) {
	c := New(newGame().env())
	for _, l := range lines("testdata/parse.txt") {
		fields := strings.Split(l, "\t")
		line, src := lineSource(fields[0])
		_, err := command.Parse(c.root, line, src)
		got := []string{fields[0], "ok"}
		var failure *command.Error
		if errors.As(err, &failure) {
			got = []string{fields[0], failure.Key, strconv.Itoa(failure.At)}
			if strings.HasSuffix(failure.Key, ".malformed") {
				failure.Args = failure.Args[:1]
			}
			if args := recorded(failure.Args); args != "" {
				got = append(got, args)
			}
		}
		if len(fields) > 2 && len(got) > 2 && aboutNBT(fields[1]) && aboutNBT(got[1]) {
			continue
		}
		if !slices.Equal(got, fields) {
			t.Errorf("got  %q\nwant %q", got, fields)
		}
	}
}

// recorded writes arguments the way the file has them.
func recorded(args []any) string {
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, len(args))
	for i, a := range args {
		b, _ := json.Marshal(a)
		parts[i] = string(b)
		switch f := a.(type) {
		case float32:
			parts[i] = float(float64(f), 32)
		case float64:
			parts[i] = float(f, 64)
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func float(f float64, bits int) string {
	if s := strconv.FormatFloat(f, 'g', -1, bits); f > 0 && f < 1e-3 {
		return s
	}
	s := strconv.FormatFloat(f, 'f', -1, bits)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// TestSuggestLikeVanilla compares with testdata/suggest.txt: the line, where suggestions start, -1 for none, and the
// suggestions. Entries this test's tiny registries do not have were left out.
func TestSuggestLikeVanilla(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.boards.Main().AddTeam("red")
	g.boards.Main().AddTeam("blue")
	for _, l := range lines("testdata/suggest.txt") {
		fields := strings.Split(l, "\t")
		line, src := lineSource(fields[0])
		start, found := command.Suggest(c.root, line, src, []string{"Alice", "Bob", "alex_1"})
		var got []string
		for _, s := range found {
			got = append(got, s.Text)
		}
		want := fields[2:]
		if fields[1] == "-1" {
			if len(got) > 0 {
				t.Errorf("%q: got %q, want nothing", fields[0], got)
			}
			continue
		}
		slices.Sort(got)
		slices.Sort(want)
		if strconv.Itoa(start) != fields[1] && len(want) > 0 || !slices.Equal(got, want) {
			t.Errorf("%q\n got %d %q\nwant %s %q", fields[0], start, got, fields[1], want)
		}
	}
}
