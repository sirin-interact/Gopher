package client

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
)

const (
	keyHeaderSize = 12 // of an X25519 key in its X.509 form
	ivSize        = 16
	sessionSize   = 25
)

var (
	keyHeader = []byte{0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x6e, 0x03, 0x21, 0x00}
	saltTail  = []byte{0x2c, 0x57, 0xd3, 0x11, 0xd9, 0xda, 0xf2, 0x87, 0x73, 0x38, 0x2f, 0x89, 0x2c, 0x0a, 0x48, 0xfc, 0x5e, 0x4a, 0xc3, 0x55, 0x53, 0x3c, 0x9a, 0x90}
)

// keyOffer is the server's half of the key exchange.
type keyOffer struct {
	protocol     int32
	salt         int64
	serverID     string
	key          []byte
	authenticate bool
}

type keyAnswer struct{ key, digest []byte }

type keys struct {
	encrypt, decrypt *crypt.CFB8
	serverID         string // under which the session service knows this login
}

func (o *keyOffer) accept(name string) (*keys, keyAnswer, error) {
	own, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, keyAnswer{}, fmt.Errorf("key exchange: %w", err)
	}
	return o.acceptWith(name, own)
}

func (o *keyOffer) acceptWith(name string, own *ecdh.PrivateKey) (*keys, keyAnswer, error) {
	raw, ok := bytes.CutPrefix(o.key, keyHeader)
	if !ok {
		return nil, keyAnswer{}, errors.New("key exchange: the server's key is not an X25519 key")
	}
	peer, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, keyAnswer{}, fmt.Errorf("key exchange: %w", err)
	}
	shared, err := own.ECDH(peer)
	if err != nil {
		return nil, keyAnswer{}, fmt.Errorf("key exchange: %w", err)
	}
	salt := binary.BigEndian.AppendUint64(nil, uint64(o.salt))
	secret, err := hkdf.Extract(sha256.New, shared, append(bytes.Clone(salt), saltTail...))
	if err != nil {
		return nil, keyAnswer{}, fmt.Errorf("key exchange: %w", err)
	}
	parties := ";a=" + o.serverID + ";b=" + name
	expand := func(use string, size int) []byte {
		b, e := hkdf.Expand(sha256.New, secret, use, size)
		if e != nil {
			err = e
		}
		return b
	}
	version := fmt.Sprintf(";protocol=%d", o.protocol)
	fromServer, toServer := expand("a_to_b"+parties+version, ivSize), expand("b_to_a"+parties+version, ivSize)
	prove, verify := expand("authenticate"+parties, sha256.Size), expand("verify"+parties, sha256.Size)
	if err != nil {
		return nil, keyAnswer{}, fmt.Errorf("key exchange: %w", err)
	}
	mode := byte(2)
	if o.authenticate {
		mode = 1
	}
	answer := keyAnswer{key: append(bytes.Clone(keyHeader), own.PublicKey().Bytes()...)}
	answer.digest = sign(verify, binary.BigEndian.AppendUint32(nil, uint32(o.protocol)), salt, []byte{mode}, []byte(o.serverID), o.key,
		[]byte(name), answer.key)
	k := &keys{serverID: base32.HexEncoding.EncodeToString(sign(prove, o.key, answer.key)[:sessionSize])}
	ivs := startVectors(answer.digest)
	if k.decrypt, err = crypt.NewDecrypter(fromServer, ivs[:ivSize]); err != nil {
		return nil, keyAnswer{}, fmt.Errorf("key exchange: %w", err)
	}
	if k.encrypt, err = crypt.NewEncrypter(toServer, ivs[ivSize:]); err != nil {
		return nil, keyAnswer{}, fmt.Errorf("key exchange: %w", err)
	}
	return k, answer, nil
}

// newSecret makes a key for both directions and encrypts it for the server. The proof is the challenge in the same form.
func newSecret(serverID string, public, challenge []byte) (k *keys, secret, proof []byte, err error) {
	parsed, err := x509.ParsePKIXPublicKey(public)
	server, ok := parsed.(*rsa.PublicKey)
	if err != nil || !ok {
		return nil, nil, nil, errors.New("key exchange: the server's key is not an RSA key")
	}
	key := make([]byte, ivSize)
	rand.Read(key)
	if secret, err = rsa.EncryptPKCS1v15(rand.Reader, server, key); err == nil {
		proof, err = rsa.EncryptPKCS1v15(rand.Reader, server, challenge)
	}
	if err == nil {
		k, err = sharedKeys(serverID, public, key)
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("key exchange: %w", err)
	}
	return k, secret, proof, nil
}

func sharedKeys(serverID string, public, secret []byte) (k *keys, err error) {
	k = &keys{serverID: hashLikeJava(slices.Concat([]byte(serverID), secret, public))}
	if k.encrypt, err = crypt.NewEncrypter(secret, secret); err == nil {
		k.decrypt, err = crypt.NewDecrypter(secret, secret)
	}
	return k, err
}

// hashLikeJava prints a hash as a number, which is negative when the first bit is set.
func hashLikeJava(b []byte) string {
	digest := sha1.Sum(b)
	number := new(big.Int).SetBytes(digest[:])
	if digest[0] >= 1<<7 {
		number.Sub(number, new(big.Int).Lsh(big.NewInt(1), 8*sha1.Size))
	}
	return number.Text(16)
}

func sign(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(bytes.Join(parts, []byte{'+'}))
	return h.Sum(nil)
}

// startVectors repeats what the game does: Java's random generator, seeded with Java's hash of the digest.
func startVectors(digest []byte) []byte {
	seed := int32(1)
	for _, b := range digest {
		seed = 31*seed + int32(int8(b))
	}
	const multiplier, mask = 0x5DEECE66D, 1<<48 - 1
	state := (uint64(int64(seed)) ^ multiplier) & mask
	var ivs []byte
	for len(ivs) < 2*ivSize {
		state = (state*multiplier + 0xB) & mask
		ivs = binary.LittleEndian.AppendUint32(ivs, uint32(state>>16))
	}
	return ivs
}
