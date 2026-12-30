package main

import (
	"fmt"
	"os"
	"path/filepath"

	"example.com/contract-tools/check"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: contract-check <mvp-root>")
		os.Exit(2)
	}
	root := os.Args[1]
	res, err := check.Run(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	report := res.Markdown()
	if err := os.WriteFile(filepath.Join(root, "out", "report.md"), []byte(report), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(report)
	if !res.OK() {
		os.Exit(1)
	}
}
