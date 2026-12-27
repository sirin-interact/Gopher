// Package crypt implements the login key exchange and the AES-CFB8 stream cipher.
package crypt

import (
	"crypto/aes"
	"crypto/cipher"
)

// CFB8 is one direction of an encrypted connection.
type CFB8 struct {
	block   cipher.Block
	reg     [aes.BlockSize]byte
	scratch [aes.BlockSize]byte
	decrypt bool
}

func NewEncrypter(key, iv []byte) (*CFB8, error) { return newCFB8(key, iv, false) }
func NewDecrypter(key, iv []byte) (*CFB8, error) { return newCFB8(key, iv, true) }

func newCFB8(key, iv []byte, decrypt bool) (*CFB8, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != aes.BlockSize {
		return nil, ErrIV
	}
	c := &CFB8{block: block, decrypt: decrypt}
	copy(c.reg[:], iv)
	return c, nil
}

// XORKeyStream processes src into dst. The slices must be identical or must not overlap.
func (c *CFB8) XORKeyStream(dst, src []byte) {
	dst = dst[:len(src)]
	for i, in := range src {
		c.block.Encrypt(c.scratch[:], c.reg[:])
		out := in ^ c.scratch[0]
		dst[i] = out
		copy(c.reg[:], c.reg[1:])
		if c.decrypt {
			c.reg[aes.BlockSize-1] = in
		} else {
			c.reg[aes.BlockSize-1] = out
		}
	}
}
