// Command bahamas compiles an engineering process, written in tool-neutral terms, into the
// instruction files that coding agents read.
package main

import (
	"os"

	"go.nassau-records.de/bahamas/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
