// Command devtrack records Git activity and turns it into a written work log.
package main

import (
	"os"

	"github.com/flockyn/devtrack/cmd/cli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(cli.Execute(version))
}
