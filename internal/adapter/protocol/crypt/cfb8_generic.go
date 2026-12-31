//go:build !amd64

package crypt

import "crypto/aes"

const (
	accelerated = false
	vaes        = false
)

func expandKey(*[keySize]byte, *[keySpace]byte) {}

func encrypt1(*[keySpace]byte, *[aes.BlockSize]byte, *byte, *byte, int) {}

func encrypt8(*[lanes * keySpace]byte, *[lanes * aes.BlockSize]byte, *[lanes]*byte, int) {}

func encryptVAES16(*[pairLanes * keySpace]byte, *[pairLanes * aes.BlockSize]byte, *[pairLanes / 2 * stride]byte, *[pairLanes]*byte, *[pairLanes]*byte, int) {
}

func encryptVAES8(*[pairLanes * keySpace]byte, *[pairLanes * aes.BlockSize]byte, *[pairLanes / 2 * stride]byte, *[pairLanes]*byte, *[pairLanes]*byte, int) {
}

func decryptNI(*[keySpace]byte, *byte, *byte, *byte, int) {}

func decryptVAES(*[keySpace]byte, *byte, *byte, *byte, int) {}
