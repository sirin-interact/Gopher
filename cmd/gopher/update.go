package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/update"
	"github.com/sirin-interact/gopher/internal/platform/buildinfo"
)

const (
	lookEvery = 24 * time.Hour
	lookLimit = time.Minute
)

// releases has another value only in tests.
var releases update.Source

// lookForUpdates tells once about every newer release. Trouble with the network is nobody's concern.
func (s *site) lookForUpdates(ctx context.Context) {
	own := buildinfo.String()
	if !s.settings.LookForUpdates || s.line.Offline || !update.Known(own) {
		return
	}
	for told := own; ; {
		look, cancel := context.WithTimeout(ctx, lookLimit)
		r, err := releases.Newest(look, own)
		cancel()
		if err == nil && update.Newer(r.Version, told) {
			told = r.Version
			news := fmt.Sprintf("Gopher %s is out: %s", r.Version, r.Page)
			s.news.Store(&news)
			s.log.Infof("%s", news)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(lookEvery):
		}
	}
}

func (s *site) newer() string {
	if news := s.news.Load(); news != nil {
		return *news
	}
	return ""
}

// renew is the command "gopher update".
func renew(line cli.Line, out, problems io.Writer) int {
	ctx, cancel := untilInterrupted()
	defer cancel()
	path, err := os.Executable()
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err == nil {
		err = install(ctx, line.Release, path, out)
	}
	if err != nil {
		fmt.Fprintf(problems, "gopher: %v\n", err)
		return exitFailed
	}
	return exitOK
}

// install puts the named release in the place of the program at path, or the newest one if the name is empty.
func install(ctx context.Context, name, path string, out io.Writer) (err error) {
	own := buildinfo.String()
	var r update.Release
	if name == "" {
		r, err = releases.Newest(ctx, own)
	} else {
		r, err = releases.Named(ctx, name)
	}
	if err != nil {
		return err
	}
	if r.Version == own {
		fmt.Fprintf(out, "Gopher %s is already installed\n", own)
		return nil
	}
	fmt.Fprintf(out, "Downloading Gopher %s\n", r.Version)
	old, err := releases.Install(ctx, r, path)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s is now Gopher %s, and %s the one before (%s). A server that runs has to be restarted\n"+
		"Run \"gopher provision\" in the folder of the server before that. It fetches what the new version needs, so that the restart does not wait for it\n",
		path, r.Version, filepath.Base(old), own)
	return nil
}
