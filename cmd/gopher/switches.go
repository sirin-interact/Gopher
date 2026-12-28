//go:build !endtoend

package main

import (
	"net/http"
	"time"

	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// needsEULA has no other value in a server for operators.
const needsEULA = true

func watchdog() server.Watchdog {
	return server.Watchdog{Warn: 10 * time.Second, Every: 5 * time.Second, Timeout: time.Minute}
}

func sessionClient(usual *http.Client) *http.Client { return usual }

func measure(*tick.Engine, log.Logger) (report func()) { return func() {} }
