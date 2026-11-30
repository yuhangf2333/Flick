//go:build e2e

package main

// Builds with -tags e2e let another process drive the app (mygo-automation),
// when MYGO_AUTOMATION names a socket. Release builds leave it out.
import _ "github.com/egoist/mygo/plugins/automation"
