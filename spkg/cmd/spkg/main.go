// Command spkg is the SuepOS package manager front end: one interface over
// APT and Flatpak, which stay the real engines.
package main

import (
	"os"

	"github.com/thesuepster/SuepOS/spkg/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
