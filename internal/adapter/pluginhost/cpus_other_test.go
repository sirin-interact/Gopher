//go:build !windows && !linux

package pluginhost

import "testing"

func limitCPUs(*testing.T, int) (restore func()) { return func() {} }
