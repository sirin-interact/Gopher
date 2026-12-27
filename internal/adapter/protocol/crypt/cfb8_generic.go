//go:build !amd64

package crypt

import "crypto/aes"

const accelerated = false

func expandKey(*[keySize]byte, *[keySpace]byte) {}

func encrypt1(*[keySpace]byte, *[aes.BlockSize]byte, *byte, *byte, int) {}

func encrypt8(*[lanes * keySpace]byte, *[lanes * aes.BlockSize]byte, *[lanes]*byte, int) {}
