package profiles

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type answer func(*http.Request) (int, string)

func (f answer) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := f(r)
	if code == 0 {
		return nil, errors.New("no connection")
	}
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(strings.NewReader(body))}, nil
}

const lookup = "https://accounts.example/name/"

func service(f answer) Service {
	return Service{Client: &http.Client{Transport: f}, Where: func(context.Context) (string, string, error) { return lookup, "", nil }}
}

func TestLookupInAList(t *testing.T) {
	body := `[{"id":"00112233445566778899aabbccddeeff","name":"Steve"}]`
	s := service(func(r *http.Request) (int, string) {
		if b, _ := io.ReadAll(r.Body); r.Method != http.MethodPost || r.URL.String() != "https://a.example/list" || string(b) != `["steve"]` {
			t.Errorf("%s %s %s", r.Method, r.URL, b)
		}
		return 200, body
	})
	s.Where = func(context.Context) (string, string, error) { return "", "https://a.example/list", nil }
	if p, err := s.Lookup(t.Context(), "steve"); err != nil || p.Name != "Steve" || p.ID[15] != 0xFF {
		t.Errorf("got %+v, %v", p, err)
	}
	body = "[]"
	if _, err := s.Lookup(t.Context(), "steve"); !errors.Is(err, ErrUnknown) {
		t.Errorf("nobody: %v", err)
	}
}

func TestLookup(t *testing.T) {
	asked := ""
	p, err := service(func(r *http.Request) (int, string) {
		asked = r.URL.String()
		return 200, `{"id":"00112233445566778899aabbccddeeff","name":"Steve"}`
	}).Lookup(t.Context(), "steve")
	if err != nil || p.Name != "Steve" || p.ID[1] != 0x11 || p.ID[15] != 0xFF {
		t.Errorf("got %+v, %v", p, err)
	}
	if asked != lookup+"steve" {
		t.Errorf("asked %s", asked)
	}
}

func TestLookupFails(t *testing.T) {
	for name, c := range map[string]struct {
		code    int
		body    string
		unknown bool
	}{
		"nobody": {404, `{"errorMessage":"no profile"}`, true}, "empty": {204, "", true}, "busy": {429, "", false}, "offline": {},
		"no json": {200, "<html>", false}, "no id": {200, `{"name":"Steve"}`, false}, "short id": {200, `{"id":"12","name":"Steve"}`, false},
		"no name": {200, `{"id":"00112233445566778899aabbccddeeff"}`, false},
	} {
		_, err := service(func(*http.Request) (int, string) { return c.code, c.body }).Lookup(t.Context(), "Steve")
		if err == nil || errors.Is(err, ErrUnknown) != c.unknown || !strings.Contains(err.Error(), `"Steve"`) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestNamesThatNobodyHas(t *testing.T) {
	for _, name := range []string{"", "a b", "../x", "seventeen_letters_", "한글"} {
		_, err := service(func(*http.Request) (int, string) {
			t.Errorf("%q was sent", name)
			return 0, ""
		}).Lookup(t.Context(), name)
		if !errors.Is(err, ErrUnknown) {
			t.Errorf("%q: got %v", name, err)
		}
	}
}
