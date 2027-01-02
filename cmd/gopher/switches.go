//go:build !endtoend

package main

import (
	"net/http"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// needsEULA has no other value in a server for operators.
const needsEULA = true

// watchdog ends a server that hangs for longer than limit, 0 for never.
func watchdog(limit time.Duration) server.Watchdog {
	return server.Watchdog{Warn: 10 * time.Second, Every: 5 * time.Second, Timeout: limit}
}

func sessionClient(usual *http.Client) *http.Client { return usual }

func mayEnd(*pluginhost.Host) {}

func watchLand(h *helper.Helper) port.Generator { return h }

func measure(*tick.Engine, log.Logger) (report func()) { return func() {} }
