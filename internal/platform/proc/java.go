package proc

import (
	"slices"
	"strings"
)

// JavaEnvironment drops variables that change the options of every JVM on the machine.
// Without a UTF-8 locale, which services and containers often lack, Java on Linux finds no file below a folder like "größe".
func JavaEnvironment(environment []string) []string {
	kept := slices.DeleteFunc(slices.Clone(environment), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS", "CLASSPATH", "LC_ALL"}, strings.ToUpper(name))
	})
	return append(kept, "LC_ALL=C.UTF-8")
}
