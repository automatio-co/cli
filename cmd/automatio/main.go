// Command automatio gives tasks to an Automatio agent from the terminal.
package main

import (
	"os"

	"github.com/automatio-co/cli/internal/cli"
)

func main() { os.Exit(cli.Main()) }
