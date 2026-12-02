package main

import (
	"os"

	"vire/internal/vire"
)

func main() {
	os.Exit(vire.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
