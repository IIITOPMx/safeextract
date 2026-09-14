package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usage = `safeextract extracts a tar archive while rejecting absolute and parent paths.

usage: safeextract <archive.tar> [flags]`

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("safeextract", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dest := fs.String("dir", ".", "destination directory for extracted files")
	dryRun := fs.Bool("dry-run", false, "print the planned extraction without writing")
	quiet := fs.Bool("quiet", false, "suppress the per-entry log")
	fs.Usage = func() {
		fmt.Fprintln(stderr, usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	archive := fs.Arg(0)
	f, err := os.Open(archive)
	if err != nil {
		fmt.Fprintf(stderr, "safeextract: %v\n", err)
		return 1
	}
	defer f.Close()
	log := stdout
	if *quiet {
		log = io.Discard
	}
	stats, err := Extract(f, Options{Dest: *dest, DryRun: *dryRun, Log: log})
	if err != nil {
		if errors.Is(err, ErrUnsafePath) {
			fmt.Fprintf(stderr, "safeextract: rejected %v\n", err)
			return 3
		}
		fmt.Fprintf(stderr, "safeextract: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%d files, %d dirs, %d skipped\n", stats.Files, stats.Dirs, stats.Skipped)
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
