package nbt

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// What the official server says about each form, and in front of what: | is the place.
func TestReasonsAsMeasured(t *testing.T) {
	const literal, parser = "argument.literal.incorrect ", "snbt.parser."
	for form, want := range map[string]string{
		"256ub|": parser + "number_parse_failure out of range: 256", "200b|": parser + `number_parse_failure Value out of range. Value:"200" Radix:10`,
		"[B;1,2b,300]|": parser + `number_parse_failure Value out of range. Value:"300" Radix:10`, "1_|": literal + "(", "01|": literal + ".", "3000000000|": literal + ".",
		"2147483648|": literal + ".", "9223372036854775808|": literal + ".", "{a:1|": literal + ".", "[1,2|": literal + ".", "[1 |2]": literal + ".", `{"":1|}`: literal + ".",
		"0x|": parser + "expected_hex_numeral", `"\N{Nothing}|"`: parser + "invalid_character_name", `"\|q"`: literal + "b", `"a|`: parser + "invalid_string_contents",
		"|ä": parser + "expected_unquoted_string", "{a:|}": parser + "expected_unquoted_string", `bool("a")|`: parser + "expected_number_or_boolean",
		"bool()|": parser + "no_such_operation bool/0", "foo(1)|": parser + "no_such_operation foo/1", `uuid("x")|`: parser + "expected_string_uuid",
		"{|,}": literal + `"`, "{|:1}": literal + `"`, "{a|}": literal + ":", "{a |b:2}": literal + ":", "{a:1 b|:2}": literal + ",", "[|,]": literal + "B", "[X|;1]": literal + "(",
		"[I;1L]|": parser + "invalid_array_element_type", "[I;1|.0]": literal + "u|U", "[B;|true,false]": literal + "+",
		// The first part is a value, and what follows it is not understood.
		"1|e400": "", "1|e400f": "", "1.5|b": "", "3e2|b": "", "a|:b": "", "{a:1}|}": "",
		"255ub|": "", "0xFFb|": "", "0b11|": "", "0b|": "", "1_000|": "", "_1|": "", ".5|": "", "5.|": "", "1uL|": "", "1sL|": "", "bool(2)|": "", "TRUE|": "", "{a:1,a:2}|": "",
		"{1:2}|": "", `[1,2b,"x"]|`: "", "[I;1,2b]|": "", "[L;1,2]|": "", "[I]|": "", "[1,]|": "", "{a:1,}|": "", `uuid("00000000-0000-0001-0000-000000000002")|`: "",
	} {
		at := strings.Index(strings.Replace(form, "u|U", "", 1), "|")
		v, n, err := ParsePrefix(form[:at] + form[at+1:])
		var wrong *SyntaxError
		got := ""
		if errors.As(err, &wrong) {
			n, got = wrong.Pos, strings.TrimSuffix(wrong.Key+" "+strings.TrimSuffix(fmt.Sprintln(wrong.Args...), "\n"), " ")
		}
		if got != want || n != at || (err == nil) != (want == "") {
			t.Errorf("%s: %v, %q at %d, want %q", form, v, got, n, want)
		}
	}
}
