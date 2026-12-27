package mem

import (
	"os"
	"path/filepath"
	"testing"
)

const memInfo16G = "MemTotal:       16777216 kB\nMemFree:         1000000 kB\nMemAvailable:    8388608 kB\n"

func TestDetectInContainers(t *testing.T) {
	const v2Mount = "30 23 0:26 / /sys/fs/cgroup rw,nosuid,nodev,noexec,relatime shared:4 - cgroup2 cgroup2 rw,nsdelegate\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  Limit
	}{
		{"no cgroups", nil, Limit{8 * gib, available}},
		{"no limit set", map[string]string{
			"/proc/self/cgroup":                                    "0::/user.slice/session-1.scope\n",
			"/proc/self/mountinfo":                                 v2Mount,
			"/sys/fs/cgroup/user.slice/memory.max":                 "max\n",
			"/sys/fs/cgroup/user.slice/session-1.scope/memory.max": "max\n",
		}, Limit{8 * gib, available}},
		{"own limit", map[string]string{
			"/proc/self/cgroup":         "0::/\n",
			"/proc/self/mountinfo":      v2Mount,
			"/sys/fs/cgroup/memory.max": "4724883456\n",
		}, Limit{4724883456, "cgroup /sys/fs/cgroup"}},
		{"the limit of a parent is lower", map[string]string{
			"/proc/self/cgroup":               "0::/a/b/c\n",
			"/proc/self/mountinfo":            "1 0 8:1 / / rw - ext4 /dev/sda1 rw\n" + v2Mount,
			"/sys/fs/cgroup/a/memory.max":     "2147483648\n",
			"/sys/fs/cgroup/a/b/memory.max":   "max\n",
			"/sys/fs/cgroup/a/b/c/memory.max": "3221225472\n",
		}, Limit{2 * gib, "cgroup /sys/fs/cgroup/a"}},
		{"more than the machine has", map[string]string{
			"/proc/self/cgroup":         "0::/\n",
			"/proc/self/mountinfo":      v2Mount,
			"/sys/fs/cgroup/memory.max": "68719476736\n",
		}, Limit{8 * gib, available}},
		{"path of the host in a container", map[string]string{
			"/proc/self/cgroup":         "0::/docker/abc/app\n",
			"/proc/self/mountinfo":      "30 23 0:26 /docker/abc /sys/fs/cgroup rw - cgroup2 cgroup rw\n",
			"/sys/fs/cgroup/memory.max": "2147483648\n",
		}, Limit{2 * gib, "cgroup /sys/fs/cgroup"}},
		{"version 1", map[string]string{
			"/proc/self/cgroup": "12:cpu,cpuacct:/docker/abc\n4:hugetlb,memory:/docker/abc\n0::/docker/abc\n",
			"/proc/self/mountinfo": "40 32 0:35 /docker/abc /sys/fs/cgroup/unified ro - cgroup2 cgroup2 rw\n" +
				"41 32 0:36 /docker/abc /sys/fs/cgroup/cpu,cpuacct ro - cgroup cgroup rw,cpu,cpuacct\n" +
				"42 32 0:37 /docker/abc /sys/fs/cgroup/memory ro - cgroup cgroup rw,hugetlb,memory\n",
			"/sys/fs/cgroup/memory/memory.limit_in_bytes": "2147483648\n",
		}, Limit{2 * gib, "cgroup /sys/fs/cgroup/memory"}},
		{"version 1 without limit", map[string]string{
			"/proc/self/cgroup":                           "4:memory:/\n",
			"/proc/self/mountinfo":                        "42 32 0:37 / /sys/fs/cgroup/memory ro - cgroup cgroup rw,memory\n",
			"/sys/fs/cgroup/memory/memory.limit_in_bytes": "9223372036854771712\n",
		}, Limit{8 * gib, available}},
		{"broken files", map[string]string{
			"/proc/self/cgroup":         "\n::\n0::/../..\nmemory\n",
			"/proc/self/mountinfo":      "\n - \na b - cgroup2\n" + v2Mount,
			"/sys/fs/cgroup/memory.max": "many\n",
		}, Limit{8 * gib, available}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(name, text string) {
				file := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("/proc/meminfo", memInfo16G)
			for name, text := range c.files {
				write(name, text)
			}
			got, err := detectBelow(root)
			if err != nil || got != c.want {
				t.Fatalf("got %+v, %v, want %+v", got, err, c.want)
			}
		})
	}
}
