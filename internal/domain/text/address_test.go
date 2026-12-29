package text

import "testing"

func TestIsWebAddress(t *testing.T) {
	for _, s := range []string{
		"https://a.b", "http://a.b:80/c?d=e&f#g", "HTTPS://a.b/%20#c", "https://a.b/ü", "https://a.b/?a[]=1#[c]?", "https://a.b/~c;d=(e)*!$',@+", "https://a.b/%Af",
		"https://[::1]", "https://[2001:db8::1]:80/a", "http://[::ffff:1.2.3.4]/?a#b",
	} {
		if !IsWebAddress(s) {
			t.Errorf("refused %q", s)
		}
	}
	for _, s := range []string{
		"", "a.b", "https:", "https://", "ftp://a.b", "httpſ://a.b", "javascript:x", " https://a.b", "https://a.b/c d", "https://a.b/{c}", "https://a.b/c|d", `https://a.b/"c"`,
		"https://a.b/<c>", `https://a.b\c`, "https://a.b/c^d", "https://a.b/c`d", "https://a.b/[c]", "https://a.b/#c#d", "https://a.b/%", "https://a.b/%2", "https://a.b/?%zz",
		"https://a.b/%2g", "https://a.b/\n", "https://a.b/\x7f", "https://a.b/\u0085", "https://a.b/\u00a0", "https://a.b/\u2028",
		"https://[x]/", "https://[1.2.3.4]/", "https://[::1", "https://[::1]x/", "https://[::1]:x/", "https://[::1]/[a]", "https://[::1]/a b", "https://[fe80::1%25a-b]/",
	} {
		if IsWebAddress(s) {
			t.Errorf("accepted %q", s)
		}
	}
}
