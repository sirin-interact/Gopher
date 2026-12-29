package text

import (
	"net/url"
	"strings"
	"unicode"
)

// IsWebAddress reports whether clients can open an address. They cannot read a text with one that is no URI.
func IsWebAddress(s string) bool {
	scheme, rest, _ := strings.Cut(s, "://")
	if scheme = strings.ToLower(scheme); scheme != "http" && scheme != "https" || rest == "" {
		return false
	}
	if strings.HasPrefix(rest, "[") { // an IPv6 address, here without a zone
		if u, err := url.Parse(s); err == nil && !strings.Contains(u.Host, "%") {
			_, rest, _ = strings.Cut(rest, "]")
		}
	}
	query, fragment := false, false
	for i, r := range rest {
		switch r {
		case '#':
			if fragment {
				return false
			}
			query, fragment = true, true
		case '?':
			query = true
		case '[', ']':
			if !query {
				return false
			}
		case '%':
			if i+2 >= len(rest) || !isHex(rest[i+1]) || !isHex(rest[i+2]) {
				return false
			}
		case ' ', '"', '<', '>', '\\', '^', '`', '{', '|', '}':
			return false
		default:
			if unicode.IsControl(r) || r > unicode.MaxASCII && unicode.Is(unicode.Z, r) {
				return false
			}
		}
	}
	return true
}

func isHex(c byte) bool { return '0' <= c && c <= '9' || 'a' <= c|0x20 && c|0x20 <= 'f' }
