package capture

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.capture")
	w, err := Create(path, 779)
	if err != nil {
		t.Fatal(err)
	}
	sent := []Packet{{"handshake", false, []byte{0, 1}}, {"login", true, []byte{2}}, {"play", true, bytes.Repeat([]byte{7}, 70_000)}, {"configuration", false, nil}}
	for _, p := range sent {
		w.Record(p.State, p.Clientbound, p.Data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	protocol, got, err := Read(path)
	if err != nil || protocol != 779 || len(got) != len(sent) {
		t.Fatalf("protocol %d, %d packets, %v", protocol, len(got), err)
	}
	for i, p := range got {
		if p.State != sent[i].State || p.Clientbound != sent[i].Clientbound || !bytes.Equal(p.Data, sent[i].Data) {
			t.Errorf("packet %d is %s %v with %d bytes", i, p.State, p.Clientbound, len(p.Data))
		}
	}
	if w, err = Create(filepath.Join(t.TempDir(), "y.capture"), 779); err != nil {
		t.Fatal(err)
	}
	if w.Record("lobby", true, nil); w.Close() == nil {
		t.Error("a packet of an unknown state was recorded")
	}
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"empty": {}, "other": []byte("not a capture"), "cut": whole[:len(whole)-6], "state": append(whole[:len(whole)-5:len(whole)-5], 9, 0, 0, 0, 0)} {
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Read(path); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
