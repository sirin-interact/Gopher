package crypt

import (
	"crypto/aes"

	"golang.org/x/sys/cpu"
)

var (
	accelerated = cpu.X86.HasAES && cpu.X86.HasAVX
	vaes        = accelerated && cpu.X86.HasAVX2 && hasVAES() // two blocks in each instruction
)

func hasVAES() bool {
	_, ecx := cpuid7()
	return ecx&(1<<9) != 0
}

func cpuid7() (ebx, ecx uint32)

//go:noescape
func expandKey(key *[keySize]byte, keys *[keySpace]byte)

//go:noescape
func encrypt1(keys *[keySpace]byte, reg *[aes.BlockSize]byte, dst, src *byte, n int)

// encrypt8 encrypts n bytes in place at each of the eight addresses. Round keys are interleaved by lane.
//
//go:noescape
func encrypt8(keys *[lanes * keySpace]byte, regs *[lanes * aes.BlockSize]byte, at *[lanes]*byte, n int)

// encryptVAES16 encrypts blocks of sixteen bytes from each of the sixteen addresses to the other sixteen. Each pair of
// addresses is the same or does not overlap. Round keys are interleaved by lane; stage is room to work in whose first
// sixteen bytes of each stride stay zero. encryptVAES8 does the same for the first eight lanes.
//
//go:noescape
func encryptVAES16(keys *[pairLanes * keySpace]byte, regs *[pairLanes * aes.BlockSize]byte, stage *[pairLanes / 2 * stride]byte, from, to *[pairLanes]*byte, blocks int)

//go:noescape
func encryptVAES8(keys *[pairLanes * keySpace]byte, regs *[pairLanes * aes.BlockSize]byte, stage *[pairLanes / 2 * stride]byte, from, to *[pairLanes]*byte, blocks int)

// decryptNI decrypts n bytes, a multiple of sixteen, from the last to the first. win holds the sixteen cipher bytes before
// src and then src itself, so dst may be src.
//
//go:noescape
func decryptNI(keys *[keySpace]byte, win, dst, src *byte, n int)

//go:noescape
func decryptVAES(keys *[keySpace]byte, win, dst, src *byte, n int)
