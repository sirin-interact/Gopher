package cli

import (
	"fmt"
	"os"
	"strings"
)

// argumentFile returns what a file such as @user_jvm_args.txt adds to the start line, by the rules of the java command: spaces and line ends
// separate, quotes keep them, # begins a comment, and inside of quotes \ stands before a letter for something else.
func argumentFile(name string) ([]string, error) {
	content, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("argument file: %w", err)
	}
	var all []string
	var arg strings.Builder
	quote, begun := byte(0), false
	end := func() {
		if begun {
			all = append(all, arg.String())
		}
		arg.Reset()
		begun = false
	}
	text := strings.TrimPrefix(string(content), "\ufeff")
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case quote != 0 && c == '\\' && i+1 < len(text):
			i++
			switch text[i] {
			case 'n':
				arg.WriteByte('\n')
			case 't':
				arg.WriteByte('\t')
			case 'r':
				arg.WriteByte('\r')
			case 'f':
				arg.WriteByte('\f')
			case '\r', '\n': // the line goes on without the spaces in front of the next one
				i += len(text[i:]) - len(strings.TrimLeft(text[i:], " \t\r\n\f")) - 1
			default:
				arg.WriteByte(text[i])
			}
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\''):
			quote, begun = c, true
		case quote == 0 && c == '#':
			if rest := strings.IndexByte(text[i:], '\n'); rest >= 0 {
				i += rest - 1
			} else {
				i = len(text)
			}
		case quote == 0 && strings.IndexByte(" \t\r\n\f", c) >= 0:
			end()
		default:
			arg.WriteByte(c)
			begun = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("argument file: %s: a quote has no end", name)
	}
	end()
	return all, nil
}
