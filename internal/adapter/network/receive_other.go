//go:build !linux || (!amd64 && !arm64)

package network

func openReceivers(*Network) receivers { return nil }
