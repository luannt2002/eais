package main

import (
	"os"

	"github.com/luannt2002/eais/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
