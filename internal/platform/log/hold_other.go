//go:build !unix

package log

import "os"

// hold has nothing to do, because Windows does not rename a file that another process has open.
func hold(*os.File) bool { return true }
