//go:build !endtoend

package main

import (
	"net/http"

	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// needsEULA has no other value in a server for operators.
const needsEULA = true

// watchdog ends a server that hangs for too long.
func watchdog(c config.Global) server.Watchdog {
	return server.Watchdog{Warn: c.WarnAfter, Every: c.WarnEvery, Timeout: c.Timeout}
}

func sessionClient(usual *http.Client) *http.Client { return usual }

func watchLand(h *helper.Helper) port.Generator { return h }

func measure(*tick.Engine, log.Logger) (report func()) { return func() {} }
