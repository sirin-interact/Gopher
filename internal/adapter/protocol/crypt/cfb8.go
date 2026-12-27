// Package crypt implements the login key exchange and the AES-CFB8 stream cipher.
package crypt

import (
	"crypto/aes"
	"crypto/cipher"
)

const (
	keySize  = 16
	keySpace = 11 * aes.BlockSize
	window   = 256
	maxStep  = 4 << 10 // assembly cannot be preempted, so a call stays short
)

// CFB8 is one direction of an encrypted connection.
type CFB8 struct {
	block   cipher.Block
	decrypt bool
	keys    [keySpace]byte
	reg     [aes.BlockSize + window]byte // the last 16 cipher bytes, then room for the next ones
	scratch [aes.BlockSize]byte
}

func NewEncrypter(key, iv []byte) (*CFB8, error) { return newCFB8(key, iv, false) }
func NewDecrypter(key, iv []byte) (*CFB8, error) { return newCFB8(key, iv, true) }

func newCFB8(key, iv []byte, decrypt bool) (*CFB8, error) {
	if len(key) != keySize {
		return nil, aes.KeySizeError(len(key))
	}
	if len(iv) != aes.BlockSize {
		return nil, ErrIV
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	c := &CFB8{block: block, decrypt: decrypt}
	copy(c.reg[:], iv)
	if accelerated && !decrypt {
		expandKey((*[keySize]byte)(key), &c.keys)
	}
	return c, nil
}

// XORKeyStream processes src into dst. The slices must be identical or must not overlap.
func (c *CFB8) XORKeyStream(dst, src []byte) {
	dst = dst[:len(src)]
	if accelerated && !c.decrypt {
		for len(src) > 0 {
			n := min(len(src), maxStep)
			encrypt1(&c.keys, (*[aes.BlockSize]byte)(c.reg[:]), &dst[0], &src[0], n)
			dst, src = dst[n:], src[n:]
		}
		return
	}
	for len(src) > 0 {
		n := min(len(src), window)
		for i, in := range src[:n] {
			c.block.Encrypt(c.scratch[:], c.reg[i:i+aes.BlockSize])
			out := in ^ c.scratch[0]
			dst[i] = out
			if c.decrypt {
				out = in
			}
			c.reg[i+aes.BlockSize] = out
		}
		copy(c.reg[:aes.BlockSize], c.reg[n:])
		dst, src = dst[n:], src[n:]
	}
}
