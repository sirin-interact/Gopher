package crypt

import (
	"crypto/aes"

	"golang.org/x/sys/cpu"
)

var accelerated = cpu.X86.HasAES && cpu.X86.HasAVX

//go:noescape
func expandKey(key *[keySize]byte, keys *[keySpace]byte)

//go:noescape
func encrypt1(keys *[keySpace]byte, reg *[aes.BlockSize]byte, dst, src *byte, n int)

// encrypt8 encrypts n bytes in place at each of the eight addresses. Round keys are interleaved by lane.
//
//go:noescape
func encrypt8(keys *[lanes * keySpace]byte, regs *[lanes * aes.BlockSize]byte, at *[lanes]*byte, n int)
