// Command docs writes the shell completions and man pages for a release.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/spf13/cobra/doc"

	"github.com/automatio-co/cli/internal/cli"
)

func main() {
	root := cli.Root()
	root.DisableAutoGenTag = true
	must(os.MkdirAll("completions", 0o755))
	must(os.MkdirAll("manpages", 0o755))
	must(root.GenBashCompletionFileV2(filepath.Join("completions", "automatio.bash"), true))
	must(root.GenZshCompletionFile(filepath.Join("completions", "automatio.zsh")))
	must(root.GenFishCompletionFile(filepath.Join("completions", "automatio.fish"), true))
	must(root.GenPowerShellCompletionFileWithDesc(filepath.Join("completions", "automatio.ps1")))
	must(doc.GenManTree(root, &doc.GenManHeader{Title: "AUTOMATIO", Section: "1", Source: "Automatio", Manual: "Automatio manual"}, "manpages"))
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
