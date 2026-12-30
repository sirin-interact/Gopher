package provision

import (
	"bufio"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	refusedFor = 6 * time.Hour   // that a place comes last after it has refused something
	brokenFor  = 5 * time.Minute // after another failure
	talkEvery  = 15 * time.Second
)

// RefusedFile is in the cache. A line has a host and the second until which it comes last. The plugin host writes it, too.
const RefusedFile = "refused-by.txt"

// places remembers which hosts have refused downloads, also for the next start and for the plugin host.
type places struct {
	file string // may be empty

	mu     sync.Mutex
	last   map[string]time.Time // until when they come after all others
	shut   map[string]time.Time // until when they do not want to be asked
	talked time.Time
}

func newPlaces(file string) *places {
	p := &places{file: file, last: map[string]time.Time{}, shut: map[string]time.Time{}}
	f, err := os.Open(file)
	if err != nil {
		return p
	}
	defer f.Close()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		host, second, _ := strings.Cut(lines.Text(), " ")
		if n, err := strconv.ParseInt(second, 10, 64); err == nil {
			if until := time.Unix(n, 0); time.Until(until) <= refusedFor { // the clock may have been wrong
				p.last[host] = until
			}
		}
	}
	return p
}

// rank puts those who have refused something behind the others.
func (p *places) rank(host string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Now().Before(p.last[host]) {
		return 1
	}
	return 0
}

// closed returns until when a host does not want to be asked.
func (p *places) closed(host string) time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shut[host]
}

func (p *places) avoid(log *slog.Logger, host string, refuses bool, after time.Duration, others bool, why error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now, wait := time.Now(), brokenFor
	if refuses {
		wait = refusedFor
	}
	if after > 0 {
		p.shut[host] = now.Add(after)
	}
	left, until := p.last[host].Sub(now), now.Add(wait)
	if until.After(p.last[host]) {
		p.last[host] = until
	}
	if !others {
		return
	}
	if left <= 0 {
		log.Warn(fmt.Sprintf("%s does not give out files at the moment, so they come from elsewhere", host), "error", why)
	}
	if refuses && left <= brokenFor {
		p.save()
	}
}

func (p *places) save() {
	if p.file == "" {
		return
	}
	var text strings.Builder
	for _, host := range slices.Sorted(maps.Keys(p.last)) {
		fmt.Fprintf(&text, "%s %d\n", host, p.last[host].Unix())
	}
	if os.MkdirAll(filepath.Dir(p.file), 0o755) == nil {
		_ = os.WriteFile(p.file, []byte(text.String()), 0o644) // the next start learns it again
	}
}

// complain says now and then why nothing comes.
func (p *places) complain(log *slog.Logger, why error, wait, left time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if now := time.Now(); now.Sub(p.talked) >= talkEvery {
		p.talked = now
		log.Warn(fmt.Sprintf("A download does not work at the moment. The next try is in %v, and the last one in %v", wait.Round(time.Second), left.Round(time.Second)), "error", why)
	}
}
