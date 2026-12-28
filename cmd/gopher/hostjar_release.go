//go:build release

package main

import _ "embed"

// hostJar is the program that runs plugins, the result of the Gradle task :host:jar copied next to this file.
//
//go:embed gopher-host.jar
var hostJar []byte
