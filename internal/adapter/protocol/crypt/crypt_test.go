package crypt

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func unhex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestX25519Vectors(t *testing.T) {
	for _, v := range []struct {
		salt                                              int64
		name, private, client, digest, id, plain, encoded string
	}{
		{1234605616436508552, "Steve",
			"0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20",
			"302a300506032b656e03210064b101b1d0be5a8704bd078f9895001fc03e8e9f9522f188dd128d9846d48466",
			"eded13727aae66ecc6d930391aa4bfbffe42ace40b0ad79f27b6bf2c19c13d10",
			"0NMBNJNT03S3I9URKVOJ9GJNS09QQPFAUKJ3LD3P",
			"68656c6c6f20676f706865722c2068656c6c6f20676f70686572",
			"e233181bf59374e5e8c516cd3c69f431a653e65544d57a3d20fb"},
		{-5, "Alex_01",
			"08090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f2021222324252627",
			"302a300506032b656e03210077458cb5dccdfd9127cfc5a5ce348368d630a9491b784747b72aaff901e76855",
			"7a35f90cf5e8a451a8a52b869a6939102ec3234ba536f5ae20c906d30badce7b",
			"AE9AB6D3JGO8J2PJVS2TTQGPGI1RDMAT1K4S1PP7",
			"68656c6c6f20676f706865722c2068656c6c6f20676f70686572",
			"4ae0c8127c71411477ea9386225665d311cff135a6984ab31314"},
	} {
		key, err := ecdh.X25519().NewPrivateKey(unhex(t, v.private))
		if err != nil {
			t.Fatal(err)
		}
		x := &X25519{Protocol: 779, ServerID: "server", Salt: v.salt, Authenticate: true, key: key}
		s, err := x.Finish(v.name, unhex(t, v.client), unhex(t, v.digest))
		if err != nil {
			t.Fatal(v.name, err)
		}
		if s.ServerID != v.id {
			t.Errorf("%s: server id %s", v.name, s.ServerID)
		}
		got := unhex(t, v.plain)
		if s.Encrypt.XORKeyStream(got, got); hex.EncodeToString(got) != v.encoded {
			t.Errorf("%s: cipher text %x", v.name, got)
		}
		bad := unhex(t, v.digest)
		bad[0] ^= 1
		if _, err := x.Finish(v.name, unhex(t, v.client), bad); !errors.Is(err, ErrVerify) {
			t.Errorf("%s: forged digest gave %v", v.name, err)
		}
	}
}

func TestX25519RejectsBadKeys(t *testing.T) {
	x, err := NewX25519(779, "server", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range [][]byte{nil, make([]byte, 44), append(bytes.Clone(spkiPrefix), make([]byte, 32)...)} {
		if _, err := x.Finish("a", k, make([]byte, 32)); !errors.Is(err, ErrPublicKey) {
			t.Errorf("%x: %v", k, err)
		}
	}
}

func TestRSA(t *testing.T) {
	r, err := NewRSA()
	if err != nil {
		t.Fatal(err)
	}
	secret, challenge := bytes.Repeat([]byte{7}, 16), []byte{1, 2, 3, 4}
	encSecret, _ := rsa.EncryptPKCS1v15(rand.Reader, &r.key.PublicKey, secret)
	encChallenge, _ := rsa.EncryptPKCS1v15(rand.Reader, &r.key.PublicKey, challenge)
	s, err := r.Finish("", challenge, encSecret, encChallenge)
	if err != nil {
		t.Fatal(err)
	}
	peer, _ := NewDecrypter(secret, secret)
	msg := []byte("hello")
	s.Encrypt.XORKeyStream(msg, msg)
	if peer.XORKeyStream(msg, msg); string(msg) != "hello" {
		t.Errorf("got %q", msg)
	}
	if _, err := r.Finish("", []byte{9, 9, 9, 9}, encSecret, encChallenge); !errors.Is(err, ErrVerify) {
		t.Error(err)
	}
}

func TestSignedHex(t *testing.T) {
	for in, want := range map[string]string{
		"Notch": "4ed1f46bbe04bc756bcb17c0c7ce3e4632f06a48",
		"jeb_":  "-7c9d5b0044c130109a5d7b5fb5c317c02b4e28c1",
		"simon": "88e16a1019277b15d58faf0541e11910eb756f6",
	} {
		h := sha1.Sum([]byte(in))
		if got := signedHex(h[:]); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func goldens[T any](t *testing.T, version string) []T {
	t.Helper()
	dir := os.Getenv("GOPHER_GOLDEN")
	if dir == "" {
		t.Skip("GOPHER_GOLDEN is not set")
	}
	b, err := os.ReadFile(filepath.Join(dir, version, "core", "crypto.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Vectors []T }
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	return f.Vectors
}

func TestGoldenX25519(t *testing.T) {
	type vector struct {
		Name, ClientName, ServerID                                        string
		Protocol                                                          int32
		Salt                                                              string
		ShouldAuthenticate                                                bool
		ServerPrivateRaw, ServerPublicSpki, ClientPublicSpki              string
		KeyServerToClient, KeyClientToServer                              string
		IntegrityDigest, IvServerToClient, IvClientToServer               string
		SessionServiceServerID, PlainServerToClient, CipherServerToClient string
	}
	for _, v := range goldens[vector](t, "26.4.1") {
		key, err := ecdh.X25519().NewPrivateKey(unhex(t, v.ServerPrivateRaw))
		if err != nil {
			t.Fatal(err)
		}
		salt, err := strconv.ParseInt(v.Salt, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		x := &X25519{Protocol: v.Protocol, ServerID: v.ServerID, Salt: salt, Authenticate: v.ShouldAuthenticate, key: key}
		if got := hex.EncodeToString(x.PublicKey()); got != v.ServerPublicSpki {
			t.Errorf("%s: public key %s", v.Name, got)
		}
		s, err := x.Finish(v.ClientName, unhex(t, v.ClientPublicSpki), unhex(t, v.IntegrityDigest))
		if err != nil {
			t.Fatal(v.Name, err)
		}
		if s.ServerID != v.SessionServiceServerID {
			t.Errorf("%s: session id %s", v.Name, s.ServerID)
		}
		text := unhex(t, v.PlainServerToClient)
		if s.Encrypt.XORKeyStream(text, text); hex.EncodeToString(text) != v.CipherServerToClient {
			t.Errorf("%s: cipher text %x", v.Name, text)
		}
		client := newSimple(unhex(t, v.KeyClientToServer), unhex(t, v.IvClientToServer))
		sent := client.encrypt([]byte("options applied"))
		if s.Decrypt.XORKeyStream(sent, sent); string(sent) != "options applied" {
			t.Errorf("%s: decrypted %q", v.Name, sent)
		}
	}
}

func TestGoldenRSA(t *testing.T) {
	type vector struct {
		Name, ServerID, ServerPrivatePkcs8, ServerPublicSpki   string
		Secret, Challenge, EncryptedSecret, EncryptedChallenge string
		SessionServiceServerID, Plain, Cipher                  string
	}
	for _, version := range []string{"1.21.11", "26.1.2", "26.2", "26.3"} {
		for _, v := range goldens[vector](t, version) {
			key, err := x509.ParsePKCS8PrivateKey(unhex(t, v.ServerPrivatePkcs8))
			if err != nil {
				t.Fatal(err)
			}
			r := &RSA{key.(*rsa.PrivateKey), unhex(t, v.ServerPublicSpki)}
			s, err := r.Finish(v.ServerID, unhex(t, v.Challenge), unhex(t, v.EncryptedSecret), unhex(t, v.EncryptedChallenge))
			if err != nil {
				t.Fatal(version, v.Name, err)
			}
			if s.ServerID != v.SessionServiceServerID {
				t.Errorf("%s %s: session id %s", version, v.Name, s.ServerID)
			}
			text := unhex(t, v.Plain)
			if s.Encrypt.XORKeyStream(text, text); hex.EncodeToString(text) != v.Cipher {
				t.Errorf("%s %s: cipher text %x", version, v.Name, text)
			}
			if s.Decrypt.XORKeyStream(text, text); hex.EncodeToString(text) != v.Plain {
				t.Errorf("%s %s: plain text %x", version, v.Name, text)
			}
		}
	}
}
