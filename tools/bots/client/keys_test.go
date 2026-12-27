package client

import (
	"bytes"
	"crypto/ecdh"
	"encoding/hex"
	"testing"
)

// The values come from the key schedule of the official server.
func TestKeyExchange(t *testing.T) {
	count := func(first byte) []byte {
		b := make([]byte, 32)
		for i := range b {
			b[i] = first + byte(i)
		}
		return b
	}
	private := func(raw []byte) *ecdh.PrivateKey {
		k, err := ecdh.X25519().NewPrivateKey(raw)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	server := private(count(0x01))
	offer := keyOffer{salt: 0x1122334455667788, serverID: "server", key: append(bytes.Clone(keyHeader), server.PublicKey().Bytes()...), authenticate: true}
	keys, answer, err := offer.acceptWith("Steve", private(count(0x41)))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := hex.EncodeToString(answer.digest), "eded13727aae66ecc6d930391aa4bfbffe42ace40b0ad79f27b6bf2c19c13d10"; got != want {
		t.Errorf("digest is %s, want %s", got, want)
	}
	if got, want := keys.serverID, "0NMBNJNT03S3I9URKVOJ9GJNS09QQPFAUKJ3LD3P"; got != want {
		t.Errorf("server id is %s, want %s", got, want)
	}
	if got, want := hex.EncodeToString(startVectors(answer.digest)), "390f067effec9ce327ab1e080f87809c443801899e68ab479d23c6c749394216"; got != want {
		t.Errorf("start vectors are %s, want %s", got, want)
	}
	offer.key = offer.key[1:]
	if _, _, err := offer.accept("Steve"); err == nil {
		t.Error("a malformed key was accepted")
	}
}
