package mem

import (
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"
)

func detect() (Limit, error) { return detectBelow("") }

// detectBelow reads the proc and cgroup files below root.
func detectBelow(root string) (Limit, error) {
	info, err := os.ReadFile(root + "/proc/meminfo")
	if err != nil {
		return Limit{}, fmt.Errorf("mem: %w", err)
	}
	var limit Limit
	limit.lower(memInfo(string(info), "MemTotal:"), physical)
	for _, dir := range cgroupDirs(root) {
		limit.lower(readLimit(root+dir.path+"/"+dir.file), "cgroup "+dir.path)
	}
	if limit.Source == physical {
		limit.lower(memInfo(string(info), "MemAvailable:"), available)
	}
	return limit, nil
}

func memInfo(info, name string) int64 {
	_, rest, _ := strings.Cut(info, name)
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return 0
	}
	kib, err := strconv.ParseInt(fields[0], 10, 53)
	if err != nil {
		return 0
	}
	return kib << 10
}

// readLimit returns 0 when there is no limit. The first version of cgroups writes a huge number for that.
func readLimit(name string) int64 {
	text, err := os.ReadFile(name)
	if err != nil {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(text)), 10, 64)
	if err != nil || n >= 1<<60 {
		return 0
	}
	return n
}

type cgroupDir struct{ path, file string }

// cgroupDirs returns the memory cgroup of this process and all its parents.
func cgroupDirs(root string) []cgroupDir {
	groups, err := os.ReadFile(root + "/proc/self/cgroup")
	if err != nil {
		return nil
	}
	mounts, err := os.ReadFile(root + "/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	first, second := ownCgroups(string(groups))
	for line := range strings.Lines(string(mounts)) {
		before, after, ok := strings.Cut(line, " - ")
		mount, kind := strings.Fields(before), strings.Fields(after)
		if !ok || len(mount) < 5 || len(kind) < 3 {
			continue
		}
		switch {
		case kind[0] == "cgroup2" && first == "" && second != "":
			return withParents(mount[4], mount[3], second, "memory.max")
		case kind[0] == "cgroup" && first != "" && hasController(kind[2], "memory"):
			return withParents(mount[4], mount[3], first, "memory.limit_in_bytes")
		}
	}
	return nil
}

// ownCgroups returns the path in the memory hierarchy of version 1 and the path in version 2.
func ownCgroups(text string) (first, second string) {
	for line := range strings.Lines(text) {
		fields := strings.SplitN(strings.TrimSpace(line), ":", 3)
		if len(fields) != 3 {
			continue
		}
		if fields[0] == "0" && fields[1] == "" {
			second = fields[2]
		} else if hasController(fields[1], "memory") {
			first = fields[2]
		}
	}
	return first, second
}

func hasController(list, name string) bool {
	return strings.Contains(","+list+",", ","+name+",")
}

// withParents also handles containers that see the path of the host although only their own part is mounted.
func withParents(mountPoint, mountRoot, group, file string) []cgroupDir {
	if inside, ok := strings.CutPrefix(group, mountRoot); ok {
		group = inside
	} else {
		group = "/"
	}
	var dirs []cgroupDir
	for dir := path.Clean("/" + group); ; dir = path.Dir(dir) {
		dirs = append(dirs, cgroupDir{path.Join(mountPoint, dir), file})
		if dir == "/" {
			return dirs
		}
	}
}
