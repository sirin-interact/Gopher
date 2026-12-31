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
	if accelerated {
		expandKey((*[keySize]byte)(key), &c.keys)
	}
	return c, nil
}

// XORKeyStream processes src into dst. The slices must be identical or must not overlap.
func (c *CFB8) XORKeyStream(dst, src []byte) {
	dst = dst[:len(src)]
	if accelerated && c.decrypt {
		c.decryptAtOnce(dst, src)
		return
	}
	if accelerated {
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

// decryptAtOnce uses that a byte of plain text needs only the sixteen cipher bytes before it, which are all there from the
// start. So nothing waits for the byte before, and as many AES operations run side by side as the CPU can take.
func (c *CFB8) decryptAtOnce(dst, src []byte) {
	n := len(src)
	if n == 0 {
		return
	}
	// The assembly takes whole blocks whose cipher text follows the sixteen bytes before it. The start of src does not,
	// and a length may leave a rest, so the first block and that rest pass through a copy.
	head := n
	if n >= 2*blockSize {
		head = blockSize + n%blockSize
	}
	var lead [3 * blockSize]byte
	copy(lead[:], c.reg[:blockSize])
	copy(lead[blockSize:], src[:head])
	if n >= blockSize {
		copy(c.reg[:blockSize], src[n-blockSize:])
	} else {
		copy(c.reg[:blockSize], lead[n:])
	}
	// From the end, so that with dst == src no cipher text is gone when it is needed.
	for end := n; end > head; {
		start := max(head, end-maxStep)
		c.decryptBlocks(&src[start-blockSize], &dst[start], &src[start], end-start)
		end = start
	}
	c.decryptBlocks(&lead[0], &lead[blockSize], &lead[blockSize], (head+blockSize-1)&^(blockSize-1))
	copy(dst, lead[blockSize:blockSize+head])
}

func (c *CFB8) decryptBlocks(win, dst, src *byte, n int) {
	if vaes {
		decryptVAES(&c.keys, win, dst, src, n)
	} else {
		decryptNI(&c.keys, win, dst, src, n)
	}
}
