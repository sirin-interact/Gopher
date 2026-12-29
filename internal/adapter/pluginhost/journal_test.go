package pluginhost

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func framed(level, thread, tag, text string) string {
	return "\x02" + strings.Join([]string{level, thread, tag, text}, "\x1f") + "\x03\n"
}

// TestJournalAfterAKilledHost: the next host writes into the same journal.
func TestJournalAfterAKilledHost(t *testing.T) {
	var got []string
	j := NewJournal(func(e Entry) { got = append(got, e.Thread+"|"+e.Tag+"|"+e.Text) }, nil)
	for _, part := range []string{"\x02I\x1fServer thread\x1fShop\x1fcut o", "\x02I\x1fMain\x1f\x1fnew host\x03\n", "\x02W", "\x02I\x1fMain\x1f\x1fand another\x03\n"} {
		if _, err := j.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"Server thread|Shop|cut o", "Main||new host", "||W", "Main||and another"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestJournal(t *testing.T) {
	in := "Picked up _JAVA_OPTIONS: -Xmx1G\nOpenJDK 64-Bit Server VM warning: Sharing is off\r\n\n" +
		framed("I", "Server thread", "LuckPerms", "Hello") +
		"half a line" + framed("E", "worker", "", "It broke\njava.lang.Error\n\tat a.B.c") +
		framed("W", "a", "b", "") + framed("D", "a", "b", "quiet") +
		"\x02nonsense\x03\n" + "caf\xe9\n" + framed("I", "a", "b", "c\x1fd") + "the end"
	want := []Entry{
		{Info, "", "", "Picked up _JAVA_OPTIONS: -Xmx1G"},
		{Warning, "", "", "OpenJDK 64-Bit Server VM warning: Sharing is off"},
		{Info, "Server thread", "LuckPerms", "Hello"},
		{Info, "", "", "half a line"},
		{Failure, "worker", "", "It broke\njava.lang.Error\n\tat a.B.c"},
		{Warning, "a", "b", ""},
		{Debug, "a", "b", "quiet"},
		{Info, "", "", "nonsense"},
		{Info, "", "", "caf\ufffd"},
		{Info, "a", "b", "c\x1fd"},
	}
	for size := range len(in) {
		var got []Entry
		j := NewJournal(func(e Entry) { got = append(got, e) }, nil)
		for part := range slices.Chunk([]byte(in), size+1) {
			if n, err := j.Write(part); n != len(part) || err != nil {
				t.Fatalf("wrote %d of %d bytes, %v", n, len(part), err)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("in pieces of %d bytes:\n got %q\nwant %q", size+1, got, want)
		}
	}
}

func TestJournalWithoutEnd(t *testing.T) {
	lines := 0
	j := NewJournal(func(e Entry) { lines++ }, nil)
	piece := bytes.Repeat([]byte("x"), 1<<16)
	for range 40 {
		if _, err := j.Write(piece); err != nil {
			t.Fatal(err)
		}
		if len(j.pending) > longestEntry {
			t.Fatalf("%d bytes wait for an end", len(j.pending))
		}
	}
	if lines == 0 {
		t.Error("nothing was written")
	}
}

func TestOrdersOfTheHost(t *testing.T) {
	var orders []Order
	lines := 0
	j := NewJournal(func(Entry) { lines++ }, func(o Order) { orders = append(orders, o) })
	j.Write([]byte("\x02L\x1f1\x03\n\x02K\x1f7\x03\n\x02N\x1f8\x03\n\x02I\x1fmain\x1f\x1fhello\x03\n\x02L\x1f0\x03\n"))
	if want := []Order{{Listening: true}, {Verdict: true, Number: 7, Keep: true}, {Verdict: true, Number: 8}, {}}; !slices.Equal(orders, want) || lines != 1 {
		t.Fatalf("%+v and %d lines", orders, lines)
	}
}
