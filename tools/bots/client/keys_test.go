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
	offer := keyOffer{protocol: 779, salt: 0x1122334455667788, serverID: "server", key: append(bytes.Clone(keyHeader), server.PublicKey().Bytes()...), authenticate: true}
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

// The values come from the encryption classes of the official server of 1.21.11.
func TestSharedSecret(t *testing.T) {
	unhex := func(s string) []byte {
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	public := unhex("30819f300d06092a864886f70d010101050003818d0030818902818100d428490d52b4c48ce62ea09806f7effcb98c4debc979f4157f0d0466b9efb8ae74809b40" +
		"b5c952445ac2c2dcd52caeadd72f64e04bfb58c885f0b7634ce5d57804d6272cdfc7ddd566ec78cc3bd43ac3d60c3de95835e38b1fc5f1ee1d7771cba084d9892efba0de38b58931" +
		"923e47644a4f4e292570632c9150a560b5f3edb70203010001")
	k, err := sharedKeys("", public, unhex("3f464d545b626970777e858c939aa1a8"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "16dc85f8d2694f298cad2b1b4663afd68da378f"; k.serverID != want {
		t.Errorf("server id is %s, want %s", k.serverID, want)
	}
	text := []byte("hello gopher, hello gopher")
	k.encrypt.XORKeyStream(text, text)
	if got, want := hex.EncodeToString(text), "04739fb8ec30f458083a32a445dbd1431706afee67c2b87577e4"; got != want {
		t.Errorf("encrypted to %s, want %s", got, want)
	}
	for name, want := range map[string]string{"Notch": "4ed1f46bbe04bc756bcb17c0c7ce3e4632f06a48", "jeb_": "-7c9d5b0044c130109a5d7b5fb5c317c02b4e28c1"} {
		if got := hashLikeJava([]byte(name)); got != want {
			t.Errorf("hash of %s is %s, want %s", name, got, want)
		}
	}
}
