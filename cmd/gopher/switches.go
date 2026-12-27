//go:build !endtoend

package main

import (
	"net/http"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// needsEULA has no other value in a server for operators.
const needsEULA = true

func sessionClient(usual *http.Client) *http.Client { return usual }

func measure(*tick.Engine, log.Logger) (report func()) { return func() {} }
