package main

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
)

const (
	conductFolder = "codeofconduct"
	usualLanguage = "en_us"
)

// conduct reads the rules that players have to agree to, a file for each language. Whoever speaks none of them gets the English ones,
// or else the first.
func (s *site) conduct() func(locale string) string {
	files, err := filepath.Glob(filepath.Join(conductFolder, "*.txt"))
	if err != nil || len(files) == 0 {
		s.log.Warnf("enable-code-of-conduct is on, but the folder %s has no rules such as %s.txt, so nobody has to agree to any", conductFolder, usualLanguage)
		return nil
	}
	slices.Sort(files)
	rules := map[string]string{}
	first := ""
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			s.log.Warnf("Cannot read the rules: %v", err)
			continue
		}
		text := strings.ToValidUTF8(strings.TrimPrefix(string(b), "\ufeff"), "")
		if len(text) > maxRules {
			s.log.Warnf("%s is too long, clients take at most %d characters", file, maxRules)
			continue
		}
		if first == "" {
			first = text
		}
		rules[strings.ToLower(strings.TrimSuffix(filepath.Base(file), ".txt"))] = text
	}
	return func(locale string) string {
		for _, language := range []string{strings.ToLower(locale), usualLanguage} {
			if text := rules[language]; text != "" {
				return text
			}
		}
		return first
	}
}

const maxRules = 32767

// links are those that the pause menu of clients shows.
func (s *site) links() []out.Link {
	const reportBug = 0
	page := s.settings.BugReports
	if page == "" {
		return nil
	}
	if u, err := url.Parse(page); err != nil || u.Scheme != "http" && u.Scheme != "https" {
		s.log.Warnf("bug-report-link is no address of a page: %s", page)
		return nil
	}
	return []out.Link{{Kind: reportBug, URL: page}}
}
