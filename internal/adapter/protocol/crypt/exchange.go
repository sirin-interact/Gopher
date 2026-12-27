package crypt

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"math/big"
	"strconv"
)

var (
	ErrIV        = errors.New("crypt: invalid iv length")
	ErrPublicKey = errors.New("crypt: invalid public key")
	ErrVerify    = errors.New("crypt: verification failed")
)

// Session holds the result of a completed key exchange.
type Session struct {
	Encrypt  *CFB8
	Decrypt  *CFB8
	ServerID string
}

var spkiPrefix = []byte{0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x6e, 0x03, 0x21, 0x00}

var saltSuffix = []byte{
	0x2c, 0x57, 0xd3, 0x11, 0xd9, 0xda, 0xf2, 0x87, 0x73, 0x38, 0x2f, 0x89,
	0x2c, 0x0a, 0x48, 0xfc, 0x5e, 0x4a, 0xc3, 0x55, 0x53, 0x3c, 0x9a, 0x90,
}

// X25519 is the server side of the exchange used since protocol 778.
type X25519 struct {
	Protocol     int32
	ServerID     string
	Salt         int64
	Authenticate bool
	key          *ecdh.PrivateKey
}

func NewX25519(protocol int32, serverID string, authenticate bool) (*X25519, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	var salt [8]byte
	rand.Read(salt[:])
	return &X25519{protocol, serverID, int64(binary.BigEndian.Uint64(salt[:])), authenticate, key}, nil
}

func (x *X25519) PublicKey() []byte {
	return append(bytes.Clone(spkiPrefix), x.key.PublicKey().Bytes()...)
}

// Finish checks the client's reply and derives the connection keys.
func (x *X25519) Finish(name string, clientSPKI, digest []byte) (*Session, error) {
	raw, ok := bytes.CutPrefix(clientSPKI, spkiPrefix)
	if !ok {
		return nil, ErrPublicKey
	}
	peer, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, ErrPublicKey
	}
	shared, err := x.key.ECDH(peer)
	if err != nil {
		return nil, ErrPublicKey
	}
	salt := binary.BigEndian.AppendUint64(nil, uint64(x.Salt))
	prk, err := hkdf.Extract(sha256.New, shared, append(salt, saltSuffix...))
	if err != nil {
		return nil, err
	}
	ids := ";a=" + x.ServerID + ";b=" + name
	proto := ";protocol=" + strconv.Itoa(int(x.Protocol))
	expand := func(info string, n int) []byte {
		out, e := hkdf.Expand(sha256.New, prk, info, n)
		if e != nil {
			err = e
		}
		return out
	}
	outKey := expand("a_to_b"+ids+proto, 16)
	inKey := expand("b_to_a"+ids+proto, 16)
	authKey := expand("authenticate"+ids, 32)
	verifyKey := expand("verify"+ids, 32)
	if err != nil {
		return nil, err
	}

	flag := byte(2)
	if x.Authenticate {
		flag = 1
	}
	serverSPKI := x.PublicKey()
	want := mac(verifyKey, binary.BigEndian.AppendUint32(nil, uint32(x.Protocol)), salt, []byte{flag},
		[]byte(x.ServerID), serverSPKI, []byte(name), clientSPKI)
	if subtle.ConstantTimeCompare(want, digest) != 1 {
		return nil, ErrVerify
	}

	ivs := javaRandomBytes(javaHash(want), 32)
	s := &Session{ServerID: base32.HexEncoding.EncodeToString(mac(authKey, serverSPKI, clientSPKI)[:25])}
	if s.Encrypt, err = NewEncrypter(outKey, ivs[:16]); err != nil {
		return nil, err
	}
	s.Decrypt, err = NewDecrypter(inKey, ivs[16:])
	return s, err
}

func mac(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	for i, p := range parts {
		if i > 0 {
			h.Write([]byte{'+'})
		}
		h.Write(p)
	}
	return h.Sum(nil)
}

func javaHash(b []byte) int32 {
	h := int32(1)
	for _, c := range b {
		h = 31*h + int32(int8(c))
	}
	return h
}

func javaRandomBytes(seed int32, n int) []byte {
	const mult, mask = 0x5DEECE66D, 1<<48 - 1
	s := (uint64(int64(seed)) ^ mult) & mask
	out := make([]byte, 0, n)
	for len(out) < n {
		s = (s*mult + 11) & mask
		out = binary.LittleEndian.AppendUint32(out, uint32(s>>16))
	}
	return out
}

// RSA is the server side of the exchange used up to protocol 777. The key pair is shared by all connections.
type RSA struct {
	key  *rsa.PrivateKey
	spki []byte
}

func NewRSA() (*RSA, error) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		return nil, err
	}
	spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	return &RSA{key, spki}, nil
}

func (r *RSA) PublicKey() []byte { return r.spki }

func (r *RSA) Finish(serverID string, challenge, encSecret, encChallenge []byte) (*Session, error) {
	got, err := rsa.DecryptPKCS1v15(nil, r.key, encChallenge)
	if err != nil || subtle.ConstantTimeCompare(got, challenge) != 1 {
		return nil, ErrVerify
	}
	secret, err := rsa.DecryptPKCS1v15(nil, r.key, encSecret)
	if err != nil || len(secret) != 16 {
		return nil, ErrVerify
	}
	h := sha1.New()
	h.Write([]byte(serverID))
	h.Write(secret)
	h.Write(r.spki)
	s := &Session{ServerID: signedHex(h.Sum(nil))}
	if s.Encrypt, err = NewEncrypter(secret, secret); err != nil {
		return nil, err
	}
	s.Decrypt, err = NewDecrypter(secret, secret)
	return s, err
}

func signedHex(b []byte) string {
	n := new(big.Int).SetBytes(b)
	if b[0]&0x80 != 0 {
		n.Sub(n, new(big.Int).Lsh(big.NewInt(1), uint(8*len(b))))
	}
	return n.Text(16)
}
