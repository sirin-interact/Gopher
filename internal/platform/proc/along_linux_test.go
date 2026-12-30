package proc

import "testing"

func TestServices(t *testing.T) {
	for _, c := range []struct {
		name        string
		pid, parent int
		env         map[string]string
		want        bool
	}{
		{"terminal", 700, 600, nil, false},
		{"unit", 700, 1, map[string]string{"SYSTEMD_EXEC_PID": "700", "INVOCATION_ID": "a"}, true},
		{"unit with a script", 700, 600, map[string]string{"SYSTEMD_EXEC_PID": "600", "INVOCATION_ID": "a"}, true},
		{"terminal of a desktop", 700, 600, map[string]string{"SYSTEMD_EXEC_PID": "50", "INVOCATION_ID": "a"}, false},
		{"unit of an old systemd", 700, 1, map[string]string{"INVOCATION_ID": "a"}, true},
		{"left alone in the background", 700, 1, nil, false},
	} {
		if got := ofService(c.pid, c.parent, func(name string) string { return c.env[name] }); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
