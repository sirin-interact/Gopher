package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

var (
	profileDir = filepath.Join(".gopher", "profiles")
	dumpDir    = "dumps" // where Paper puts them
)

// usage counts this process and the one that makes terrain.
func (s *site) usage() plugapi.Usage {
	own, _ := proc.UsageOf(os.Getpid()) // a system that does not tell takes nothing
	if shared, _ := s.arena.File(); shared != nil {
		own.Memory += s.arena.Stats().Committed // which the system does not count as that of one process
	}
	helper := s.helper.Usage()
	return plugapi.Usage{Busy: int64(own.CPU + helper.CPU), Memory: own.Memory + helper.Memory, Most: s.shares.Core()}
}

func (s *site) machine() cmds.Machine {
	own := s.usage()
	m := cmds.Machine{Core: time.Duration(own.Busy), Memory: own.Memory, Most: own.Most, Threads: runtime.NumCPU()}
	if s.host != nil {
		m.Plugins = s.host.Usage().CPU
	}
	return m
}

func (s *site) blame() string {
	if s.host != nil {
		if plugin := s.host.Doing(); plugin != "" {
			return plugin
		}
	}
	return s.server.Engine().Where()
}

// profiler writes what this program is busy with, for those who know its code.
type profiler struct{ *site }

func (p profiler) Profile(while time.Duration, done func(string, error)) error {
	var content bytes.Buffer
	if err := pprof.StartCPUProfile(&content); err != nil {
		return err
	}
	time.AfterFunc(while, func() {
		pprof.StopCPUProfile()
		file, err := p.Keep(profileDir, "cpu-%s.pprof", content.Bytes())
		p.server.Engine().Post(func() { done(file, err) })
	})
	return nil
}

func (p profiler) DumpHeap() (string, error) {
	runtime.GC() // or the numbers are those of a while ago
	var content bytes.Buffer
	if err := pprof.WriteHeapProfile(&content); err != nil {
		return "", err
	}
	return p.Keep(dumpDir, "heap-dump-%s-server.pprof", content.Bytes())
}

func (profiler) Keep(dir, name string, content []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name = filepath.Join(dir, fmt.Sprintf(name, time.Now().Format("2006-01-02_15.04.05")))
	return filepath.ToSlash(name), os.WriteFile(name, content, 0o644)
}
